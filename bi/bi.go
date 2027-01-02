// Package bi — dashbord yadrosi (0.30, BI-0; docs/bi.md): diagramma spetsifikatsiyasi
// "ölçovlar x ko'rsatkiçlar x filtrlar" -> so'rov tili -> natija. Diagramma SQL yozmaydi: so'rovni shu paket tuzadi,
// shuning uchun filtr, davr, drill, eksport va SI hamma diagrammaga bir xil qo'llanadi va yangi diagramma turi
// faqat çizuvçi (UI) bo'ladi. Hisob serverda, aniq decimal (float yo'q), faqat öqiş.
package bi

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

func init() {
	metadata.DatasetCheck = func(reg *metadata.SchemaRegistry, d *metadata.DatasetDef) error {
		for _, p := range d.Params() {
			if strings.HasPrefix(strings.ToLower(p.Name), "bi_") {
				return fmt.Errorf("&%s: bi_ bilan boşlanadigan parametr nomlari band", p.Name)
			}
		}
		m, err := compileModel(d)
		if err != nil {
			return err
		}
		// Har agregat ko'rsatkiç so'rov tilida tekşiriladi (ustunlar, turlar): ölçovsiz bir qatorli so'rov.
		for _, md := range d.Measures {
			mm := m.measures[md.Name]
			if mm.kind != kindSQL {
				continue
			}
			src := "SELECT " + query.FormatExpr(rewrite(mm.ast, nil)) + " AS m FROM " + dsSource(d) + " AS ds"
			plan, err := query.Prepare(src, reg)
			if err != nil {
				return fmt.Errorf("ko'rsatkiç %s: %w", md.Name, err)
			}
			if k := plan.Columns[0].Type.Kind; k != storage.ValDecimal && k != storage.ValInt && k != storage.ValNull {
				return fmt.Errorf("ko'rsatkiç %s: natija son bo'lishi kerak (%s)", md.Name, plan.Columns[0].Type)
			}
		}
		return nil
	}
}

// Request — diagramma so'rovi.
type Request struct {
	Dimensions []string       `json:"dimensions"` // ustun yoki sana ustuni bo'lagi: "customer", "date:month"
	Measures   []string       `json:"measures"`
	Filters    []Filter       `json:"filters"`
	Period     *Period        `json:"period"`
	Params     map[string]any `json:"params"` // dataset so'rovining &Parametrlari
	Sort       []Sort         `json:"sort"`
	Limit      int            `json:"limit"`
}

// Filter — `{field, op, value}`; op: eq, ne, gt, gte, lt, lte, in (values).
type Filter struct {
	Field  string `json:"field"`
	Op     string `json:"op"`
	Value  any    `json:"value"`
	Values []any  `json:"values"`
}

// Period — [Start, End) "devor soati"; Unit: day | week | month | quarter | year | custom (PREV_PERIOD surişi uchun).
type Period struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Unit  string    `json:"unit"`
}

// Sort — ölçov yoki ko'rsatkiç böyiça.
type Sort struct {
	Key  string `json:"key"`
	Desc bool   `json:"desc"`
}

// Column — natija ustuni: Kind "dimension" | "measure".
type Column struct {
	Name   string
	Kind   string
	Bucket string
	Field  metadata.FieldDef
}

// Result — jadval: qatorlar Columns tartibida.
type Result struct {
	Columns []Column
	Rows    [][]any
	Total   int // limitgaça bo'lgan qatorlar soni
}

const (
	// MaxRows — bitta so'rov natijasi (guruhlangan qatorlar) çegarasi.
	MaxRows = 100000
	// DefaultLimit / MaxLimit — javobdagi qatorlar.
	DefaultLimit = 1000
	MaxLimit     = 10000
)

var buckets = map[string]bool{"day": true, "week": true, "month": true, "quarter": true, "year": true}

var filterOps = map[string]string{"eq": "=", "ne": "<>", "gt": ">", "gte": ">=", "lt": "<", "lte": "<="}

// periodStartParams / periodEndParams — davrni dataset so'rovi parametrlariga (api'dagi hisobotlar bilan bir xil).
var periodStartParams = []string{"PeriodStart", "From", "DateFrom", "Begin", "MonthStart"}
var periodEndParams = query.PeriodEndParams

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ErrBadRequest — so'rov spetsifikatsiyasi xatosi (400).
var ErrBadRequest = errors.New("bi")

