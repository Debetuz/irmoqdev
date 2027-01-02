package api

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hisobotlar (2026-09-18, qarang metadata/report.go) — bazada saqlanmaydigan,
// faqat o'qiydigan ta'riflar. GET /api/v1/reports/{name}?<maydon>=<qiymat>...
// manbani o'qiydi (mavjud storage.Engine.Find — yangi storage kontrakti
// YO'Q), Go tomonida guruhlaydi/yig'adi (decimal — aniq, shopspring;
// float64 HECH QACHON), tartiblaydi va shartli formatlash uslublarini
// hisoblaydi (taqqoslash ham decimal — brauzerda arifmetika yo'q).
//
// Cheklov: manbaning barcha mos qatorlari xotiraga olinadi (reportMaxRows
// dan oshsa - aniq xato, filtr berish kerak). Guruhlangan registr hisoboti
// bundan mustasno: uning yig'indisi bazada hisoblanadi (reports_group.go).

const reportMaxRows = 100000

type reportRow struct {
	Cells  map[string]any    `json:"cells"`
	Styles map[string]string `json:"styles,omitempty"`
}

func (s *Server) lookupReport(name string) (*metadata.ReportDef, error) {
	r, ok := s.reg().Reports[name]
	if !ok {
		return nil, fmt.Errorf("%w: report %q sxemada yo'q", storage.ErrNotFound, name)
	}
	return r, nil
}

// reportSourceTable — manba jadvali, o'chirish belgisi (deleted ustuni)
// bormi va barqaror tartib ustunlari.
func reportSourceTable(r *metadata.ReportDef) (table string, hasDeleted bool, orderBy []string) {
	switch r.SourceKind {
	case "register":
		return postgres.RegisterTable(r.SourceName), false, []string{"period", "id"}
	case "catalog":
		return postgres.CatalogTable(r.SourceName), true, []string{"id"}
	case "document":
		return postgres.DocumentTable(r.SourceName), true, []string{"id"}
	case "accounting_register":
		return postgres.LedgerTable(r.SourceName), false, []string{"period", "id"}
	default: // information_register — kompozit PK, id yo'q
		return postgres.InfoRegisterTable(r.SourceName), false, nil
	}
}

// reportKnownFields — filtr uchun maydonlar (manba maydonlari + implicit period).
func reportKnownFields(r *metadata.ReportDef) map[string]metadata.FieldDef {
	m := make(map[string]metadata.FieldDef)
	for _, n := range r.EffectiveSourceFields() {
		f, _ := r.Field(n)
		m[n] = f
	}
	return m
}

