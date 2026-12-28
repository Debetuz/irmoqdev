package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// turnoverParams — registr aylanma endpoint'larining umumiy query parametrlari.
type turnoverParams struct {
	from, to  *time.Time
	hideZero  bool
	limit     int
	offset    int
	resources []string
	filter    map[string]any
	extra     map[string]string // umumiy bo'lmagan (endpoint'ga xos) parametrlar
}

// parseTurnoverParams — from/to/hide_zero/limit/offset/resources va o'lchov filtrlarini
// o'qiydi; boshqa kalitlar (masalan period, by) extra'ga tushadi. Balance bo'lmagan registr
// uchun xato. prec - bazaning vaqt aniqligi (storage.Engine.TimePrecision; 0 - nanosekund).
func parseTurnoverParams(r *http.Request, reg *metadata.RegisterDef, prec time.Duration) (*turnoverParams, error) {
	if prec == 0 {
		prec = time.Nanosecond
	}
	var before time.Time
	if reg.Kind != metadata.KindBalance {
		return nil, fmt.Errorf("register %q: qoldiq va aylanmalar faqat balance turidagi registr uchun (turi: %s)", reg.Name, reg.Kind)
	}
	p := &turnoverParams{filter: map[string]any{}, extra: map[string]string{}}
	for _, f := range reg.Resources {
		p.resources = append(p.resources, f.Name)
	}
	for key, vals := range r.URL.Query() {
		if len(vals) == 0 {
			continue
		}
		raw := vals[0]
		switch key {
		case "limit", "offset":
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("query parametri %q butun (manfiy bo'lmagan) son bo'lishi kerak, olingani: %q", key, raw)
			}
			if key == "limit" {
				p.limit = n
			} else {
				p.offset = n
			}
		case "from", "to", "before":
			t, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				return nil, fmt.Errorf("query parametri %q RFC3339 sifatida tahlil qilinmadi: %w", key, err)
			}
			switch key {
			case "from":
				p.from = &t
			case "to":
				p.to = &t
			default:
				// Qatʼiy çegara: bazaning vaqt aniqligidagi oldingi nuqta (soniya kasri ham kiradi).
				before = t.Round(prec).Add(-prec)
			}
		case "hide_zero":
			b, err := strconv.ParseBool(raw)
			if err != nil {
				return nil, fmt.Errorf("query parametri \"hide_zero\" true yoki false bo'lishi kerak, olingani: %q", raw)
			}
			p.hideZero = b
		case "resources":
			p.resources = nil
			for _, n := range strings.Split(raw, ",") {
				if _, ok := reg.Res(n); !ok {
					return nil, fmt.Errorf("register %q: noma'lum resurs %q", reg.Name, n)
				}
				p.resources = append(p.resources, n)
			}
		case "period", "by", "balances", "fill":
			p.extra[key] = raw
		default:
			f, ok := reg.Dim(key)
			if !ok {
				return nil, fmt.Errorf("noma'lum query parametri %q (o'lchov emas)", key)
			}
			v, err := parseQueryValue(f, raw)
			if err != nil {
				return nil, fmt.Errorf("query parametri %q: %w", key, err)
			}
			p.filter[key] = v
		}
	}
	if !before.IsZero() {
		if p.to != nil {
			return nil, fmt.Errorf("\"to\" va \"before\" birga berilmaydi")
		}
		p.to = &before
	}
	if p.from != nil && p.to != nil && p.to.Before(*p.from) {
		return nil, fmt.Errorf("davr oxiri \"from\"dan oldin bo'lishi mumkin emas")
	}
	return p, nil
}

