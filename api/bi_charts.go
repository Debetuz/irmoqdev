package api

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/bi"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// BI-2 (0.30, docs/bi.md): diagramma alohida obyekt (kind: chart).
//
//	GET  /api/v1/bi/charts                    - röyxat (dataset'ini o'qiş huquqi bor diagrammalar)
//	GET  /api/v1/bi/charts/{name}             - spetsifikatsiya
//	GET  /api/v1/bi/charts/{name}/data        - ?start&end&unit (davr), ?path=<qiymat>... (drill-down yöli)
//	POST /api/v1/bi/charts/preview            - {spetsifikatsiya} -> ma'lumot (faqat admin; BI-3 muharriri uçun)
//
// Huquq - diagramma dataset'ini o'qiş (dataset so'rovi bilan bir xil, qator çeklovi ham).

func chartJSON(c *metadata.ChartDef) map[string]any {
	ms := make([]map[string]any, len(c.Measures))
	for i, m := range c.Measures {
		ms[i] = map[string]any{"measure": m.Measure, "type": m.Type, "axis": m.Axis, "labels": m.Labels}
	}
	out := map[string]any{"name": c.Name, "title": c.Title, "synonyms": synJSON(c.Synonyms), "folder": c.Folder, "dataset": c.Dataset,
		"type": c.Type, "dimensions": c.Dimensions, "measures": ms, "hierarchy": c.Hierarchy, "bars": c.Bars, "stacked": c.Stacked,
		"y_label": c.YLabel, "compare": c.Compare, "good": c.Good, "target": nil, "trend": nil}
	if c.Target != nil {
		out["target"] = map[string]any{"measure": c.Target.Measure, "value": c.Target.Value}
	}
	if c.Trend != nil {
		out["trend"] = map[string]any{"periods": c.Trend.Periods, "by": c.Trend.By, "type": c.Trend.Type}
	}
	return out
}

// lookupBIChart — diagramma va uning dataset'i, o'qiş huquqi bilan.
func (s *Server) lookupBIChart(r *http.Request, name string) (*metadata.ChartDef, *metadata.DatasetDef, error) {
	c := s.chartResolver(r)(name) // sxemadagi yoki bazadagi (BI-3, ko'rinadigan)
	if c == nil {
		return nil, nil, fmt.Errorf("%w: Chart.%s", storage.ErrNotFound, name)
	}
	if !principalOf(r).can(metadata.PermDatasets, c.Dataset, metadata.ActionRead) {
		return nil, nil, fmt.Errorf("%w: Dataset.%s", errForbidden, c.Dataset)
	}
	ds, err := s.lookupDataset(c.Dataset)
	return c, ds, err
}