func (s *Server) handleReportRun(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("format") == "xlsx" {
		s.serveReportXLSX(w, r) // Excel eksport (2026-12-01, B3) — xuddi shu handler natijasidan
		return
	}
	rep, err := s.lookupReport(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	s.runReport(w, r, rep)
}

// runReport - hisobot taʼrifini bajaradi: sxemadagi yoki Konfiguratordagi saqlanmagan (handleReportPreview). Parametrlar - r.URL.
func (s *Server) runReport(w http.ResponseWriter, r *http.Request, rep *metadata.ReportDef) {
	// Ish vaqtidagi guruhlash (2026-12-01, O8): `_group=item,period:month&_totals=quantity` — foydalanuvchi
	// varianti; filtr parametrlaridan ajratib olinadi (manba maydoni nomi `_` bilan boshlanmaydi).
	if q := r.URL.Query(); q.Has("_group") || q.Has("_totals") {
		split := func(v string) []string {
			if v == "" {
				return nil
			}
			return strings.Split(v, ",")
		}
		v, err := rep.Regroup(split(q.Get("_group")), split(q.Get("_totals")))
		if err != nil {
			writeError(w, fmt.Errorf("hisobot %q: guruhlash: %w", rep.Name, err))
			return
		}
		rep = v
		q.Del("_group")
		q.Del("_totals")
		r = r.Clone(r.Context())
		r.URL.RawQuery = q.Encode()
	}
	// Pivot varianti (2026-12-01): `_pivot=<guruh maydoni>&_pivot_value=<ko'rsatkich>`; `_pivot=` — pivotsiz.
	if q := r.URL.Query(); q.Has("_pivot") {
		v, err := rep.WithPivot(q.Get("_pivot"), q.Get("_pivot_value"))
		if err != nil {
			writeError(w, fmt.Errorf("hisobot %q: pivot: %w", rep.Name, err))
			return
		}
		rep = v
		q.Del("_pivot")
		q.Del("_pivot_value")
		r = r.Clone(r.Context())
		r.URL.RawQuery = q.Encode()
	}
	if rep.Query != "" {
		// So'rov tili RLS'ni aylanib o'tadi — qator cheklovi bor foydalanuvchiga berilmaydi (fail-closed).
		if principalOf(r).restricted() {
			writeRowForbidden(w, fmt.Errorf("so'rov tilidagi hisobot qator cheklovi bor foydalanuvchiga ochilmaydi"))
			return
		}
		s.runQueryReport(w, r, rep)
		return
	}
	if rep.SourceKind == "register_turnover" {
		s.runTurnoverReport(w, r, rep)
		return
	}
	if s.reportHidden(principalOf(r), rep) {
		writeRowForbidden(w, fmt.Errorf("hisobot %q siz uchun yashirin maydonni ishlatadi", rep.Name))
		return
	}
	table, hasDeleted, orderBy := reportSourceTable(rep)
	q := storage.Query{Table: table, OrderBy: orderBy, Limit: reportMaxRows + 1}
	if hasDeleted {
		q.Where = append(q.Where, storage.Condition{Column: "deleted", Op: storage.OpEq, Value: false})
	}
	// Oraliq filtrlar (`<maydon>__from` / `<maydon>__to`, timestamp va int
	// maydonlar) — teng-filtrlardan ajratib olinadi.
	// Resurs qiymati çiqimda manfiy körinadi (signRegisterResources): sonlar şundan keyin solişturiladi.
	signed := map[string]bool{}
	if reg, ok := s.reg().Registers[rep.SourceName]; ok && rep.SourceKind == "register" {
		for _, f := range reg.Resources {
			signed[f.Name] = true
		}
	}
	// Hisoblanadigan körsatkiç manba qatorida yöq, unga şart qöyilmaydi.
	known := reportKnownFields(rep)
	flt, err := s.reportFilter(r, rep, func(n string) (metadata.FieldDef, bool) { f, ok := known[n]; return f, ok }, signed)
	if err != nil {
		writeError(w, err)
		return
	}
	q.Where = append(q.Where, flt.where...)
	rangeConds, rest, err := reportRangeFilters(rep, flt.rest)
	if err != nil {
		writeError(w, err)
		return
	}
	r2 := r.Clone(r.Context())
	r2.URL.RawQuery = rest.Encode()
	if err := applyListFilters(&q, r2, known); err != nil {
		writeError(w, err)
		return
	}
	q.Where = append(q.Where, rangeConds...)
	denyAll := false
	if g := reportRLSGroup(rep); g != "" {
		var ok bool
		if denyAll, ok = s.applyReportScope(w, r, &q, g, rep); !ok {
			return
		}
	}
	// Chaqiruvchi limit/offset bergan bo'lsa ham, qamrov hisobot uchun har doim
	// to'liq (yig'indi sahifaga bog'liq bo'lmasligi kerak).
	q.Limit, q.Offset = reportMaxRows+1, 0

	// Jami bazada hisoblansa harakatlar öqilmaydi (reports_group.go). flt.checks har bir harakatga tegişli, guruh yiğindisiga emas.
	if !denyAll && len(flt.checks) == 0 {
		recs, n, ok, err := s.groupedInDB(r.Context(), rep, q.Where)
		if err != nil {
			writeError(w, err)
			return
		}
		if ok {
			s.signReport(rep, recs)
			s.writeReportResult(w, r, rep, recs, n, nil)
			return
		}
	}
	var recs []storage.Record
	if !denyAll {
		var err error
		if recs, err = s.Store.Find(r.Context(), q); err != nil {
			writeError(w, fmt.Errorf("report %q: o'qishda xato: %w", rep.Name, err))
			return
		}
	}
	if len(recs) > reportMaxRows {
		writeError(w, fmt.Errorf("report %q: manbada %d dan ortiq qator — filtr bering (?maydon=qiymat)", rep.Name, reportMaxRows))
		return
	}

	schemaNames(rep, recs)
	s.signReport(rep, recs)
	recs = flt.apply(recs)
	s.writeReportResult(w, r, rep, recs, len(recs), nil)
}

// schemaNames - bazadan kiçik harfda kelgan ustunlar sxemadagi nomiga ötadi (`taxamount` -> `taxAmount`): filtr, jami va kataklar qiymatni şu
// nom böyiça oladi.
func schemaNames(rep *metadata.ReportDef, recs []storage.Record) {
	for _, n := range rep.EffectiveSourceFields() {
		if n == strings.ToLower(n) {
			continue
		}
		for _, rec := range recs {
			if k := rec.Key(n); k != n {
				rec.Fields[n] = rec.Fields[k]
				delete(rec.Fields, k)
			}
		}
	}
}

// signReport - registr hisobotida çiqim resurslari manfiy.
func (s *Server) signReport(rep *metadata.ReportDef, recs []storage.Record) {
	if reg, ok := s.reg().Registers[rep.SourceName]; ok && rep.SourceKind == "register" {
		signRegisterResources(reg, recs)
	}
}

// writeReportResult - manbali hisobotning javobi. recs - manba qatorlari yoki bazada yiğilgan guruhlar, sourceRows - manbadagi
// qatorlar soni, dims - RegisterTurnover registrining ölçovlari (qoldiq jamisi uçun).
func (s *Server) writeReportResult(w http.ResponseWriter, r *http.Request, rep *metadata.ReportDef, recs []storage.Record, sourceRows int, dims []string) {
	res, rows, err := buildReportResult(rep, recs, sourceRows, dims)
	if err != nil {
		writeError(w, err)
		return
	}
	s.pivotLabels(r.Context(), res)
	hidden := s.hideReportColumns(r.Context(), rep, res)
	tree, err := reportTree(rep, rows, recs, dims, hidden)
	if err != nil {
		writeError(w, err)
		return
	}
	if tree != nil {
		res["query_totals"] = tree
	}
	writeJSON(w, http.StatusOK, res)
}

// signRegisterResources — registr resurslarini YO'NALISH bo'yicha ishoralaydi
// (2026-09-19): movement_kind=expense qatorlarda resurs manfiy bo'ladi (receipt
// o'zgarmaydi). Shunda hisobotdagi yig'indi qoldiqqa mos keladi (Ostatki
// semantikasi) va manbaning xom "musbat kiritilgan" qiymatlari yig'indini
// buzmaydi. Matn ustida ishlaydi, float yo'q, shkala saqlanadi; butun resurs - int64.
func signRegisterResources(reg *metadata.RegisterDef, recs []storage.Record) {
	for _, rec := range recs {
		if rec.Fields[metadata.MovementKindColumn] != metadata.MovementExpense {
			continue
		}
		for _, f := range reg.Resources {
			key := rec.Key(f.Name)
			switch v := rec.Fields[key].(type) {
			case string:
				rec.Fields[key] = negateDecimalText(v)
			case int64:
				rec.Fields[key] = -v
			}
		}
	}
}

// negateDecimalText — decimal matnning ishorasini almashtiradi ("5.000" ->
// "-5.000", "-2.50" -> "2.50"); nol o'zgarmaydi ("-0.00" hosil bo'lmaydi).
func negateDecimalText(s string) string {
	if strings.HasPrefix(s, "-") {
		return s[1:]
	}
	if d, err := decimal.NewFromString(s); err == nil && d.IsZero() {
		return s
	}
	return "-" + s
}

// reportRangeFilters — `<maydon>__from` (>=) va `<maydon>__to` (<=) parametrlarini
// storage shartlariga aylantiradi va ularsiz qolgan query'ni qaytaradi.
// Faqat timestamp/int maydonlar (decimal ustunda tartib taqqoslash SQLite'da
// matnli, ma'nosiz — storage/sqlite README).
func reportRangeFilters(rep *metadata.ReportDef, in url.Values) ([]storage.Condition, url.Values, error) {
	rest := url.Values{}
	var conds []storage.Condition
	for key, vals := range in {
		var op storage.Op
		var field string
		switch {
		case strings.HasSuffix(key, "__from"):
			op, field = storage.OpGte, strings.TrimSuffix(key, "__from")
		case strings.HasSuffix(key, "__to"):
			op, field = storage.OpLte, strings.TrimSuffix(key, "__to")
		default:
			rest[key] = vals
			continue
		}
		f, ok := rep.Field(field)
		if !ok {
			return nil, nil, fmt.Errorf("noma'lum query parametri %q", key)
		}
		if f.Type != metadata.TypeTimestamp && f.Type != metadata.TypeInt64 {
			return nil, nil, fmt.Errorf("query parametri %q: oraliq faqat timestamp yoki int maydon uchun (turi: %s)", key, f.Type)
		}
		if len(vals) == 0 || vals[0] == "" {
			continue
		}
		v, err := parseQueryValue(f, vals[0])
		if err != nil {
			return nil, nil, fmt.Errorf("query parametri %q: %w", key, err)
		}
		// 23:59:59 - şu soniya töliq: undan keyingi kasr ham davrga kiradi (oyna va dashbord davr oxirini şunday yuboradi).
		if at, ok := v.(time.Time); ok && op == storage.OpLte && at.Nanosecond() == 0 {
			op, v = storage.OpLt, at.Add(time.Second)
		}
		conds = append(conds, storage.Condition{Column: field, Op: op, Value: v})
	}
	return conds, rest, nil
}

// buildReportResult - javob va uning qatorlari (javobdagi tartibda, hamma maydoni bilan); svod jadvalda qatorlar nil.
func buildReportResult(rep *metadata.ReportDef, recs []storage.Record, sourceRows int, dims []string) (map[string]any, []map[string]any, error) {
	cols := rep.EffectiveColumns()
	colDefs := make([]metadata.FieldDef, len(cols))
	for i, c := range cols {
		colDefs[i], _ = rep.Field(c)
		if rep.GroupBucket[c] != "" {
			colDefs[i].Type = metadata.TypeString // davr bo'yicha guruhlangan: "2026-09" matni
		}
	}

	var rows []map[string]any
	if rep.Grouped() {
		var err error
		if rows, err = groupReportRows(rep, recs); err != nil {
			return nil, nil, err
		}
	} else {
		rows = make([]map[string]any, len(recs))
		for i, rec := range recs {
			rows[i] = rec.Fields
		}
	}

	if rep.PivotField != "" && rep.Grouped() {
		res, err := buildPivotResult(rep, rows, sourceRows)
		return res, nil, err
	}
	if len(rep.Calculated) > 0 {
		for _, row := range rows {
			applyReportCalcs(rep, row)
		}
	}

	if err := sortReportRows(rep, rows); err != nil {
		return nil, nil, err
	}

	out := make([]reportRow, len(rows))
	for i, row := range rows {
		cells := make(map[string]any, len(cols))
		for _, c := range cols {
			cells[c] = row[c]
		}
		styles, err := reportStyles(rep, row)
		if err != nil {
			return nil, nil, err
		}
		out[i] = reportRow{Cells: cells, Styles: styles}
	}

	var totals map[string]any
	if len(rep.Totals) > 0 {
		var err error
		if totals, err = reportTotals(rep, rows, recs, dims); err != nil {
			return nil, nil, err
		}
	}
	return map[string]any{
		"name": rep.Name, "title": rep.Title, "synonyms": synJSON(rep.Synonyms), "source": rep.Source, "grouped": rep.Grouped(),
		"columns": fieldsJSON(colDefs), "rows": out, "totals": totals, "source_rows": sourceRows,
		"chart": reportChartJSON(rep), "drill": resultDrillJSON(rep, cols),
	}, rows, nil
}

// sumReport — Totals maydonlarining yig'indisi (aniq decimal/int).
func sumReport(rep *metadata.ReportDef, rows []map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(rep.Totals))
	for _, name := range rep.Totals {
		f, _ := rep.Field(name)
		if f.Type == metadata.TypeInt64 {
			var sum int64
			for _, row := range rows {
				n, err := toInt64(row[name])
				if err != nil {
					return nil, fmt.Errorf("report %q: %q: %w", rep.Name, name, err)
				}
				sum += n
			}
			out[name] = sum
			continue
		}
		sum := decimal.Zero
		for _, row := range rows {
			d, err := toDecimal(row[name])
			if err != nil {
				return nil, fmt.Errorf("report %q: %q: %w", rep.Name, name, err)
			}
			sum = sum.Add(d)
		}
		out[name] = sum.StringFixed(int32(f.Scale))
	}
	return out, nil
}

