package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Hisob-kitob registri (CalculationRegister, §9, 2026-10-02). Yozuvlar FAQAT hujjatni o'tkazish orqali
// (`calculations.<Nom>.add`, Document.post_calc_registers) yoziladi; Unpost ularni o'chiradi. API faqat o'qish va hisoblash:
//
//	GET  /api/v1/calc-registers/{name}?<rekvizit|calculation_type|recorder_id|...>=..&limit=N&offset=M
//	GET  /api/v1/calc-registers/{name}/effective?from=&to=&registered_before=&<rekvizit>=..
//	      — har yozuv uchun HAQIQIY amal qilish davri ("actual"): ПВР'dagi siqib chiqarish (Displaces) grafi bo'yicha
//	      (bir guruh = displace_by rekvizitlari qiymati) kesishgan davr qismlari ayrilgan. registered_before —
//	      Перерасчет ko'rinishi: faqat shu vaqtgacha ro'yxatga olingan (registration_period) yozuvlar.
//	GET  /api/v1/calc-registers/{name}/base?from=&to=&by=a,b&calculation_types=T1,T2&resources=r1&<rekvizit>=..
//	      — bazaviy davr yig'indisi: davri to'liq siqib chiqarilmagan, period_start'i [from, to] ichidagi yozuvlar
//	      resurslari ANIQ decimal yig'indisi (guruhlash `by` rekvizitlari bo'yicha).
//	POST /api/v1/calc-registers/{name}/evaluate {"calculation_type": "...", "input": {...}} — tur formulasi (hech narsa yozilmaydi).
//
// Siqib chiqarish chegaralari: kesishgan davr qismlari siqib chiquvchi yozuvning boshi/oxirigacha (chegara nuqtalari
// "actual" oraliqlarida siqib chiquvchi tomondan chetlab o'tiladi). Siqib chiquvchi yozuvning o'zi boshqa tomondan
// siqib chiqarilgan bo'lsa ham u baribir amal qiladi (to'g'ridan-to'g'ri, ko'chma emas) — 1C'dagi kabi.

func (s *Server) lookupCalcRegister(name string) (*metadata.CalculationRegisterDef, error) {
	cr, ok := s.reg().CalculationRegister(name)
	if !ok {
		return nil, fmt.Errorf("%w: calculation_register %q sxemada yo'q", storage.ErrNotFound, name)
	}
	return cr, nil
}

func calcKnownFields(cr *metadata.CalculationRegisterDef) map[string]metadata.FieldDef {
	known := make(map[string]metadata.FieldDef)
	for _, f := range cr.Attributes {
		known[f.Name] = f
	}
	for _, f := range cr.Resources {
		known[f.Name] = f
	}
	var types []string
	for _, t := range cr.Chart().OrderedTypes() {
		types = append(types, t.Name)
	}
	known["calculation_type"] = metadata.FieldDef{Name: "calculation_type", Type: metadata.TypeEnum, Values: types}
	known["recorder_id"] = implicitStringField("recorder_id")
	known["recorder_type"] = implicitStringField("recorder_type")
	known["source_id"] = implicitStringField("source_id")
	for _, n := range []string{"period_start", "period_end", "registration_period"} {
		known[n] = implicitTimestampField(n)
	}
	return known
}

func (s *Server) handleCalcRegisterFind(w http.ResponseWriter, r *http.Request) {
	cr, err := s.lookupCalcRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	q := storage.Query{Table: postgres.CalcRegisterTable(cr.Name), OrderBy: []string{"period_start", "id"}}
	if err := applyListFilters(&q, r, calcKnownFields(cr)); err != nil {
		writeError(w, err)
		return
	}
	recs, err := s.Store.Find(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("calculation_register %q: o'qishda xato: %w", cr.Name, err))
		return
	}
	out := make([]map[string]any, len(recs))
	for i, rec := range recs {
		out[i] = recordJSON(rec)
	}
	writeJSON(w, http.StatusOK, out)
}