// GET /api/v1/registers/{name}/turnover?from=..&to=..&hide_zero=true&limit=N&offset=M&resources=a,b&<o'lchov>=<qiymat>
//
// Balance registr uchun "qoldiq va aylanmalar" (1C: ОстаткиИОбороты): har o'lchov kaliti
// uchun davr boshidagi qoldiq, davr ichidagi kirim va chiqim, davr oxiridagi qoldiq
// (storage.Engine.ListRegisterTurnover). from/to — RFC3339; ikkalasi ham kiradi. `to` örniga before - kirmaydigan çegara.
func (s *Server) handleRegisterTurnover(w http.ResponseWriter, r *http.Request) {
	reg, err := s.lookupRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	p, err := parseTurnoverParams(r, reg, s.Store.TimePrecision())
	if err == nil && len(p.extra) > 0 {
		err = fmt.Errorf("noma'lum query parametri %q (davr bo'yicha bo'lish uchun /period-turnover)", firstKey(p.extra))
	}
	if err != nil {
		writeError(w, err)
		return
	}
	q := storage.RegisterTurnoverQuery{Register: reg.Name, Resources: p.resources, From: p.from, To: p.to, HideZero: p.hideZero, Limit: p.limit, Offset: p.offset}
	for _, d := range reg.Dimensions {
		q.Dimensions = append(q.Dimensions, d.Name)
	}
	filter, ok := s.scopedFilter(w, r, metadata.PermRegisters, reg.Name, p.filter, []map[string]any{})
	if !ok {
		return
	}
	if len(filter) > 0 {
		q.Filter = filter
	}
	rows, err := s.Store.ListRegisterTurnover(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("register %q: qoldiq va aylanmalarda xato: %w", reg.Name, err))
		return
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		out[i] = map[string]any{"key": row.Dims, "opening": row.Opening, "receipt": row.Receipt, "expense": row.Expense, "closing": row.Closing}
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/v1/registers/{name}/period-turnover?period=day|week|month|quarter|year|recorder&by=<o'lchov,...>
// &from=..&to=..&hide_zero=true&limit=N&offset=M&resources=a,b&<o'lchov>=<qiymat>
//
// Balance registr aylanmalari davr bo'yicha (1C: Обороты(..., Периодичность)): har (davr, `by`
// o'lchovlari) uchun kirim, chiqim va aylanma (storage.Engine.ListRegisterPeriodTurnover).
// `by` bo'sh — davr bo'yicha jami. period=recorder — hujjat bo'yicha (key: recorder_id,
// recorder_type). Davr kaliti: day 2026-09-05, week — dushanba sanasi, month 2026-09,
// quarter 2026-Q3, year 2026 (UTC). balances=true — har davr uchun boshlang'ich va oxirgi qoldiq
// ham ("opening", "closing"; recorder darajasida emas). fill=true — harakatsiz davr qatorlari ham chiqadi
// (1C МетодДополнения): from/to oralig'idagi (yo'q bo'lsa natijadagi eng erta/eng kech davr) har davr uchun har
// guruh; harakatsiz davrda kirim/chiqim nol, qoldiq oldingi davrdan ko'chiriladi.
func (s *Server) handleRegisterPeriodTurnover(w http.ResponseWriter, r *http.Request) {
	reg, err := s.lookupRegister(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	p, err := parseTurnoverParams(r, reg, s.Store.TimePrecision())
	if err != nil {
		writeError(w, err)
		return
	}
	level := p.extra["period"]
	valid := false
	for _, l := range storage.PeriodLevels {
		valid = valid || l == level
	}
	if !valid {
		writeError(w, fmt.Errorf("query parametri \"period\" majburiy va %v dan biri bo'lishi kerak, olingani: %q", storage.PeriodLevels, level))
		return
	}
	q := storage.RegisterPeriodTurnoverQuery{Register: reg.Name, Period: level, Resources: p.resources, From: p.from, To: p.to, HideZero: p.hideZero, Limit: p.limit, Offset: p.offset}
	if raw := p.extra["balances"]; raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, fmt.Errorf("query parametri \"balances\" true yoki false bo'lishi kerak, olingani: %q", raw))
			return
		}
		if b && level == storage.PeriodRecorder {
			writeError(w, fmt.Errorf("balances=true hujjat (recorder) darajasida qo'llanmaydi"))
			return
		}
		q.WithBalances = b
	}
	if raw := p.extra["fill"]; raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, fmt.Errorf("query parametri \"fill\" true yoki false bo'lishi kerak, olingani: %q", raw))
			return
		}
		if b && level == storage.PeriodRecorder {
			writeError(w, fmt.Errorf("fill=true hujjat (recorder) darajasida qo'llanmaydi"))
			return
		}
		q.FillGaps = b
	}
	if by := p.extra["by"]; by != "" {
		for _, n := range strings.Split(by, ",") {
			if _, ok := reg.Dim(n); !ok {
				writeError(w, fmt.Errorf("register %q: \"by\" da noma'lum o'lchov %q", reg.Name, n))
				return
			}
			q.Dimensions = append(q.Dimensions, n)
		}
	}
	filter, ok := s.scopedFilter(w, r, metadata.PermRegisters, reg.Name, p.filter, []map[string]any{})
	if !ok {
		return
	}
	if len(filter) > 0 {
		q.Filter = filter
	}
	rows, err := s.Store.ListRegisterPeriodTurnover(r.Context(), q)
	if err != nil {
		writeError(w, fmt.Errorf("register %q: davr bo'yicha aylanmada xato: %w", reg.Name, err))
		return
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		m := map[string]any{"period": row.Period, "key": row.Dims, "receipt": row.Receipt, "expense": row.Expense, "turnover": row.Turnover}
		if level == storage.PeriodRecorder {
			m["recorder_type"] = row.RecorderType
		}
		if q.WithBalances {
			m["opening"], m["closing"] = row.Opening, row.Closing
		}
		out[i] = m
	}
	writeJSON(w, http.StatusOK, out)
}

func firstKey(m map[string]string) string {
	for k := range m {
		return k
	}
	return ""
}