func groupReportRows(rep *metadata.ReportDef, recs []storage.Record) ([]map[string]any, error) {
	type acc struct {
		row  map[string]any
		dec  map[string]decimal.Decimal
		ints map[string]int64
	}
	groups := map[string]*acc{}
	var order []string
	for _, rec := range recs {
		key := reportGroupKey(rep, rec.Fields)
		a, ok := groups[key]
		if !ok {
			a = &acc{row: map[string]any{}, dec: map[string]decimal.Decimal{}, ints: map[string]int64{}}
			for _, g := range rep.GroupBy {
				a.row[g] = groupValue(rep, g, rec.Fields[g])
			}
			groups[key] = a
			order = append(order, key)
		}
		for _, t := range rep.Totals {
			f, _ := rep.Field(t)
			if f.Type == metadata.TypeInt64 {
				n, err := toInt64(rec.Fields[t])
				if err != nil {
					return nil, fmt.Errorf("report %q: %q: %w", rep.Name, t, err)
				}
				a.ints[t] += n
				continue
			}
			d, err := toDecimal(rec.Fields[t])
			if err != nil {
				return nil, fmt.Errorf("report %q: %q: %w", rep.Name, t, err)
			}
			a.dec[t] = a.dec[t].Add(d)
		}
	}
	rows := make([]map[string]any, 0, len(order))
	for _, key := range order {
		a := groups[key]
		for _, t := range rep.Totals {
			f, _ := rep.Field(t)
			if f.Type == metadata.TypeInt64 {
				a.row[t] = a.ints[t]
			} else {
				a.row[t] = a.dec[t].StringFixed(int32(f.Scale))
			}
		}
		rows = append(rows, a.row)
	}
	return rows, nil
}

