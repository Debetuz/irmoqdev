package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// KPI va trend vidjetlari (0.30, buyurtmalar 6 va 7):
//
//	GET /api/v1/dashboards/{name}/widgets/{i}?start=<RFC3339>&end=<RFC3339>&unit=month
//
// Vidjet hisoboti har davr uçun serverda AYNAN "GET /reports/{name}" yo'li bilan bajariladi (rol, qator çeklovi,
// yaşirin maydonlar bir xil), qiymat - hisobot jami (totals) yoki birinçi qator. Ötgan davr / ötgan yil bilan farq
// va foizi aniq decimal'da (float yo'q). Davr "devor soati": start kiradi, end - çegara (kirmaydi). Davr berilmasa -
// joriy oy. Hisobotga davr: so'rovda &PeriodStart/&PeriodEnd (va From/To, DateFrom/DateTo, Begin/End, MonthStart/
// NextMonthStart), manbali hisobotda period | date | moment maydoni oraliği.

// errForbidden — obyektga huquq yo'q (403 forbidden).
var errForbidden = errors.New("ruxsat yo'q")

var periodStartParams = []string{"PeriodStart", "From", "DateFrom", "Begin", "MonthStart"}
var periodEndParams = query.PeriodEndParams

type kpiPeriod struct{ start, end time.Time }

// kpiShift — davrni k ta orqaga (k > 0) surish: oy/çorak/yil - kalendar böyiça, hafta/kun - kunlar böyiça,
// boşqa (custom) - davr uzunligi böyiça.
func kpiShift(p kpiPeriod, unit string, k int) kpiPeriod {
	switch unit {
	case "month", "quarter", "year":
		months := monthsBetween(p.start, p.end)
		if months <= 0 {
			break
		}
		return kpiPeriod{p.start.AddDate(0, -months*k, 0), p.end.AddDate(0, -months*k, 0)}
	case "week", "day":
		days := int(p.end.Sub(p.start).Hours() / 24)
		if days <= 0 {
			break
		}
		return kpiPeriod{p.start.AddDate(0, 0, -days*k), p.end.AddDate(0, 0, -days*k)}
	}
	d := p.end.Sub(p.start)
	return kpiPeriod{p.start.Add(-d * time.Duration(k)), p.end.Add(-d * time.Duration(k))}
}

