package api

import (
	"context"
	"fmt"
	"net/http"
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
func (s *Server) runQueryReport(w http.ResponseWriter, r *http.Request, rep *metadata.ReportDef) {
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
	res, err := query.Run(ctx, s.Store, s.reg(), rep.Query, args, storage.QueryOptions{MaxRows: reportMaxRows})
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
		"chart": reportChartJSON(rep), "drill": reportDrillJSON(rep), "query_totals": res.Totals,
	}
	s.hideReportColumns(r.Context(), rep, out)
	writeJSON(w, http.StatusOK, out)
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
	case "MonthStart", "From", "DateFrom", "Begin":
		t = month // davr boshi: joriy oy boshi (2026-12-01)
	case "NextMonthStart", "To", "DateTo", "End":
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
var builtinDateParamSynonyms = map[string]map[string]string{
	"Now":            {"en": "Now", "ru": "Момент", "uz-Cyrl": "Ҳозир", "uz-Latn": "Hozir"},
	"Today":          {"en": "Date", "ru": "Дата", "uz-Cyrl": "Сана", "uz-Latn": "Sana"},
	"MonthStart":     {"en": "Period from", "ru": "Период с", "uz-Cyrl": "Давр боши", "uz-Latn": "Davr boşi"},
	"From":           {"en": "Period from", "ru": "Период с", "uz-Cyrl": "Давр боши", "uz-Latn": "Davr boşi"},
	"DateFrom":       {"en": "Period from", "ru": "Период с", "uz-Cyrl": "Давр боши", "uz-Latn": "Davr boşi"},
	"Begin":          {"en": "Period from", "ru": "Период с", "uz-Cyrl": "Давр боши", "uz-Latn": "Davr boşi"},
	"NextMonthStart": {"en": "Period to (exclusive)", "ru": "Период по (не включая)", "uz-Cyrl": "Давр охири (кирмайди)", "uz-Latn": "Davr oxiri (kirmaydi)"},
	"To":             {"en": "Period to (exclusive)", "ru": "Период по (не включая)", "uz-Cyrl": "Давр охири (кирмайди)", "uz-Latn": "Davr oxiri (kirmaydi)"},
	"DateTo":         {"en": "Period to (exclusive)", "ru": "Период по (не включая)", "uz-Cyrl": "Давр охири (кирмайди)", "uz-Latn": "Davr oxiri (kirmaydi)"},
	"End":            {"en": "Period to (exclusive)", "ru": "Период по (не включая)", "uz-Cyrl": "Давр охири (кирмайди)", "uz-Latn": "Davr oxiri (kirmaydi)"},
	"QuarterStart":   {"en": "Quarter start", "ru": "Начало квартала", "uz-Cyrl": "Чорак боши", "uz-Latn": "Çorak boşi"},
	"YearStart":      {"en": "Year start", "ru": "Начало года", "uz-Cyrl": "Йил боши", "uz-Latn": "Yil boşi"},
}
