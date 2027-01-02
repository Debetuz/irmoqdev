package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// `query:` manbali hisobot (2026-09-23) — hisobot ta'rifidagi so'rov tili matni
// (docs/query_language.md) bajariladi. Manbali hisobotdan farqi:
//
//   - filtr formasi so'rovning `&Parametr`laridan quriladi (manba maydonlari
//     bo'yicha teng-filtr emas); har bir parametr MAJBURIY — berilmasa aniq xato
//     (jim "hammasi" o'rniga);
//   - guruhlash/jami/tartib so'rov matnining o'zida — Go tomonida qayta
//     guruhlanmaydi; `TOTALS` bo'lsa javobga `query_totals` daraxti qo'shiladi;
//   - YAML'dagi `format:`/`chart:` (taqdimot) so'rov ustunlari ustida ishlaydi —
//     manbali hisobot bilan bir xil kod (reportStyles, reportChartJSON).
//   - har manbaga öqiş huquqi şart (queryReportRight).
func (s *Server) runQueryReport(w http.ResponseWriter, r *http.Request, rep *metadata.ReportDef) {
	plan, err := query.Prepare(rep.Query, s.reg())
	if err == nil {
		err = queryReportRight(principalOf(r), rep, plan)
	}
	if err == nil {
		err = query.ExclusiveEnd(plan) // davr oxiri - keyingi kunning boşi: u davrga kirmaydi
	}
	if err != nil {
		writeError(w, err)
		return
	}
	params := rep.QueryParams()
	known := make(map[string]bool, len(params))
	args := make(map[string]any, len(params))
	for _, p := range params {
		known[p.Name] = true
		v := r.URL.Query().Get(p.Name)
		if v == "" && p.Type == metadata.TypeTimestamp {
			v = builtinDateParam(p.Name, s.now()) // &MonthStart va h.k. (2026-12-01)
		}
		if v == "" {
			writeError(w, fmt.Errorf("report %q: &%s parametri berilmagan (?%s=...)", rep.Name, p.Name, p.Name))
			return
		}
		args[p.Name] = v // matn: BindArgs turga qarab o'giradi (decimal — aniq, float yo'q)
	}
	for name := range r.URL.Query() {
		if !known[name] {
			writeError(w, fmt.Errorf("report %q: noma'lum parametr %q", rep.Name, name))
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	res, err := query.RunPlan(ctx, s.Store, plan, args, storage.QueryOptions{MaxRows: reportMaxRows})
	if err != nil {
		writeError(w, err)
		return
	}

	cols := rep.EffectiveColumns()
	colDefs := make([]metadata.FieldDef, len(cols))
	for i, c := range cols {
		colDefs[i], _ = rep.Field(c)
	}
	rows := make([]reportRow, len(res.Rows))
	for i, vals := range res.Rows {
		cells := make(map[string]any, len(cols))
		for j, c := range res.Columns {
			if j < len(vals) {
				cells[c.Name] = vals[j]
			}
		}
		styles, err := reportStyles(rep, cells)
		if err != nil {
			writeError(w, err)
			return
		}
		rows[i] = reportRow{Cells: cells, Styles: styles}
	}

	out := map[string]any{
		"name": rep.Name, "title": rep.Title, "synonyms": synJSON(rep.Synonyms), "source": "query", "grouped": false,
		"columns": fieldsJSON(colDefs), "rows": rows, "totals": nil, "source_rows": len(res.Rows),
		"chart": reportChartJSON(rep), "drill": reportDrillJSON(rep),
	}
	out["query_totals"] = placeTotals(rep, res.Totals, s.hideReportColumns(r.Context(), rep, out))
	writeJSON(w, http.StatusOK, out)
}

// placedTotals - TOTALS daraxti va har jamlanma turadigan ustun: ekran, CSV va Excel bir xil çizadi.
type placedTotals struct {
	*query.TotalsResult
	// Fields - totals tartibida; turi jamlanmaniki (havola ustunidagi COUNT - son). Natijada bunday nomli ustun bölmasa,
	// jamlanma jadval oxiridagi öz ustunida turadi. Foydalanuvçi ustunni yaşirsa: app.js totalsRows, xlsxTotals.show.
	Fields []fieldJSON `json:"totals_fields"`
	// Groups - Levels tartibida, guruh ustunlari: öçiq opsiya ustunni natijadan yaşirsa ham (hideReportColumns) guruh nomi
	// öz turida çiqadi.
	Groups []fieldJSON `json:"totals_groups"`
}

// placeTotals - jamlanma avval öz nomidagi ustunga, bölmasa u hisoblangan ustunga qöyiladi. Ustunsiz COUNT(*), band ustun
// (bir ustunning ikkinçi jamlanmasi) va guruh ustuni (unda guruh nomi turadi) uçun öz ustuni oçiladi: heç biri yöqolmaydi.
// hidden - öçiq opsiya yaşirgan ustunlar: şulardan hisoblangan jamlanma ustuni bilan birga yaşirinadi, boşqasi ularga qöyilmaydi.
func placeTotals(rep *metadata.ReportDef, res *query.TotalsResult, hidden map[string]bool) *placedTotals {
	if res == nil {
		return nil
	}
	busy, names := map[string]bool{}, map[string]string{} // names: kiçik harfda -> ustun nomi
	for _, c := range res.Columns {
		names[strings.ToLower(c.Name)] = c.Name
	}
	for _, l := range res.Levels {
		busy[l] = true
	}
	at := make([]string, len(res.Totals))
	take := func(i int, col string) {
		if col != "" && at[i] == "" && !busy[col] {
			at[i], busy[col] = col, true
		}
	}
	from := func(i int) string { // jamlanma hisoblangan ustun; COUNT(*) - ""
		if n := res.Source[i]; n >= 0 {
			return res.Columns[n].Name
		}
		return ""
	}
	for i, t := range res.Totals {
		if col := names[strings.ToLower(t.Name)]; !hidden[col] && !hidden[from(i)] {
			take(i, col)
		}
	}
	out := &placedTotals{TotalsResult: res, Fields: make([]fieldJSON, len(res.Totals))}
	fields := make([]metadata.FieldDef, len(res.Totals))
	for i, t := range res.Totals {
		var src metadata.FieldDef
		if col := from(i); col != "" {
			src, _ = rep.Field(col)
			if take(i, col); at[i] == "" && hidden[col] {
				at[i] = col
			}
		}
		if at[i] == "" {
			own := t.Name
			for names[strings.ToLower(own)] != "" {
				own += "_total"
			}
			names[strings.ToLower(own)] = own
			take(i, own)
		}
		f := src // MIN, MAX - ustunning öz turi
		switch t.Type.Kind {
		case storage.ValInt:
			f = metadata.FieldDef{Type: metadata.TypeInt64}
		case storage.ValDecimal:
			f = metadata.FieldDef{Type: metadata.TypeDecimal, Precision: t.Type.Precision, Scale: t.Type.Scale}
		}
		f.Name, f.Synonyms = at[i], nil // sarlavha ustunniki, öz ustunida - jamlanma nomi
		fields[i] = f
	}
	out.Fields = fieldsJSON(fields)
	groups := make([]metadata.FieldDef, len(res.Levels))
	for i, l := range res.Levels {
		groups[i], _ = rep.Field(l)
		groups[i].Name = l
	}
	out.Groups = fieldsJSON(groups)
	return out
}

// builtinDateParam — hisobot so'rovidagi o'rnatilgan sana parametrlari (2026-12-01,
// "shu oy" KPI'lari uchun): berilmasa server joriy vaqtidan "devor soati" sifatida
// (mahalliy sana/vaqt, Z bilan — UI va hujjat sanalari bilan bir xil qoida).
// Noma'lum nom — "" (parametr majburiyligicha qoladi).
func builtinDateParam(name string, now time.Time) string {
	wall := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), 0, time.UTC)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	var t time.Time
	switch name {
	case "Now":
		t = wall
	case "Today":
		t = day
	case "MonthStart", "From", "DateFrom", "Begin", "PeriodStart":
		t = month // davr boshi: joriy oy boshi (2026-12-01)
	case "NextMonthStart", "To", "DateTo", "End", "PeriodEnd":
		t = month.AddDate(0, 1, 0) // davr oxiri (chegara, < To): joriy oy (2026-12-01)
	case "QuarterStart":
		t = time.Date(now.Year(), time.Month((int(now.Month())-1)/3*3+1), 1, 0, 0, 0, 0, time.UTC)
	case "YearStart":
		t = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	default:
		return ""
	}
	return t.Format(time.RFC3339)
}