func monthsBetween(a, b time.Time) int {
	if a.Day() != 1 || b.Day() != 1 || a.Hour()+a.Minute()+a.Second() != 0 || b.Hour()+b.Minute()+b.Second() != 0 {
		return 0
	}
	return (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
}

// kpiUnitPeriod — t (devor soati) kiradigan butun birlik davri.
func kpiUnitPeriod(t time.Time, unit string) kpiPeriod {
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	switch unit {
	case "day":
		return kpiPeriod{day, day.AddDate(0, 0, 1)}
	case "week":
		wd := (int(day.Weekday()) + 6) % 7 // duşanba = 0
		s := day.AddDate(0, 0, -wd)
		return kpiPeriod{s, s.AddDate(0, 0, 7)}
	case "quarter":
		s := time.Date(t.Year(), time.Month((int(t.Month())-1)/3*3+1), 1, 0, 0, 0, 0, time.UTC)
		return kpiPeriod{s, s.AddDate(0, 3, 0)}
	case "year":
		s := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		return kpiPeriod{s, s.AddDate(1, 0, 0)}
	}
	s := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return kpiPeriod{s, s.AddDate(0, 1, 0)}
}

// reportPeriodParams — hisobotga davr parametrlari; ok=false - hisobot davrga bog'liq emas.
func reportPeriodParams(rep *metadata.ReportDef, p kpiPeriod) (url.Values, bool) {
	q := url.Values{}
	st, en := p.start.Format(time.RFC3339), p.end.Format(time.RFC3339)
	if rep.Query != "" {
		ok := false
		for _, f := range rep.QueryParams() {
			for _, n := range periodStartParams {
				if f.Name == n {
					q.Set(n, st)
					ok = true
				}
			}
			for _, n := range periodEndParams {
				if f.Name == n {
					q.Set(n, en)
					ok = true
				}
			}
		}
		return q, ok
	}
	for _, n := range []string{"period", "date", "moment"} {
		if f, found := rep.Field(n); found && f.Type == metadata.TypeTimestamp {
			q.Set(n+"__from", st)
			q.Set(n+"__to", p.end.Add(-time.Second).Format(time.RFC3339)) // şu soniya töliq kiradi (reportRangeFilters)
			return q, true
		}
	}
	return q, false
}

// reportValue — hisobotni ichki bajarib, ustun qiymatini oladi (totals, aks holda birinçi qator).
func (s *Server) reportValue(r *http.Request, rep *metadata.ReportDef, params url.Values, column string) (*decimal.Decimal, error) {
	req := r.Clone(r.Context())
	req.Method = http.MethodGet
	req.URL = &url.URL{Path: "/api/v1/reports/" + url.PathEscape(rep.Name), RawQuery: params.Encode()}
	req.SetPathValue("name", rep.Name)
	rec := httptest.NewRecorder()
	s.handleReportRun(&msgWriter{ResponseWriter: rec, viewer: &errorViewer{s: s, r: req}}, req)
	var body struct {
		Error  string           `json:"error"`
		Totals map[string]any   `json:"totals"`
		Rows   []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		return nil, fmt.Errorf("hisobot %s: javob o'qilmadi", rep.Name)
	}
	if rec.Code == http.StatusForbidden {
		return nil, fmt.Errorf("%w: Report.%s: %s", errForbidden, rep.Name, body.Error)
	}
	if rec.Code != http.StatusOK {
		return nil, fmt.Errorf("hisobot %s: %s", rep.Name, body.Error)
	}
	var v any
	if body.Totals != nil {
		v = body.Totals[column]
	}
	if v == nil && len(body.Rows) > 0 {
		cells, _ := body.Rows[0]["cells"].(map[string]any)
		if cells == nil {
			cells = body.Rows[0]
		}
		v = cells[column]
	}
	if v == nil {
		return nil, nil
	}
	d, err := decimal.NewFromString(fmt.Sprint(v))
	if err != nil {
		return nil, fmt.Errorf("hisobot %s: %q ustuni son emas", rep.Name, column)
	}
	return &d, nil
}

type kpiCompare struct {
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Value   *string   `json:"value"`
	Delta   *string   `json:"delta"`
	Percent *string   `json:"percent"` // 1 kasr xonasi; ötgan qiymat 0 bo'lsa - null
}

type kpiPoint struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Value *string   `json:"value"`
}

func decText(d *decimal.Decimal) *string {
	if d == nil {
		return nil
	}
	s := d.String()
	return &s
}

func kpiCompareOf(cur, prev *decimal.Decimal, p kpiPeriod) kpiCompare {
	c := kpiCompare{Start: p.start, End: p.end, Value: decText(prev)}
	if cur != nil && prev != nil {
		delta := cur.Sub(*prev)
		c.Delta = decText(&delta)
		if !prev.IsZero() {
			pct := delta.Mul(decimal.NewFromInt(100)).DivRound(prev.Abs(), 1)
			c.Percent = decText(&pct)
		}
	}
	return c
}

func kpiWarn(w *metadata.KPIWarn, v *decimal.Decimal) bool {
	if w == nil || v == nil {
		return false
	}
	lim := decimal.RequireFromString(w.Value)
	switch w.Op {
	case "gt":
		return v.GreaterThan(lim)
	case "gte":
		return v.GreaterThanOrEqual(lim)
	case "lt":
		return v.LessThan(lim)
	case "lte":
		return v.LessThanOrEqual(lim)
	}
	return false
}

