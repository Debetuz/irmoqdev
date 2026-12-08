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
	p := principalOf(r)
	if !p.can(metadata.PermDatasets, wd.Dataset, metadata.ActionRead) {
		writeError(w, fmt.Errorf("%w: Dataset.%s", errForbidden, wd.Dataset))
		return
	}
	ds, err := s.lookupDataset(wd.Dataset)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := s.ensureSnapshot(r.Context(), ds); err != nil {
		writeError(w, err)
		return
	}
	scope, err := s.datasetScope(r, ds)
	if err != nil {
		writeError(w, err)
		return
	}
	dependent := ds.DateField != ""
	for _, prm := range ds.Params() {
		for _, n := range append(append([]string{}, periodStartParams...), periodEndParams...) {
			dependent = dependent || prm.Name == n
		}
	}
	if !dependent && (len(wd.Compare) > 0 || wd.Trend != nil) {
		writeError(w, fmt.Errorf("Dataset.%s davrga bog'liq emas: date_field yoki &PeriodStart/&PeriodEnd kerak", ds.Name))
		return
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
		res, err := run(bi.Request{Measures: []string{wd.Value}, Period: period(pp, unit), Filters: scope})
		if err != nil || len(res.Rows) == 0 {
			return nil, err
		}
		return decOf(res.Rows[0][0])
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
		pp := kpiShift(cur, unit, 1)
		if c == "previous_year" {
			pp = kpiPeriod{cur.start.AddDate(-1, 0, 0), cur.end.AddDate(-1, 0, 0)}
		}
		pv, err := value(pp)
		if err != nil {
			writeError(w, err)
			return
		}
		cmp[c] = kpiCompareOf(v, pv, pp)
	}
	out["compare"] = cmp
	if wd.Trend != nil {
		by := wd.Trend.By
		if by == "" {
			by = unit
		}
		if by == "custom" {
			by = "month"
		}
		last := kpiUnitPeriod(cur.end.Add(-time.Nanosecond), by)
		first := kpiShift(last, by, wd.Trend.Periods-1)
		res, err := run(bi.Request{Dimensions: []string{ds.DateField + ":" + by}, Measures: []string{wd.Value}, Filters: scope,
			Period: &bi.Period{Start: first.start, End: last.end, Unit: "custom"}, Limit: bi.MaxLimit})
		if err != nil {
			writeError(w, err)
			return
		}
		byStart := map[string]any{}
		for _, row := range res.Rows {
			if t, ok := row[0].(time.Time); ok {
				byStart[t.UTC().Format(time.RFC3339)] = row[1]
			}
		}
		pts := make([]kpiPoint, wd.Trend.Periods)
		for k := 0; k < wd.Trend.Periods; k++ {
			pp := kpiShift(last, by, wd.Trend.Periods-1-k)
			d, _ := decOf(byStart[pp.start.Format(time.RFC3339)])
			pts[k] = kpiPoint{Start: pp.start, End: pp.end, Value: decText(d)}
		}
		out["trend"] = map[string]any{"by": by, "type": wd.Trend.Type, "points": pts}
	}
	writeJSON(w, http.StatusOK, out)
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