// builtinDateParamSynonyms — o'rnatilgan sana parametrlarining filtr formasidagi nomi (2026-12-01; avval
// identifikator "From"/"To" ko'rinardi).
// Davr oxiri formada oxirgi kun bölib kiritiladi (lastDayInput, api/ui/app.js), API'da esa u keyingi kun boşi (kirmaydi).
var builtinDateParamSynonyms = map[string]map[string]string{
	"Now":            {"en": "Now", "ru": "Момент", "uz-Cyrl": "Ҳозир", "uz-Latn": "Hozir"},
	"Today":          {"en": "Date", "ru": "Дата", "uz-Cyrl": "Сана", "uz-Latn": "Sana"},
	"MonthStart":     {"en": "Period from", "ru": "Период с", "uz-Cyrl": "Давр боши", "uz-Latn": "Davr boşi"},
	"From":           {"en": "Period from", "ru": "Период с", "uz-Cyrl": "Давр боши", "uz-Latn": "Davr boşi"},
	"DateFrom":       {"en": "Period from", "ru": "Период с", "uz-Cyrl": "Давр боши", "uz-Latn": "Davr boşi"},
	"PeriodStart":    {"en": "Period from", "ru": "Период с", "uz-Cyrl": "Давр боши", "uz-Latn": "Davr boşi"},
	"Begin":          {"en": "Period from", "ru": "Период с", "uz-Cyrl": "Давр боши", "uz-Latn": "Davr boşi"},
	"NextMonthStart": {"en": "Period to (inclusive)", "ru": "Период по (включительно)", "uz-Cyrl": "Даврнинг охирги куни", "uz-Latn": "Davrning oxirgi kuni"},
	"To":             {"en": "Period to (inclusive)", "ru": "Период по (включительно)", "uz-Cyrl": "Даврнинг охирги куни", "uz-Latn": "Davrning oxirgi kuni"},
	"DateTo":         {"en": "Period to (inclusive)", "ru": "Период по (включительно)", "uz-Cyrl": "Даврнинг охирги куни", "uz-Latn": "Davrning oxirgi kuni"},
	"PeriodEnd":      {"en": "Period to (inclusive)", "ru": "Период по (включительно)", "uz-Cyrl": "Даврнинг охирги куни", "uz-Latn": "Davrning oxirgi kuni"},
	"End":            {"en": "Period to (inclusive)", "ru": "Период по (включительно)", "uz-Cyrl": "Даврнинг охирги куни", "uz-Latn": "Davrning oxirgi kuni"},
	"QuarterStart":   {"en": "Quarter start", "ru": "Начало квартала", "uz-Cyrl": "Чорак боши", "uz-Latn": "Çorak boşi"},
	"YearStart":      {"en": "Year start", "ru": "Начало года", "uz-Cyrl": "Йил боши", "uz-Latn": "Yil boşi"},
}

// queryReportRight - `query:` hisobotining har manbasiga öqiş huquqi şart (O240, loyiha qarori 2027-01-02): hisobotni
// bajariş huquqi yopiq maʼlumotni oçmaydi.
func queryReportRight(p *principal, rep *metadata.ReportDef, plan *storage.PlanQuery) error {
	if p == nil || p.Admin {
		return nil
	}
	if closed := query.ClosedSources(plan, p.can); len(closed) > 0 {
		return &reportSourceError{report: rep.Name, sources: closed}
	}
	return nil
}

// reportSourceError - hisobot manbasiga huquq yöq. Matni faqat xatolar jurnalida: foydalanuvçiga manba nomi aytilmaydi.
type reportSourceError struct {
	report  string
	sources []string
}

func (e *reportSourceError) Error() string {
	return fmt.Sprintf("%v: Report.%s uçun öqiş huquqi kerak: %s", errForbidden, e.report, strings.Join(e.sources, ", "))
}

func (e *reportSourceError) Unwrap() error { return errForbidden }