// --- siqib chiqarish hisobi (sof funksiya, testlanadi) ---

type calcInterval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type calcRow struct {
	typ        string
	start, end time.Time
	group      string
}

// effectiveIntervals — har qator uchun siqib chiqarilmagan davr qismlari (qatorlar tartibida). Bir guruhdagi qatorlar
// o'rtasida: D.typ ПВР'da R.typ'ni siqib chiqarsa va davrlar kesishsa, R'dan [D.start, D.end] ayriladi.
func effectiveIntervals(chart *metadata.ChartOfCalculationsDef, rows []calcRow) [][]calcInterval {
	byGroup := map[string][]int{}
	for i, r := range rows {
		byGroup[r.group] = append(byGroup[r.group], i)
	}
	out := make([][]calcInterval, len(rows))
	for _, idxs := range byGroup {
		for _, i := range idxs {
			segs := []calcInterval{{rows[i].start, rows[i].end}}
			for _, j := range idxs {
				if i == j {
					continue
				}
				dt, ok := chart.Type(rows[j].typ)
				if !ok {
					continue
				}
				displaces := false
				for _, n := range dt.Displaces {
					displaces = displaces || n == rows[i].typ
				}
				if !displaces {
					continue
				}
				segs = subtractInterval(segs, rows[j].start, rows[j].end)
			}
			out[i] = segs
		}
	}
	return out
}

// subtractInterval — segmentlardan [ds, de] ni ayiradi.
func subtractInterval(segs []calcInterval, ds, de time.Time) []calcInterval {
	var out []calcInterval
	for _, sg := range segs {
		if de.Before(sg.Start) || ds.After(sg.End) { // kesishmaydi
			out = append(out, sg)
			continue
		}
		if ds.After(sg.Start) {
			out = append(out, calcInterval{sg.Start, ds})
		}
		if de.Before(sg.End) {
			out = append(out, calcInterval{de, sg.End})
		}
	}
	return out
}

// loadCalcRows — filtrlangan yozuvlar va ularning guruh kaliti bilan hisob qatorlari.
func (s *Server) loadCalcRows(r *http.Request, cr *metadata.CalculationRegisterDef, skip map[string]bool) ([]storage.Record, []calcRow, *time.Time, error) {
	q := storage.Query{Table: postgres.CalcRegisterTable(cr.Name), OrderBy: []string{"period_start", "id"}}
	r2 := r.Clone(r.Context())
	vals := r2.URL.Query()
	var registeredBefore *time.Time
	for k := range skip {
		if k == "registered_before" {
			if raw := vals.Get(k); raw != "" {
				t, err := time.Parse(time.RFC3339, raw)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("query parametri \"registered_before\" RFC3339 bo'lishi kerak: %w", err)
				}
				registeredBefore = &t
			}
		}
		vals.Del(k)
	}
	r2.URL.RawQuery = vals.Encode()
	if err := applyListFilters(&q, r2, calcKnownFields(cr)); err != nil {
		return nil, nil, nil, err
	}
	if registeredBefore != nil {
		q.Where = append(q.Where, storage.Condition{Column: "registration_period", Op: storage.OpLte, Value: *registeredBefore})
	}
	recs, err := s.Store.Find(r.Context(), q)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("calculation_register %q: o'qishda xato: %w", cr.Name, err)
	}
	keyAttrs := cr.DisplaceBy
	if len(keyAttrs) == 0 {
		for _, f := range cr.Attributes {
			keyAttrs = append(keyAttrs, f.Name)
		}
	}
	rows := make([]calcRow, len(recs))
	for i, rec := range recs {
		parts := make([]string, len(keyAttrs))
		for j, a := range keyAttrs {
			parts[j] = fmt.Sprint(rec.Fields[a])
		}
		st, _ := rec.Fields["period_start"].(time.Time)
		en, _ := rec.Fields["period_end"].(time.Time)
		typ, _ := rec.Fields["calculation_type"].(string)
		rows[i] = calcRow{typ: typ, start: st, end: en, group: strings.Join(parts, "\x1f")}
	}
	return recs, rows, registeredBefore, nil
}