func badf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrBadRequest, fmt.Sprintf(format, a...))
}

type dim struct {
	key    string // so'rovdagi yozuv
	field  metadata.FieldDef
	bucket string
	expr   query.Expr
}

// Run — so'rovni bajaradi.
func Run(ctx context.Context, eng storage.Engine, reg *metadata.SchemaRegistry, ds *metadata.DatasetDef, req Request) (*Result, error) {
	m, err := compileModel(ds)
	if err != nil {
		return nil, err
	}
	if len(req.Measures) == 0 && len(req.Dimensions) == 0 {
		return nil, badf("kamida bitta ölçov yoki ko'rsatkiç kerak")
	}
	// Ölçovlar.
	var dims []dim
	seenDim := map[string]bool{}
	for _, k := range req.Dimensions {
		name, bucket, _ := strings.Cut(k, ":")
		f, ok := ds.Field(name)
		if !ok {
			return nil, badf("ölçov %q: Dataset.%s da bunday ustun yo'q", k, ds.Name)
		}
		if seenDim[k] {
			return nil, badf("ölçov %q takrorlandi", k)
		}
		seenDim[k] = true
		src := "ds." + name
		if bucket != "" {
			if !buckets[bucket] || f.Type != metadata.TypeTimestamp {
				return nil, badf("ölçov %q: bo'lak (day, week, month, quarter, year) faqat sana ustunida", k)
			}
			src = "BEGINOFPERIOD(ds." + name + ", '" + bucket + "')"
		}
		e, err := query.ParseExpr(src)
		if err != nil {
			return nil, err
		}
		dims = append(dims, dim{key: k, field: f, bucket: bucket, expr: e})
	}
	// Kerakli ko'rsatkiçlar: so'ralganlar va ular tayanadiganlar.
	need := map[string]bool{}
	var add func(n string) error
	add = func(n string) error {
		mm, ok := m.measures[n]
		if !ok {
			return badf("ko'rsatkiç %q: Dataset.%s da yo'q", n, ds.Name)
		}
		if need[n] {
			return nil
		}
		need[n] = true
		if mm.kind == kindShift {
			return add(mm.base)
		}
		for _, r := range mm.refs {
			if err := add(r); err != nil {
				return err
			}
		}
		return nil
	}
	for _, n := range req.Measures {
		if err := add(n); err != nil {
			return nil, err
		}
	}
	// Vaqt funksiyalari: davr va sana ölçovi qoidalari.
	shifts := map[string][]string{} // PREV_YEAR -> asos ko'rsatkiçlar
	for n := range need {
		mm := m.measures[n]
		if mm.kind != kindShift {
			continue
		}
		if req.Period == nil {
			return nil, badf("ko'rsatkiç %s (%s): davr (period) berilishi kerak", n, mm.shift)
		}
		for _, d := range dims {
			if d.field.Name != ds.DateField {
				continue
			}
			if mm.shift != "PREV_YEAR" || (d.bucket != "month" && d.bucket != "quarter" && d.bucket != "year") {
				return nil, badf("ko'rsatkiç %s: %s sana ölçovi %q bilan işlamaydi (PREV_YEAR - faqat month, quarter, year bo'lagi bilan)", n, mm.shift, d.key)
			}
		}
		if !contains(shifts[mm.shift], mm.base) {
			shifts[mm.shift] = append(shifts[mm.shift], mm.base)
		}
	}
	var sqlNames []string
	for _, md := range ds.Measures { // dataset tartibida - barqaror SQL
		if need[md.Name] && m.measures[md.Name].kind == kindSQL {
			sqlNames = append(sqlNames, md.Name)
		}
	}

	main, err := runOne(ctx, eng, reg, ds, m, dims, sqlNames, req, req.Period)
	if err != nil {
		return nil, err
	}
	rows := main // kalit -> qiymatlar
	for _, fn := range sortedKeys(shifts) {
		p := shiftPeriod(*req.Period, fn)
		sh, err := runOne(ctx, eng, reg, ds, m, dims, shifts[fn], req, &p)
		if err != nil {
			return nil, err
		}
		for _, r := range sh.order {
			sr := sh.rows[r]
			dimsVals := sr.dims
			if fn == "PREV_YEAR" {
				dimsVals = shiftDateDims(dims, sr.dims, ds.DateField, 1)
			}
			key := rowKey(dimsVals)
			tr, ok := rows.rows[key]
			if !ok {
				tr = &row{dims: dimsVals, vals: map[string]any{}}
				rows.rows[key] = tr
				rows.order = append(rows.order, key)
			}
			for n := range need {
				if mm := m.measures[n]; mm.kind == kindShift && mm.shift == fn {
					tr.vals[n] = sr.vals[mm.base]
				}
			}
		}
	}
	// Hosila ko'rsatkiçlar (bog'liqlik tartibida).
	var derived []string
	done := map[string]bool{}
	var order func(n string)
	order = func(n string) {
		if done[n] {
			return
		}
		done[n] = true
		for _, r := range m.measures[n].refs {
			order(r)
		}
		if m.measures[n].kind == kindDerived && need[n] {
			derived = append(derived, n)
		}
	}
	for _, md := range ds.Measures {
		order(md.Name)
	}
	for _, key := range rows.order {
		r := rows.rows[key]
		for _, n := range derived {
			mm := m.measures[n]
			v, err := mm.form.Eval(rowEnv(r.vals))
			if err != nil {
				r.vals[n] = nil // NULL qiymatli yoki nolga bo'liş - bo'ş katak
				continue
			}
			r.vals[n] = v.StringFixed(int32(derivedScale(mm.def)))
		}
	}

	// Natija ustunlari.
	res := &Result{}
	for _, d := range dims {
		f := d.field
		f.Name = d.key
		res.Columns = append(res.Columns, Column{Name: d.key, Kind: "dimension", Bucket: d.bucket, Field: f})
	}
	for _, n := range req.Measures {
		res.Columns = append(res.Columns, Column{Name: n, Kind: "measure", Field: measureField(m.measures[n], main.types)})
	}
	for _, key := range rows.order {
		r := rows.rows[key]
		out := make([]any, 0, len(res.Columns))
		out = append(out, r.dims...)
		for _, n := range req.Measures {
			out = append(out, r.vals[n])
		}
		res.Rows = append(res.Rows, out)
	}
	if err := sortRows(res, req.Sort); err != nil {
		return nil, err
	}
	res.Total = len(res.Rows)
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	if len(res.Rows) > limit {
		res.Rows = res.Rows[:limit]
	}
	return res, nil
}

