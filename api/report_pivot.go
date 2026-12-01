package api

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Pivot (2026-12-01; OneBase СКД v2 "pivot"): guruhlangan qatorlar PivotField qiymatlari bo'yicha
// ustunlarga yoyiladi. Natija ODDIY hisobot shaklida (ustunlar + qatorlar + jami): pivot ustunlari
// `pv_0`, `pv_1`, ... (sarlavhasi — qiymat nomi), oxirida `pv_total` (qator jami). Shuning uchun CSV,
// Excel va chop etish o'zgarishsiz ishlaydi. Kataklar aniq decimal (bo'sh — qiymat yo'q).

const pivotMaxColumns = 60

func buildPivotResult(rep *metadata.ReportDef, rows []map[string]any, sourceRows int) (map[string]any, error) {
	var rowFields []string
	for _, g := range rep.GroupBy {
		if g != rep.PivotField {
			rowFields = append(rowFields, g)
		}
	}
	mf, _ := rep.Field(rep.PivotValue)
	scale := int32(mf.Scale)
	isInt := mf.Type == metadata.TypeInt64

	// Ustun qiymatlari (tartiblangan).
	seen := map[string]bool{}
	var pvals []string
	for _, row := range rows {
		v := pivotKey(row[rep.PivotField])
		if !seen[v] {
			seen[v] = true
			pvals = append(pvals, v)
		}
	}
	sort.Strings(pvals)
	if len(pvals) > pivotMaxColumns {
		return nil, fmt.Errorf("report %q: pivot ustunlari %d tadan ko'p (%d) — filtr bering", rep.Name, pivotMaxColumns, len(pvals))
	}
	colOf := map[string]string{}
	for i, v := range pvals {
		colOf[v] = fmt.Sprintf("pv_%d", i)
	}

	type acc struct {
		row  map[string]any
		vals map[string]decimal.Decimal
	}
	groups := map[string]*acc{}
	var order []string
	for _, row := range rows {
		var kb strings.Builder
		for _, g := range rowFields {
			fmt.Fprintf(&kb, "%v\x00", row[g])
		}
		k := kb.String()
		a, ok := groups[k]
		if !ok {
			a = &acc{row: map[string]any{}, vals: map[string]decimal.Decimal{}}
			for _, g := range rowFields {
				a.row[g] = row[g]
			}
			groups[k] = a
			order = append(order, k)
		}
		d, ok := reportDecimal(row[rep.PivotValue])
		if !ok {
			continue
		}
		c := colOf[pivotKey(row[rep.PivotField])]
		a.vals[c] = a.vals[c].Add(d)
		a.vals["pv_total"] = a.vals["pv_total"].Add(d)
	}
	cell := func(d decimal.Decimal) any {
		if isInt {
			return d.IntPart()
		}
		return d.StringFixed(scale)
	}
	out := make([]map[string]any, 0, len(order))
	tot := map[string]decimal.Decimal{}
	for _, k := range order {
		a := groups[k]
		for c, d := range a.vals {
			a.row[c] = cell(d)
			tot[c] = tot[c].Add(d)
		}
		out = append(out, a.row)
	}
	// Tartib: hisobot tartibidan faqat qator maydonlari; bo'lmasa — qator maydonlari bo'yicha.
	sortRep := *rep
	sortRep.Sort = nil
	for _, sk := range rep.Sort {
		for _, g := range rowFields {
			if sk.Field == g {
				sortRep.Sort = append(sortRep.Sort, sk)
			}
		}
	}
	if len(sortRep.Sort) == 0 {
		for _, g := range rowFields {
			sortRep.Sort = append(sortRep.Sort, metadata.ReportSort{Field: g})
		}
	}
	sortRep.GroupBy = rowFields
	if err := sortReportRows(&sortRep, out); err != nil {
		return nil, err
	}

	var cols []fieldJSON
	for _, g := range rowFields {
		f, _ := rep.Field(g)
		if rep.GroupBucket[g] != "" {
			f.Type = metadata.TypeString
		}
		cols = append(cols, fieldsJSON([]metadata.FieldDef{f})...)
	}
	for _, v := range pvals {
		f := mf
		f.Name = colOf[v]
		f.Synonyms = metadata.LocalizedString{"en": v}
		fj := fieldsJSON([]metadata.FieldDef{f})[0]
		vv := v
		fj.PivotValue = &vv
		cols = append(cols, fj)
	}
	totalCol := mf
	totalCol.Name = "pv_total"
	totalCol.Synonyms = metadata.LocalizedString{"en": "Total", "ru": "Итого", "uz-Cyrl": "Жами", "uz-Latn": "Jami"}
	cols = append(cols, fieldsJSON([]metadata.FieldDef{totalCol})...)

	reportRowsOut := make([]reportRow, len(out))
	for i, row := range out {
		reportRowsOut[i] = reportRow{Cells: row}
	}
	totals := map[string]any{}
	for c, d := range tot {
		totals[c] = cell(d)
	}
	pf, _ := rep.Field(rep.PivotField)
	if rep.GroupBucket[rep.PivotField] != "" {
		pf.Type = metadata.TypeString
	}
	return map[string]any{
		"name": rep.Name, "title": rep.Title, "synonyms": synJSON(rep.Synonyms), "source": rep.Source, "grouped": true,
		"columns": cols, "rows": reportRowsOut, "totals": totals, "source_rows": sourceRows, "chart": nil,
		"pivot": map[string]any{"field": fieldsJSON([]metadata.FieldDef{pf})[0], "value": rep.PivotValue},
	}, nil
}

func pivotKey(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// pivotLabels — pivot ustunlari sarlavhalari: ma'lumotnoma havolasi — element nomi, enum — qiymat sinonimlari
// (har til), qolganlari — qiymatning o'zi. Excel/CSV ham shu sarlavhani oladi.
func (s *Server) pivotLabels(ctx context.Context, res map[string]any) {
	pv, ok := res["pivot"].(map[string]any)
	if !ok {
		return
	}
	pf := pv["field"].(fieldJSON)
	cols := res["columns"].([]fieldJSON)
	var labels map[string]string
	if pf.RefKind == "catalog" {
		if cat, ok := s.reg().Catalog(pf.RefName); ok {
			var ids []string
			for _, c := range cols {
				if c.PivotValue != nil && *c.PivotValue != "" {
					ids = append(ids, *c.PivotValue)
				}
			}
			if len(ids) > 0 {
				recs, err := s.Store.Find(ctx, storage.Query{Table: postgres.CatalogTable(cat.Name), Where: []storage.Condition{{Column: "id", Op: storage.OpIn, Value: ids}}})
				if err == nil {
					lf := ""
					for _, f := range cat.Attributes {
						if f.Type == metadata.TypeString && (lf == "" || f.Name == "title" || f.Name == "name") {
							lf = f.Name
						}
					}
					labels = map[string]string{}
					for _, rec := range recs {
						if v, ok := rec.Fields[lf].(string); ok {
							labels[strings.ToLower(rec.ID)] = v
						}
					}
				}
			}
		}
	}
	for i, c := range cols {
		if c.PivotValue == nil {
			continue
		}
		v := *c.PivotValue
		switch {
		case labels != nil && labels[strings.ToLower(v)] != "":
			cols[i].Synonyms = map[string]string{"en": labels[strings.ToLower(v)]}
		case len(pf.ValueSynonyms) > 0 && pf.ValueSynonyms[v] != nil:
			cols[i].Synonyms = pf.ValueSynonyms[v]
		case v == "":
			cols[i].Synonyms = map[string]string{"en": "—"}
		}
	}
}