func (s *Server) handleDashboardWidget(w http.ResponseWriter, r *http.Request) {
	d, ok := s.reg().Dashboards[r.PathValue("name")]
	if !ok {
		writeError(w, fmt.Errorf("%w: dashbord %q", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	i, err := strconv.Atoi(r.PathValue("i"))
	if err != nil || i < 0 || i >= len(d.Widgets) {
		writeError(w, fmt.Errorf("%w: vidjet %s", storage.ErrNotFound, r.PathValue("i")))
		return
	}
	wd := d.Widgets[i]
	if wd.View != "kpi" && wd.View != "trend" {
		writeError(w, fmt.Errorf("vidjet %d: view %q - faqat kpi va trend serverda hisoblanadi", i, wd.View))
		return
	}
	q := r.URL.Query()
	unit := q.Get("unit")
	var cur kpiPeriod
	if q.Get("start") != "" || q.Get("end") != "" {
		st, err1 := time.Parse(time.RFC3339, q.Get("start"))
		en, err2 := time.Parse(time.RFC3339, q.Get("end"))
		if err1 != nil || err2 != nil || !en.After(st) {
			writeError(w, fmt.Errorf("start va end - RFC3339 vaqt, end start'dan keyin"))
			return
		}
		cur = kpiPeriod{st.UTC(), en.UTC()}
	} else {
		now := s.now()
		cur = kpiUnitPeriod(time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), 0, time.UTC), "month")
		unit = "month"
	}
	if unit == "" {
		unit = "custom"
	}
	if wd.Dataset != "" { // BI-0: dataset ko'rsatkiçi (dashboard_bi.go)
		s.datasetWidget(w, r, wd, cur, unit)
		return
	}
	if !principalOf(r).can(metadata.PermReports, wd.Report, metadata.ActionRun) {
		writeError(w, fmt.Errorf("%w: Report.%s", errForbidden, wd.Report))
		return
	}
	rep, err := s.lookupReport(wd.Report)
	if err != nil {
		writeError(w, err)
		return
	}
	value := func(p kpiPeriod) (*decimal.Decimal, error) {
		params, dep := reportPeriodParams(rep, p)
		if !dep && (len(wd.Compare) > 0 || wd.Trend != nil) {
			return nil, fmt.Errorf("Report.%s davrga bog'liq emas: so'rovda &PeriodStart va &PeriodEnd (yoki From/To), manbada period/date maydoni kerak", rep.Name)
		}
		return s.reportValue(r, rep, params, wd.Value)
	}
	out := map[string]any{"start": cur.start, "end": cur.end, "unit": unit, "good": wd.Good}
	v, err := value(cur)
	if err != nil {
		writeError(w, err)
		return
	}
	out["value"] = decText(v)
	out["warn"] = kpiWarn(wd.WarnAt, v)
	cmp := map[string]any{}
	for _, c := range wd.Compare {
		p := kpiShift(cur, unit, 1)
		if c == "previous_year" {
			p = kpiPeriod{cur.start.AddDate(-1, 0, 0), cur.end.AddDate(-1, 0, 0)}
		}
		pv, err := value(p)
		if err != nil {
			writeError(w, err)
			return
		}
		cmp[c] = kpiCompareOf(v, pv, p)
	}
	out["compare"] = cmp
	if wd.Trend != nil {
		by := wd.Trend.By
		last, tunit := cur, unit
		if by != "" {
			last, tunit = kpiUnitPeriod(cur.end.Add(-time.Nanosecond), by), by
		}
		pts := make([]kpiPoint, wd.Trend.Periods)
		for k := 0; k < wd.Trend.Periods; k++ {
			p := kpiShift(last, tunit, wd.Trend.Periods-1-k)
			pv, err := value(p)
			if err != nil {
				writeError(w, err)
				return
			}
			pts[k] = kpiPoint{Start: p.start, End: p.end, Value: decText(pv)}
		}
		out["trend"] = map[string]any{"by": tunit, "type": wd.Trend.Type, "points": pts}
	}
	writeJSON(w, http.StatusOK, out)
}
