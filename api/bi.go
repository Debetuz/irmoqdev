package api

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/Debetuz/irmoqdev/bi"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// BI-0 (0.30, docs/bi.md): dataset'lar va yagona maʼlumot eshigi.
//
//	GET  /api/v1/bi/datasets                 - röyxat (o'qiş huquqi bor dataset'lar)
//	GET  /api/v1/bi/datasets/{name}          - model: ustunlar, ko'rsatkiçlar, date_field, parametrlar
//	POST /api/v1/bi/datasets/{name}/query    - {dimensions, measures, filters, period, params, sort, limit}
//
// Javob hisobot javobi shaklida ({columns, rows: [{cells}]}) - UI mavjud jadval va diagramma çizuvçilarini işlatadi.
// Qator çeklovi (row_access) yoki yaşirin maydonli foydalanuvçiga 403: dataset so'rovi so'rov tilida, RLS u yerda
// qo'llanmaydi (so'rov konsoli va so'rov hisobotlari bilan bir xil qoida).

func (s *Server) lookupDataset(name string) (*metadata.DatasetDef, error) {
	ds, ok := s.reg().Datasets[name]
	if !ok {
		return nil, fmt.Errorf("%w: Dataset.%s", storage.ErrNotFound, name)
	}
	return ds, nil
}

func datasetJSON(ds *metadata.DatasetDef) map[string]any {
	ms := make([]map[string]any, len(ds.Measures))
	for i, m := range ds.Measures {
		ms[i] = map[string]any{"name": m.Name, "synonyms": synJSON(m.Synonyms), "format": m.Format}
	}
	return map[string]any{"name": ds.Name, "title": ds.Title, "synonyms": synJSON(ds.Synonyms), "folder": ds.Folder,
		"date_field": ds.DateField, "fields": fieldsJSON(ds.Fields()), "measures": ms, "params": fieldsJSON(ds.Params())}
}