// groupValue — guruhlash qiymati: davr bo'yicha guruhlangan timestamp maydoni
// uchun "2026-09-18" / "2026-09" / "2026" matni (ISO — leksik tartib to'g'ri).
func groupValue(rep *metadata.ReportDef, field string, v any) any {
	bucket := rep.GroupBucket[field]
	if bucket == "" {
		return v
	}
	var t time.Time
	switch x := v.(type) {
	case time.Time:
		t = x
	case string:
		p, err := time.Parse(time.RFC3339Nano, x)
		if err != nil {
			return x
		}
		t = p
	default:
		return v
	}
	t = t.UTC()
	switch bucket {
	case "year":
		return t.Format("2006")
	case "month":
		return t.Format("2006-01")
	default:
		return t.Format("2006-01-02")
	}
}

func toDecimal(v any) (decimal.Decimal, error) {
	switch x := v.(type) {
	case nil:
		return decimal.Zero, nil
	case string:
		return decimal.NewFromString(x)
	case int64:
		return decimal.NewFromInt(x), nil
	case []byte:
		return decimal.NewFromString(string(x))
	default:
		return decimal.Zero, fmt.Errorf("decimal sifatida o'qib bo'lmadi: %T", v)
	}
}

func toInt64(v any) (int64, error) {
	switch x := v.(type) {
	case nil:
		return 0, nil
	case int64:
		return x, nil
	case int:
		return int64(x), nil
	default:
		return 0, fmt.Errorf("butun son sifatida o'qib bo'lmadi: %T", v)
	}
}