func (s *Server) handleBICharts(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	reg := s.reg()
	out := []map[string]any{}
	for _, n := range slices.Sorted(maps.Keys(reg.Charts)) {
		if c := reg.Charts[n]; p.can(metadata.PermDatasets, c.Dataset, metadata.ActionRead) {
			out = append(out, chartJSON(c))
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBIChart(w http.ResponseWriter, r *http.Request) {
	c, _, err := s.lookupBIChart(r, r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, chartJSON(c))
}

func (s *Server) handleBIChartData(w http.ResponseWriter, r *http.Request) {
	c, ds, err := s.lookupBIChart(r, r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := s.chartData(r, c, ds, r.URL.Query())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleBIChartPreview — saqlanmagan spetsifikatsiya (JSON yoki YAML tana) ma'lumoti; davr va yöl - URL'da.
func (s *Server) handleBIChartPreview(w http.ResponseWriter, r *http.Request) {
	if !principalOf(r).canSystem(metadata.SystemBIAuthor) {
		writeError(w, fmt.Errorf("%w: oldindan köriş - diagramma yasovçi (system: [bi_author]) uçun", errForbidden))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		writeError(w, err)
		return
	}
	c, err := metadata.ParseChartSpec(s.reg(), body)
	if err != nil {
		writeError(w, fmt.Errorf("%w: %v", bi.ErrBadRequest, err))
		return
	}
	if !principalOf(r).can(metadata.PermDatasets, c.Dataset, metadata.ActionRead) {
		writeError(w, fmt.Errorf("%w: Dataset.%s", errForbidden, c.Dataset))
		return
	}
	ds, err := s.lookupDataset(c.Dataset)
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := s.chartData(r, c, ds, r.URL.Query())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// periodQuery — ?start&end&unit (RFC3339); ok=false - davr berilmagan.
func periodQuery(q url.Values) (kpiPeriod, string, bool, error) {
	if q.Get("start") == "" && q.Get("end") == "" {
		return kpiPeriod{}, "", false, nil
	}
	st, err1 := time.Parse(time.RFC3339, q.Get("start"))
	en, err2 := time.Parse(time.RFC3339, q.Get("end"))
	if err1 != nil || err2 != nil || !en.After(st) {
		return kpiPeriod{}, "", false, fmt.Errorf("%w: start va end - RFC3339 vaqt, end start'dan keyin", bi.ErrBadRequest)
	}
	unit := q.Get("unit")
	if unit == "" {
		unit = "custom"
	}
	return kpiPeriod{st.UTC(), en.UTC()}, unit, true, nil
}

// chartData — diagramma so'rovi: spetsifikatsiya + davr + drill yöli -> hisobot shaklidagi javob (+ chart, level, path).
func (s *Server) chartData(r *http.Request, c *metadata.ChartDef, ds *metadata.DatasetDef, q url.Values) (map[string]any, error) {
	per, unit, hasPer, err := periodQuery(q)
	if err != nil {
		return nil, err
	}
	filters := make([]bi.Filter, 0, len(c.Filters))
	for _, f := range c.Filters {
		bf := bi.Filter{Field: f.Field, Op: f.Op, Value: f.Value}
		for _, v := range f.Values {
			bf.Values = append(bf.Values, v)
		}
		filters = append(filters, bf)
	}
	pf, err := paramFilters(ds, q["filter"]) // BI-3: slayser va cross-filter
	if err != nil {
		return nil, err
	}
	filters = append(filters, pf...)
	if c.Type == "kpi" {
		if !hasPer {
			now := s.now()
			per, unit = kpiUnitPeriod(time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), 0, time.UTC), "month"), "month"
		}
		out, err := s.datasetKPI(r, ds, kpiSpec{measure: c.Measures[0].Measure, compare: c.Compare, trend: c.Trend, good: c.Good, warn: c.WarnAt, filters: filters}, per, unit)
		if err != nil {
			return nil, err
		}
		out["chart"] = chartJSON(c)
		return out, nil
	}
	path := q["path"]
	dims := append([]string{}, c.Dimensions...)
	if len(path) > 0 {
		if len(c.Hierarchy) == 0 || len(path) >= len(c.Hierarchy) {
			return nil, fmt.Errorf("%w: drill yöli %d daraja - Chart.%s ierarxiyasi %d", bi.ErrBadRequest, len(path), c.Name, len(c.Hierarchy))
		}
		dims[0] = c.Hierarchy[len(path)]
		for j, v := range path {
			fs, err := drillFilters(c.Hierarchy[j], v)
			if err != nil {
				return nil, err
			}
			filters = append(filters, fs...)
		}
	}
	measures := []string{}
	for _, m := range c.Measures {
		measures = append(measures, m.Measure)
	}
	if c.Target != nil && c.Target.Measure != "" && !slices.Contains(measures, c.Target.Measure) {
		measures = append(measures, c.Target.Measure)
	}
	keys := append(append([]string{}, dims...), measures...)
	var sort []bi.Sort
	timeLevel := len(path) > 0 && strings.Contains(dims[0], ":") // drill sana bo'lagiga - xronologik tartib
	for _, so := range c.Sort {
		if timeLevel {
			break
		}
		if slices.Contains(keys, so.Key) { // drill'da almaşgan ölçov böyiça saralaş taşlanadi
			sort = append(sort, bi.Sort{Key: so.Key, Desc: so.Desc})
		}
	}
	req := bi.Request{Dimensions: dims, Measures: measures, Filters: filters, Sort: sort, Limit: c.Limit}
	if len(c.Dimensions) == 0 {
		req.Dimensions = nil
	}
	if hasPer {
		req.Period = &bi.Period{Start: per.start, End: per.end, Unit: unit}
	}
	out, err := s.runBI(r, ds, req)
	if err != nil {
		return nil, err
	}
	out["chart"], out["level"], out["path"] = chartJSON(c), len(path), path
	if len(path) > 0 && len(c.Hierarchy) > 0 {
		out["dimension"] = c.Hierarchy[len(path)]
	}
	if c.Target != nil { // progress, gauge: fakt va maqsad (aniq decimal matn)
		var v, t *decimal.Decimal
		if rows, _ := out["rows"].([]reportRow); len(rows) > 0 {
			v, _ = decOf(rows[0].Cells[c.Measures[0].Measure])
			if c.Target.Measure != "" {
				t, _ = decOf(rows[0].Cells[c.Target.Measure])
			}
		}
		if c.Target.Value != "" {
			t, _ = decOf(c.Target.Value)
		}
		out["value"], out["target"] = decText(v), decText(t)
		var pct *string
		if v != nil && t != nil && !t.IsZero() {
			x := v.Div(*t).Mul(decimal.NewFromInt(100)).Round(1).StringFixed(1)
			pct = &x
		}
		out["percent"] = pct
	}
	return out, nil
}

// drillFilters — drill yölidagi qiymat filtrga: oddiy ustun - tenglik, sana bo'lagi - [boşi, oxiri) oralig'i.
func drillFilters(dim, val string) ([]bi.Filter, error) {
	col, bucket, _ := strings.Cut(dim, ":")
	if bucket == "" {
		return []bi.Filter{{Field: col, Op: "eq", Value: val}}, nil
	}
	st, en, err := bucketRange(val, bucket)
	if err != nil {
		return nil, fmt.Errorf("%w: drill qiymati %q (%s): %v", bi.ErrBadRequest, val, bucket, err)
	}
	return []bi.Filter{{Field: col, Op: "gte", Value: st.Format(time.RFC3339)}, {Field: col, Op: "lt", Value: en.Format(time.RFC3339)}}, nil
}

// bucketRange — bucketKey teskarisi: "2026", "2026-Q1", "2026-03", "2026-03-02" (kun yoki hafta boşi).
func bucketRange(key, bucket string) (time.Time, time.Time, error) {
	switch bucket {
	case "year":
		t, err := time.Parse("2006", key)
		return t, t.AddDate(1, 0, 0), err
	case "quarter":
		y, q, ok := strings.Cut(key, "-Q")
		yi, err1 := strconv.Atoi(y)
		qi, err2 := strconv.Atoi(q)
		if !ok || err1 != nil || err2 != nil || qi < 1 || qi > 4 {
			return time.Time{}, time.Time{}, fmt.Errorf("chorak YYYY-Qn kutilgan")
		}
		t := time.Date(yi, time.Month((qi-1)*3+1), 1, 0, 0, 0, 0, time.UTC)
		return t, t.AddDate(0, 3, 0), nil
	case "month":
		t, err := time.Parse("2006-01", key)
		return t, t.AddDate(0, 1, 0), err
	case "week":
		t, err := time.Parse("2006-01-02", key)
		return t, t.AddDate(0, 0, 7), err
	}
	t, err := time.Parse("2006-01-02", key)
	return t, t.AddDate(0, 0, 1), err
}

// paramFilters — `filter=<ölçov>=<qiymat>` (takrorlanadi): dashbord slayserlari va cross-filter (BI-3). Dataset'da
// ustuni yo'q ölçov e'tiborsiz (vidjet boşqa dataset'da); oddiy ustun - qiymatlar `in`, sana bo'lagi - bitta oraliq.
func paramFilters(ds *metadata.DatasetDef, params []string) ([]bi.Filter, error) {
	vals := map[string][]any{}
	var order []string
	for _, p := range params {
		dim, val, ok := strings.Cut(p, "=")
		if !ok || dim == "" {
			return nil, fmt.Errorf("%w: filter %q - <ölçov>=<qiymat>", bi.ErrBadRequest, p)
		}
		col, _, _ := strings.Cut(dim, ":")
		if _, ok := ds.Field(col); !ok {
			continue
		}
		if _, seen := vals[dim]; !seen {
			order = append(order, dim)
		}
		vals[dim] = append(vals[dim], val)
	}
	var out []bi.Filter
	for _, dim := range order {
		col, bucket, _ := strings.Cut(dim, ":")
		if bucket != "" {
			if len(vals[dim]) != 1 {
				return nil, fmt.Errorf("%w: sana bo'lagi %s böyiça bitta qiymat", bi.ErrBadRequest, dim)
			}
			fs, err := drillFilters(dim, vals[dim][0].(string))
			if err != nil {
				return nil, err
			}
			out = append(out, fs...)
			continue
		}
		out = append(out, bi.Filter{Field: col, Op: "in", Values: vals[dim]})
	}
	return out, nil
}

// handleBIValues — slayser qiymatlari: dataset ustunining turli qiymatlari (huquq va qator çeklovi bilan).
func (s *Server) handleBIValues(w http.ResponseWriter, r *http.Request) {
	ds, err := s.lookupDataset(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	field := r.URL.Query().Get("field")
	if _, ok := ds.Field(field); !ok {
		writeError(w, fmt.Errorf("%w: Dataset.%s da %q ustuni yo'q", bi.ErrBadRequest, ds.Name, field))
		return
	}
	res, err := s.runBI(r, ds, bi.Request{Dimensions: []string{field}, Sort: []bi.Sort{{Key: field}}, Limit: 1000})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