func (s *Server) handleBIDatasets(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	out := []map[string]any{}
	reg := s.reg()
	for _, n := range slices.Sorted(maps.Keys(reg.Datasets)) {
		if p.can(metadata.PermDatasets, n, metadata.ActionRead) {
			out = append(out, s.datasetStatusJSON(r, reg.Datasets[n]))
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBIDataset(w http.ResponseWriter, r *http.Request) {
	ds, err := s.lookupDataset(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.datasetStatusJSON(r, ds))
}

// datasetStatusJSON — model + manba va nusxa holati (BI-1).
func (s *Server) datasetStatusJSON(r *http.Request, ds *metadata.DatasetDef) map[string]any {
	out := datasetJSON(ds)
	out["source"], out["refresh"] = ds.Source, ds.Refresh
	if ds.Snapshot() {
		m, _ := s.biMeta(r.Context(), ds)
		out["snapshot"] = m
	}
	return out
}

// biRequestJSON — so'rov tanasi (davr RFC3339 matn).
type biRequestJSON struct {
	Dimensions []string       `json:"dimensions"`
	Measures   []string       `json:"measures"`
	Filters    []bi.Filter    `json:"filters"`
	Period     *biPeriodJSON  `json:"period"`
	Params     map[string]any `json:"params"`
	Sort       []bi.Sort      `json:"sort"`
	Limit      int            `json:"limit"`
}

type biPeriodJSON struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Unit  string `json:"unit"`
}

// jsonArg — json.Number matnga (decimal float orqali o'tmasin).
func jsonArg(v any) any {
	if n, ok := v.(json.Number); ok {
		return n.String()
	}
	return v
}

func (q biRequestJSON) toRequest() (bi.Request, error) {
	req := bi.Request{Dimensions: q.Dimensions, Measures: q.Measures, Sort: q.Sort, Limit: q.Limit, Params: map[string]any{}}
	query.JSONArgs(q.Params)
	for k, v := range q.Params {
		req.Params[k] = v
	}
	for _, f := range q.Filters {
		f.Value = jsonArg(f.Value)
		for i := range f.Values {
			f.Values[i] = jsonArg(f.Values[i])
		}
		req.Filters = append(req.Filters, f)
	}
	if q.Period != nil {
		st, err1 := time.Parse(time.RFC3339, q.Period.Start)
		en, err2 := time.Parse(time.RFC3339, q.Period.End)
		if err1 != nil || err2 != nil || !en.After(st) {
			return req, fmt.Errorf("period: start va end - RFC3339, end start'dan keyin")
		}
		req.Period = &bi.Period{Start: st.UTC(), End: en.UTC(), Unit: q.Period.Unit}
	}
	return req, nil
}

func (s *Server) handleBIQuery(w http.ResponseWriter, r *http.Request) {
	ds, err := s.lookupDataset(r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	var q biRequestJSON
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&q); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi (JSON) noto'g'ri: %w", err))
		return
	}
	req, err := q.toRequest()
	if err != nil {
		writeError(w, err)
		return
	}
	res, err := s.runBI(r, ds, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// runBI — bi.Run va javobni hisobot shakliga ögiriş (UI renderReport).
func (s *Server) runBI(r *http.Request, ds *metadata.DatasetDef, req bi.Request) (map[string]any, error) {
	if err := s.ensureSnapshot(r.Context(), ds); err != nil {
		return nil, err
	}
	scope, err := s.datasetScope(r, ds)
	if err != nil {
		return nil, err
	}
	req.Filters = append(req.Filters, scope...)
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	res, err := bi.Run(ctx, s.Store, s.reg(), ds, req) // bi.ErrBadRequest -> 400 (invalid_request)
	if err != nil {
		return nil, err
	}
	fields := make([]metadata.FieldDef, len(res.Columns))
	cols := make([]map[string]any, len(res.Columns))
	for i, c := range res.Columns {
		fields[i] = c.Field
		if c.Bucket != "" { // sana bo'lagi - matn kalit: 2026-03, 2026-Q1, 2026 (tartib saqlanadi)
			fields[i] = metadata.FieldDef{Name: c.Name, Type: metadata.TypeString, Synonyms: c.Field.Synonyms}
		}
		cols[i] = map[string]any{"name": c.Name, "kind": c.Kind, "bucket": c.Bucket}
	}
	rows := make([]reportRow, len(res.Rows))
	for i, vals := range res.Rows {
		cells := make(map[string]any, len(vals))
		for j, v := range vals {
			if t, ok := v.(time.Time); ok && res.Columns[j].Bucket != "" {
				v = bucketKey(t.UTC(), res.Columns[j].Bucket)
			}
			cells[res.Columns[j].Name] = v
		}
		rows[i] = reportRow{Cells: cells}
	}
	s.grantImages(r, imageFieldNames(fields), rows)
	return map[string]any{"name": ds.Name, "title": ds.Title, "synonyms": synJSON(ds.Synonyms), "source": "dataset", "grouped": true,
		"columns": fieldsJSON(fields), "bi_columns": cols, "rows": rows, "total": res.Total, "source_rows": res.Total, "chart": nil}, nil
}

// bucketKey — davr bo'lagi kaliti (registr aylanmasidagi davr kalitlari bilan bir xil yozuv).
func bucketKey(t time.Time, bucket string) string {
	switch bucket {
	case "year":
		return t.Format("2006")
	case "quarter":
		return fmt.Sprintf("%d-Q%d", t.Year(), (int(t.Month())-1)/3+1)
	case "month":
		return t.Format("2006-01")
	}
	return t.Format("2006-01-02") // day, week (hafta boşi - duşanba)
}

// datasetScope — foydalanuvçining dataset'dagi qator çeklovi (row_access.datasets) filtr sifatida. Qator çeklovi
// bor (biror joyda) foydalanuvçiga dataset faqat shu dataset uçun qoidasi bo'lsa oçiladi (fail-closed: dataset
// so'rovi boşqa obyektlarning RLS'ini aylanib o'tmasin).
func (s *Server) datasetScope(r *http.Request, ds *metadata.DatasetDef) ([]bi.Filter, error) {
	p := principalOf(r)
	sc := p.scope(metadata.PermDatasets, ds.Name, metadata.ActionRead)
	if sc.unrestricted {
		if p.restricted() {
			return nil, fmt.Errorf("%w: qator çeklovi bor foydalanuvçiga Dataset.%s uçun row_access.datasets qoidasi kerak", errForbidden, ds.Name)
		}
		return nil, nil
	}
	conds, deny, err := sc.conditions()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errForbidden, err)
	}
	if deny {
		return []bi.Filter{{Op: "none"}}, nil
	}
	out := make([]bi.Filter, 0, len(conds))
	for _, c := range conds {
		if vals, ok := c.Value.([]string); ok {
			f := bi.Filter{Field: c.Column, Op: "in"}
			for _, v := range vals {
				f.Values = append(f.Values, v)
			}
			out = append(out, f)
			continue
		}
		out = append(out, bi.Filter{Field: c.Column, Op: "eq", Value: c.Value})
	}
	return out, nil
}