// sortReportRows — Sort qoidalari bo'yicha barqaror tartiblash; guruhlangan
// hisobotda Sort bo'sh bo'lsa — group_by maydonlari bo'yicha.
func sortReportRows(rep *metadata.ReportDef, rows []map[string]any) error {
	keys := rep.Sort
	if len(keys) == 0 && rep.Grouped() {
		for _, g := range rep.GroupBy {
			keys = append(keys, metadata.ReportSort{Field: g})
		}
	}
	if len(keys) == 0 {
		return nil
	}
	var cmpErr error
	sort.SliceStable(rows, func(i, j int) bool {
		for _, k := range keys {
			f, _ := rep.Field(k.Field)
			c, err := compareReportValues(f, rows[i][k.Field], rows[j][k.Field])
			if err != nil && cmpErr == nil {
				cmpErr = err
			}
			if c == 0 {
				continue
			}
			if k.Desc {
				return c > 0
			}
			return c < 0
		}
		return false
	})
	return cmpErr
}

func compareReportValues(f metadata.FieldDef, a, b any) (int, error) {
	switch f.Type {
	case metadata.TypeDecimal:
		da, err := toDecimal(a)
		if err != nil {
			return 0, err
		}
		db, err := toDecimal(b)
		if err != nil {
			return 0, err
		}
		return da.Cmp(db), nil
	case metadata.TypeInt64:
		na, err := toInt64(a)
		if err != nil {
			return 0, err
		}
		nb, err := toInt64(b)
		if err != nil {
			return 0, err
		}
		switch {
		case na < nb:
			return -1, nil
		case na > nb:
			return 1, nil
		}
		return 0, nil
	case metadata.TypeTimestamp:
		ta, oka := a.(time.Time)
		tb, okb := b.(time.Time)
		if oka && okb {
			switch {
			case ta.Before(tb):
				return -1, nil
			case ta.After(tb):
				return 1, nil
			}
			return 0, nil
		}
	}
	return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)), nil
}