func (s *Server) handleCalcRegisterEffective(w http.ResponseWriter, r *http.Request) {
	cr, err := s.lookupCalcRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	recs, rows, _, err := s.loadCalcRows(r, cr, map[string]bool{"registered_before": true, "from": true, "to": true})
	if err != nil {
		writeError(w, err)
		return
	}
	from, to, err := parseOptionalRange(r)
	if err != nil {
		writeError(w, err)
		return
	}
	eff := effectiveIntervals(cr.Chart(), rows)
	out := make([]map[string]any, 0, len(recs))
	for i, rec := range recs {
		if from != nil && rows[i].end.Before(*from) || to != nil && rows[i].start.After(*to) {
			continue // davr so'ralgan oraliqqa tegmaydi
		}
		m := recordJSON(rec)
		m["actual"] = nonNilIntervals(eff[i])
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, out)
}

func nonNilIntervals(v []calcInterval) []calcInterval {
	if v == nil {
		return []calcInterval{}
	}
	return v
}

func parseOptionalRange(r *http.Request) (from, to *time.Time, err error) {
	parse := func(key string) (*time.Time, error) {
		raw := r.URL.Query().Get(key)
		if raw == "" {
			return nil, nil
		}
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, fmt.Errorf("query parametri %q RFC3339 bo'lishi kerak: %w", key, err)
		}
		return &t, nil
	}
	if from, err = parse("from"); err != nil {
		return nil, nil, err
	}
	if to, err = parse("to"); err != nil {
		return nil, nil, err
	}
	return from, to, nil
}

