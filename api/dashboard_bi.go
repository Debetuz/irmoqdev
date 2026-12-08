package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/bi"
	"github.com/Debetuz/irmoqdev/metadata"
)

// datasetWidget — dataset ko'rsatkiçli KPI/trend vidjeti (BI-0): qiymat, ötgan davr / ötgan yil va trend bi yadrosi
// orqali; trend BITTA so'rov (sana ölçovi `date_field:by` bilan), hisobotdagidek N ta so'rov emas.
func (s *Server) datasetWidget(w http.ResponseWriter, r *http.Request, wd metadata.DashboardWidget, cur kpiPeriod, unit string) {
	if !principalOf(r).can(metadata.PermDatasets, wd.Dataset, metadata.ActionRead) {
		writeError(w, fmt.Errorf("%w: Dataset.%s", errForbidden, wd.Dataset))
		return
	}
	ds, err := s.lookupDataset(wd.Dataset)
	if err != nil {
		writeError(w, err)
		return
	}
	pf, err := paramFilters(ds, r.URL.Query()["filter"]) // BI-3: dashbord slayserlari
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := s.datasetKPI(r, ds, kpiSpec{measure: wd.Value, compare: wd.Compare, trend: wd.Trend, good: wd.Good, warn: wd.WarnAt, filters: pf}, cur, unit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// kpiSpec — KPI: ko'rsatkiç, soliştiriş, trend, rang; filters - diagrammaning doimiy filtrlari (BI-2).
type kpiSpec struct {
	measure string
	compare []string
	trend   *metadata.KPITrend
	good    string
	warn    *metadata.KPIWarn
	filters []bi.Filter
}

// datasetKPI — KPI qiymati, soliştiriş va trend (dashbord vidjeti va kind: chart type: kpi).
func (s *Server) datasetKPI(r *http.Request, ds *metadata.DatasetDef, k kpiSpec, cur kpiPeriod, unit string) (map[string]any, error) {
	if err := s.ensureSnapshot(r.Context(), ds); err != nil {
		return nil, err
	}
	scope, err := s.datasetScope(r, ds)
	if err != nil {
		return nil, err
	}
	scope = append(append([]bi.Filter{}, k.filters...), scope...)
	dependent := ds.DateField != ""
	for _, prm := range ds.Params() {
		for _, n := range append(append([]string{}, periodStartParams...), periodEndParams...) {
			dependent = dependent || prm.Name == n
		}
	}
	if !dependent && (len(k.compare) > 0 || k.trend != nil) {
		return nil, fmt.Errorf("Dataset.%s davrga bog'liq emas: date_field yoki &PeriodStart/&PeriodEnd kerak", ds.Name)
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	run := func(req bi.Request) (*bi.Result, error) { return bi.Run(ctx, s.Store, s.reg(), ds, req) }
	period := func(pp kpiPeriod, u string) *bi.Period {
		if !dependent {
			return nil
		}
		return &bi.Period{Start: pp.start, End: pp.end, Unit: u}
	}
	value := func(pp kpiPeriod) (*decimal.Decimal, error) {
		res, err := run(bi.Request{Measures: []string{k.measure}, Period: period(pp, unit), Filters: scope})
		if err != nil || len(res.Rows) == 0 {
			return nil, err
		}
		return decOf(res.Rows[0][0])
	}
	out := map[string]any{"start": cur.start, "end": cur.end, "unit": unit, "good": k.good}
	v, err := value(cur)
	if err != nil {
		return nil, err
	}
	out["value"] = decText(v)
	out["warn"] = kpiWarn(k.warn, v)
	cmp := map[string]any{}
	for _, c := range k.compare {
		pp := kpiShift(cur, unit, 1)
		if c == "previous_year" {
			pp = kpiPeriod{cur.start.AddDate(-1, 0, 0), cur.end.AddDate(-1, 0, 0)}
		}
		pv, err := value(pp)
		if err != nil {
			return nil, err
		}
		cmp[c] = kpiCompareOf(v, pv, pp)
	}
	out["compare"] = cmp
	if k.trend != nil {
		by := k.trend.By
		if by == "" {
			by = unit
		}
		if by == "custom" {
			by = "month"
		}
		last := kpiUnitPeriod(cur.end.Add(-time.Nanosecond), by)
		first := kpiShift(last, by, k.trend.Periods-1)
		res, err := run(bi.Request{Dimensions: []string{ds.DateField + ":" + by}, Measures: []string{k.measure}, Filters: scope,
			Period: &bi.Period{Start: first.start, End: last.end, Unit: "custom"}, Limit: bi.MaxLimit})
		if err != nil {
			return nil, err
		}
		byStart := map[string]any{}
		for _, row := range res.Rows {
			if t, ok := row[0].(time.Time); ok {
				byStart[t.UTC().Format(time.RFC3339)] = row[1]
			}
		}
		pts := make([]kpiPoint, k.trend.Periods)
		for i := 0; i < k.trend.Periods; i++ {
			pp := kpiShift(last, by, k.trend.Periods-1-i)
			d, _ := decOf(byStart[pp.start.Format(time.RFC3339)])
			pts[i] = kpiPoint{Start: pp.start, End: pp.end, Value: decText(d)}
		}
		out["trend"] = map[string]any{"by": by, "type": k.trend.Type, "points": pts}
	}
	return out, nil
}

func decOf(v any) (*decimal.Decimal, error) {
	if v == nil {
		return nil, nil
	}
	d, err := decimal.NewFromString(fmt.Sprint(v))
	if err != nil {
		return nil, err
	}
	return &d, nil
}