type row struct {
	dims []any
	vals map[string]any
}

type resultSet struct {
	rows  map[string]*row
	order []string
	types map[string]storage.ColType
}

// runOne — bitta davr uçun SQL: SELECT ölçovlar, agregatlar FROM (dataset) AS ds WHERE ... GROUP BY ölçovlar.
func runOne(ctx context.Context, eng storage.Engine, reg *metadata.SchemaRegistry, ds *metadata.DatasetDef, m *model, dims []dim, names []string, req Request, period *Period) (*resultSet, error) {
	dimExprs := make([]query.Expr, len(dims))
	for i, d := range dims {
		dimExprs[i] = d.expr
	}
	var sel []string
	for i, d := range dims {
		sel = append(sel, fmt.Sprintf("%s AS d%d", query.FormatExpr(d.expr), i))
	}
	for i, n := range names {
		sel = append(sel, fmt.Sprintf("%s AS m%d", query.FormatExpr(rewrite(m.measures[n].ast, dimExprs)), i))
	}
	if len(sel) == 0 {
		sel = []string{"COUNT(*) AS bi_n"}
	}
	args := map[string]any{}
	for k, v := range req.Params {
		args[k] = v
	}
	var where []string
	known := map[string]bool{}
	for _, p := range ds.Params() {
		known[p.Name] = true
	}
	if period != nil {
		usedParam := false
		for _, n := range periodStartParams {
			if known[n] {
				args[n], usedParam = period.Start.UTC().Format(time.RFC3339), true
			}
		}
		for _, n := range periodEndParams {
			if known[n] {
				args[n], usedParam = period.End.UTC().Format(time.RFC3339), true
			}
		}
		if ds.DateField != "" {
			where = append(where, fmt.Sprintf("ds.%s >= &bi_start AND ds.%s < &bi_end", ds.DateField, ds.DateField))
			args["bi_start"], args["bi_end"] = period.Start.UTC().Format(time.RFC3339), period.End.UTC().Format(time.RFC3339)
		} else if !usedParam {
			return nil, badf("Dataset.%s davrga bog'liq emas: date_field yoki &PeriodStart/&PeriodEnd parametri kerak", ds.Name)
		}
	}
	for i, f := range req.Filters {
		if f.Op == "none" { // qator çeklovi: hech narsa ko'rinmaydi (api)
			where = append(where, "1 = 0")
			continue
		}
		col, ok := ds.Field(f.Field)
		if !ok || !identRe.MatchString(f.Field) {
			return nil, badf("filtr %q: Dataset.%s da bunday ustun yo'q", f.Field, ds.Name)
		}
		_ = col
		if f.Op == "in" {
			if len(f.Values) == 0 || len(f.Values) > 1000 {
				return nil, badf("filtr %s in: 1..1000 qiymat", f.Field)
			}
			ph := make([]string, len(f.Values))
			for j, v := range f.Values {
				name := fmt.Sprintf("bi_f%d_%d", i, j)
				ph[j] = "&" + name
				args[name] = v
			}
			where = append(where, fmt.Sprintf("ds.%s IN (%s)", f.Field, strings.Join(ph, ", ")))
			continue
		}
		op, ok := filterOps[f.Op]
		if !ok {
			return nil, badf("filtr %s: op %q noma'lum (eq, ne, gt, gte, lt, lte, in)", f.Field, f.Op)
		}
		name := fmt.Sprintf("bi_f%d", i)
		args[name] = f.Value
		where = append(where, fmt.Sprintf("ds.%s %s &%s", f.Field, op, name))
	}
	src := "SELECT " + strings.Join(sel, ", ") + " FROM " + dsSource(ds) + " AS ds"
	if len(where) > 0 {
		src += " WHERE " + strings.Join(where, " AND ")
	}
	if len(dims) > 0 && len(names) > 0 {
		g := make([]string, len(dims))
		for i, d := range dims {
			g[i] = query.FormatExpr(d.expr)
		}
		src += " GROUP BY " + strings.Join(g, ", ")
	} else if len(dims) > 0 {
		src = strings.Replace(src, "SELECT ", "SELECT DISTINCT ", 1)
	}
	plan, err := query.Prepare(src, reg)
	if err != nil {
		return nil, err
	}
	if err := query.ExclusiveEnd(plan); err != nil {
		return nil, err
	}
	res, err := query.RunPlan(ctx, eng, plan, args, storage.QueryOptions{MaxRows: MaxRows})
	if err != nil {
		return nil, err
	}
	out := &resultSet{rows: map[string]*row{}, types: map[string]storage.ColType{}}
	for i, n := range names {
		out.types[n] = res.Columns[len(dims)+i].Type
	}
	for _, vals := range res.Rows {
		r := &row{dims: append([]any(nil), vals[:len(dims)]...), vals: map[string]any{}}
		for i, n := range names {
			r.vals[n] = vals[len(dims)+i]
		}
		key := rowKey(r.dims)
		out.rows[key] = r
		out.order = append(out.order, key)
	}
	return out, nil
}