func (s *Server) handleCalcRegisterBase(w http.ResponseWriter, r *http.Request) {
	cr, err := s.lookupCalcRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	skip := map[string]bool{"registered_before": true, "from": true, "to": true, "by": true, "calculation_types": true, "resources": true}
	recs, rows, _, err := s.loadCalcRows(r, cr, skip)
	if err != nil {
		writeError(w, err)
		return
	}
	from, to, err := parseOptionalRange(r)
	if err != nil {
		writeError(w, err)
		return
	}
	q := r.URL.Query()
	var by []string
	if v := q.Get("by"); v != "" {
		for _, n := range strings.Split(v, ",") {
			if _, ok := cr.Attr(n); !ok {
				writeError(w, fmt.Errorf("\"by\" da noma'lum rekvizit %q", n))
				return
			}
			by = append(by, n)
		}
	}
	resources := make([]string, 0, len(cr.Resources))
	for _, f := range cr.Resources {
		resources = append(resources, f.Name)
	}
	if v := q.Get("resources"); v != "" {
		resources = nil
		for _, n := range strings.Split(v, ",") {
			if _, ok := cr.Res(n); !ok {
				writeError(w, fmt.Errorf("noma'lum resurs %q", n))
				return
			}
			resources = append(resources, n)
		}
	}
	typeSet := map[string]bool{}
	if v := q.Get("calculation_types"); v != "" {
		for _, n := range strings.Split(v, ",") {
			if _, ok := cr.Chart().Type(n); !ok {
				writeError(w, fmt.Errorf("noma'lum hisob-kitob turi %q", n))
				return
			}
			typeSet[n] = true
		}
	}

	eff := effectiveIntervals(cr.Chart(), rows)
	type acc struct {
		key   map[string]any
		sums  map[string]decimal.Decimal
		count int
	}
	groups := map[string]*acc{}
	var order []string
	for i, rec := range recs {
		if len(eff[i]) == 0 || len(typeSet) > 0 && !typeSet[rows[i].typ] {
			continue
		}
		if from != nil && rows[i].start.Before(*from) || to != nil && rows[i].start.After(*to) {
			continue
		}
		key := make(map[string]any, len(by))
		parts := make([]string, len(by))
		for j, a := range by {
			key[a] = rec.Fields[a]
			parts[j] = fmt.Sprint(rec.Fields[a])
		}
		gk := strings.Join(parts, "\x1f")
		g, ok := groups[gk]
		if !ok {
			g = &acc{key: key, sums: map[string]decimal.Decimal{}}
			groups[gk] = g
			order = append(order, gk)
		}
		g.count++
		for _, rn := range resources {
			d, err := decimal.NewFromString(fmt.Sprint(rec.Fields[rn]))
			if err != nil {
				writeError(w, fmt.Errorf("resurs %q qiymati son emas: %w", rn, err))
				return
			}
			g.sums[rn] = g.sums[rn].Add(d)
		}
	}
	sort.Strings(order)
	out := make([]map[string]any, 0, len(order))
	for _, gk := range order {
		g := groups[gk]
		res := make(map[string]string, len(resources))
		for _, rn := range resources {
			f, _ := cr.Res(rn)
			if f.Type == metadata.TypeDecimal {
				res[rn] = g.sums[rn].StringFixed(int32(f.Scale))
			} else {
				res[rn] = g.sums[rn].String()
			}
		}
		out = append(out, map[string]any{"key": g.key, "resources": res, "count": g.count})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCalcRegisterEvaluate(w http.ResponseWriter, r *http.Request) {
	cr, err := s.lookupCalcRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	body, err := decodeJSONFields(r)
	if err != nil {
		writeError(w, err)
		return
	}
	typ, _ := body["calculation_type"].(string)
	if typ == "" {
		writeError(w, fmt.Errorf("\"calculation_type\" majburiy"))
		return
	}
	input := map[string]interface{}{}
	if raw, ok := body["input"]; ok {
		m, isMap := raw.(map[string]any)
		if !isMap {
			writeError(w, fmt.Errorf("\"input\" JSON obyekt bo'lishi kerak"))
			return
		}
		for k, v := range m {
			if n, isNum := v.(json.Number); isNum {
				i, err := n.Int64()
				if err != nil {
					writeError(w, fmt.Errorf("input.%s: kasr son JSON SON sifatida berilmaydi — decimal MATN bering (\"1.5\")", k))
					return
				}
				v = i
			}
			input[k] = v
		}
	}
	res, err := businesslogic.EvaluateCalculationWith(s.reg(), cr, typ, input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"calculation_type": typ, "result": res})
}

// calcChartsJSON, calcRegistersJSON — /metadata uchun.
func (s *Server) calcChartsJSON() []map[string]any {
	names := make([]string, 0, len(s.reg().ChartsOfCalculations))
	for n := range s.reg().ChartsOfCalculations {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]map[string]any, 0, len(names))
	for _, n := range names {
		c := s.reg().ChartsOfCalculations[n]
		types := make([]map[string]any, 0, len(c.Types))
		for _, t := range c.OrderedTypes() {
			types = append(types, map[string]any{"name": t.Name, "synonyms": synJSON(t.Synonyms), "displaces": nonNil(t.Displaces), "has_formula": t.TengoScript != ""})
		}
		out = append(out, map[string]any{"name": c.Name, "synonyms": synJSON(c.Synonyms), "types": types})
	}
	return out
}

func (s *Server) calcRegistersJSON() []map[string]any {
	names := make([]string, 0, len(s.reg().CalculationRegisters))
	for n := range s.reg().CalculationRegisters {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]map[string]any, 0, len(names))
	for _, n := range names {
		cr := s.reg().CalculationRegisters[n]
		chart := ""
		if c := cr.Chart(); c != nil {
			chart = c.Name
		}
		out = append(out, map[string]any{
			"name": cr.Name, "synonyms": synJSON(cr.Synonyms), "chart": chart,
			"attributes": fieldsJSON(cr.Attributes), "resources": fieldsJSON(cr.Resources), "displace_by": nonNil(cr.DisplaceBy),
		})
	}
	return out
}