// reportStyles — har ustun uchun BIRINCHI mos kelgan qoidaning uslubi.
func reportStyles(rep *metadata.ReportDef, row map[string]any) (map[string]string, error) {
	var out map[string]string
	for _, rule := range rep.Format {
		if _, done := out[rule.Field]; done {
			continue
		}
		f, _ := rep.Field(rule.Field)
		ok, err := ruleMatches(f, rule, row[rule.Field])
		if err != nil {
			return nil, fmt.Errorf("report %q: format %q: %w", rep.Name, rule.Field, err)
		}
		if ok {
			if out == nil {
				out = map[string]string{}
			}
			out[rule.Field] = rule.Style
		}
	}
	return out, nil
}

func ruleMatches(f metadata.FieldDef, rule metadata.ReportFormatRule, v any) (bool, error) {
	var c int
	if f.Type.IsNumeric() {
		want, err := decimal.NewFromString(rule.Value)
		if err != nil {
			return false, fmt.Errorf("qoida qiymati %q son emas", rule.Value)
		}
		have, err := toDecimal(v)
		if err != nil {
			return false, err
		}
		c = have.Cmp(want)
	} else {
		c = strings.Compare(fmt.Sprint(v), rule.Value)
	}
	switch rule.Op {
	case "eq":
		return c == 0, nil
	case "ne":
		return c != 0, nil
	case "lt":
		return c < 0, nil
	case "le":
		return c <= 0, nil
	case "gt":
		return c > 0, nil
	default: // ge
		return c >= 0, nil
	}
}