func rowKey(vals []any) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		if t, ok := v.(time.Time); ok {
			parts[i] = t.UTC().Format(time.RFC3339Nano)
		} else {
			parts[i] = fmt.Sprint(v)
		}
	}
	return strings.Join(parts, "\x1f")
}

// shiftPeriod — vaqt funksiyasi uçun davr.
func shiftPeriod(p Period, fn string) Period {
	switch fn {
	case "PREV_YEAR":
		return Period{Start: p.Start.AddDate(-1, 0, 0), End: p.End.AddDate(-1, 0, 0), Unit: p.Unit}
	case "YTD":
		last := p.End.Add(-time.Nanosecond)
		return Period{Start: time.Date(last.Year(), 1, 1, 0, 0, 0, 0, time.UTC), End: p.End, Unit: "custom"}
	}
	return ShiftBack(p, 1) // PREV_PERIOD
}

// ShiftBack — davrni k ta orqaga: oy/çorak/yil - kalendar böyiça, hafta/kun - kunlar, boşqa - uzunlik böyiça.
func ShiftBack(p Period, k int) Period {
	switch p.Unit {
	case "month", "quarter", "year":
		if mo := monthsBetween(p.Start, p.End); mo > 0 {
			return Period{Start: p.Start.AddDate(0, -mo*k, 0), End: p.End.AddDate(0, -mo*k, 0), Unit: p.Unit}
		}
	case "week", "day":
		if days := int(p.End.Sub(p.Start).Hours() / 24); days > 0 {
			return Period{Start: p.Start.AddDate(0, 0, -days*k), End: p.End.AddDate(0, 0, -days*k), Unit: p.Unit}
		}
	}
	d := p.End.Sub(p.Start)
	return Period{Start: p.Start.Add(-d * time.Duration(k)), End: p.End.Add(-d * time.Duration(k)), Unit: p.Unit}
}

func monthsBetween(a, b time.Time) int {
	if a.Day() != 1 || b.Day() != 1 || a.Hour()+a.Minute()+a.Second() != 0 || b.Hour()+b.Minute()+b.Second() != 0 {
		return 0
	}
	return (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
}

// shiftDateDims — ötgan yil natijasidagi sana ölçovini joriy yilga surish (kalit böyiça birlaştiriş uçun).
func shiftDateDims(dims []dim, vals []any, dateField string, years int) []any {
	out := append([]any(nil), vals...)
	for i, d := range dims {
		if d.field.Name == dateField {
			if t, ok := out[i].(time.Time); ok {
				out[i] = t.AddDate(years, 0, 0)
			}
		}
	}
	return out
}

type rowEnv map[string]any

var errNull = errors.New("null")

func (e rowEnv) Value(name string) (decimal.Decimal, error) {
	v := e[name]
	if v == nil {
		return decimal.Zero, errNull
	}
	return decimal.NewFromString(fmt.Sprint(v))
}

func (e rowEnv) Sum(string, string) (decimal.Decimal, error) {
	return decimal.Zero, fmt.Errorf("sum() ko'rsatkiçda yo'q")
}

func derivedScale(d *metadata.MeasureDef) int {
	if d.Scale != nil {
		return *d.Scale
	}
	return 2
}

func measureField(mm *measure, types map[string]storage.ColType) metadata.FieldDef {
	f := metadata.FieldDef{Name: mm.def.Name, Type: metadata.TypeDecimal, Precision: 38, Synonyms: mm.def.Synonyms}
	name := mm.def.Name
	if mm.kind == kindShift {
		name = mm.base
	}
	switch {
	case mm.kind == kindDerived:
		f.Scale = derivedScale(mm.def)
	case types[name].Kind == storage.ValInt:
		f.Type = metadata.TypeInt64
	default:
		f.Scale = types[name].Scale
	}
	return f
}

func sortRows(res *Result, keys []Sort) error {
	idx := map[string]int{}
	for i, c := range res.Columns {
		idx[c.Name] = i
	}
	if len(keys) == 0 { // standart: ölçovlar böyiça ösiş
		for _, c := range res.Columns {
			if c.Kind == "dimension" {
				keys = append(keys, Sort{Key: c.Name})
			}
		}
	}
	for _, k := range keys {
		if _, ok := idx[k.Key]; !ok {
			return badf("saralaş %q: natijada bunday ustun yo'q", k.Key)
		}
	}
	sort.SliceStable(res.Rows, func(a, b int) bool {
		for _, k := range keys {
			c := compare(res.Rows[a][idx[k.Key]], res.Rows[b][idx[k.Key]])
			if c != 0 {
				if k.Desc {
					return c > 0
				}
				return c < 0
			}
		}
		return false
	})
	return nil
}

// compare — NULL oxirida; son - decimal; vaqt; qolgani matn.
func compare(a, b any) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	if ta, ok := a.(time.Time); ok {
		if tb, ok := b.(time.Time); ok {
			return ta.Compare(tb)
		}
	}
	if ia, ok := a.(int64); ok {
		if ib, ok := b.(int64); ok {
			switch {
			case ia < ib:
				return -1
			case ia > ib:
				return 1
			}
			return 0
		}
	}
	sa, sb := fmt.Sprint(a), fmt.Sprint(b)
	if da, err := decimal.NewFromString(sa); err == nil {
		if db, err := decimal.NewFromString(sb); err == nil {
			return da.Cmp(db)
		}
	}
	return strings.Compare(sa, sb)
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// dsSource — so'rovdagi manba: nusxa - `Dataset.X` jadvali, jonli - dataset so'rovi içki so'rov sifatida.
func dsSource(d *metadata.DatasetDef) string {
	if d.Snapshot() {
		return "Dataset." + quoteName(d.Name)
	}
	return "(" + d.Query + ")"
}

// quoteName — nom zaxiralangan so'z bo'lsa qo'şhtirnoqda.
func quoteName(n string) string { return `"` + strings.ReplaceAll(n, `"`, `""`) + `"` }