// reportRLSGroup — hisobot manbasining RLS guruhi ("" — qator cheklovi yo'q: masalan buxgalteriya registri).
func reportRLSGroup(rep *metadata.ReportDef) string {
	switch rep.SourceKind {
	case "register", "register_turnover":
		return metadata.PermRegisters
	case "catalog":
		return metadata.PermCatalogs
	case "document":
		return metadata.PermDocuments
	case "information_register":
		return metadata.PermInfoRegisters
	case "accounting_register":
		return metadata.PermAccountingRegisters
	}
	return ""
}

// applyReportScope — manbali hisobotning Find so'roviga manba obyektining RLS shartini qo'shadi
// (natija foydalanuvchi ko'ra oladigan qatorlardan hisoblanadi). denyAll — hech qanday qator ko'rinmaydi;
// ok=false — javob yozilgan (xato).
func (s *Server) applyReportScope(w http.ResponseWriter, r *http.Request, q *storage.Query, group string, rep *metadata.ReportDef) (denyAll, ok bool) {
	if group == metadata.PermAccountingRegisters {
		ar, found := s.reg().AccountingRegister(rep.SourceName)
		if !found {
			return false, true
		}
		acc, err := s.ledgerAllowed(r.Context(), principalOf(r), ar)
		if err != nil {
			writeError(w, err)
			return false, false
		}
		if acc.Unrestricted {
			return false, true
		}
		cond, deny := ledgerScopeCond(acc)
		if !deny {
			q.Where = append(q.Where, cond)
		}
		return deny, true
	}
	sc := principalOf(r).scope(group, s.canonicalName(group, rep.SourceName), metadata.ActionRead)
	conds, deny, err := sc.conditions()
	if err != nil {
		writeRowForbidden(w, err)
		return false, false
	}
	q.Where = append(q.Where, conds...)
	return deny, true
}

// applyReportCalcs — qatorga hisoblanadigan ko'rsatkichlarni qo'shadi (aniq decimal, ketma-ket: keyingisi
// oldingisidan foydalanishi mumkin). Qiymat yo'q yoki nolga bo'lish — nil (bo'sh katak).
func applyReportCalcs(rep *metadata.ReportDef, row map[string]any) {
	vals := map[string]decimal.Decimal{}
	for k, v := range row {
		if d, ok := reportDecimal(v); ok {
			vals[k] = d
		}
	}
	for _, c := range rep.Calculated {
		if d, ok := c.Eval(vals); ok {
			row[c.Name] = d.StringFixed(c.Scale)
			vals[c.Name] = d
		} else {
			row[c.Name] = nil
		}
	}
}

func reportDecimal(v any) (decimal.Decimal, bool) {
	switch x := v.(type) {
	case string:
		d, err := decimal.NewFromString(x)
		return d, err == nil
	case int64:
		return decimal.NewFromInt(x), true
	case int:
		return decimal.NewFromInt(int64(x)), true
	case decimal.Decimal:
		return x, true
	}
	return decimal.Zero, false
}

// reportHidden - hisobot p uçun yaşirin maydonni işlatadimi.
func (s *Server) reportHidden(p *principal, rep *metadata.ReportDef) bool {
	g := reportRLSGroup(rep)
	if rep.Query != "" || g != metadata.PermCatalogs && g != metadata.PermDocuments && g != metadata.PermInfoRegisters {
		return false
	}
	hidden := p.hiddenSet(g, s.canonicalName(g, rep.SourceName))
	return slices.ContainsFunc(rep.EffectiveSourceFields(), func(n string) bool { return hidden[n] })
}

// reportOpen - hisobot p ga oçiladimi (runReport rad etadigan hollar): röyxatda va API tavsifida faqat oçiladigani turadi.
func (s *Server) reportOpen(p *principal, rep *metadata.ReportDef) bool {
	if rep.Query == "" {
		return !s.reportHidden(p, rep)
	}
	if p == nil || p.Admin {
		return true
	}
	if p.restricted() {
		return false
	}
	plan, err := query.Prepare(rep.Query, s.reg())
	return err == nil && queryReportRight(p, rep, plan) == nil
}
