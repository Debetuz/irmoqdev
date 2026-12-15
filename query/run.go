package query

import (
	"context"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Result — so'rov natijasi: tekis qatorlar va (TOTALS bo'lsa) jamlanma daraxti.
type Result struct {
	Columns []storage.PlanColumn
	Rows    [][]any
	Totals  *TotalsResult // faqat so'rovda TOTALS bo'lganda
}

// Run — so'rov matnini o'qiydi, sxema bilan tekshiradi, bazada (faqat o'qish) bajaradi va TOTALS bo'lsa jamlanmani hisoblaydi.
// API va Tengo `query` obyekti shu funksiyadan foydalanadi. args — nom -> qiymat (decimal — MATN; sana — RFC3339 matn yoki time.Time).
func Run(ctx context.Context, eng storage.Engine, reg *metadata.SchemaRegistry, src string, args map[string]any, opts storage.QueryOptions) (*Result, error) {
	plan, err := Prepare(src, reg)
	if err != nil {
		return nil, err
	}
	return RunPlan(ctx, eng, plan, args, opts)
}

// RunPlan — tayyor reja (Prepare natijasi) bilan; bir so'rov ko'p marta turli parametrlar bilan bajarilsa Prepare bir marta chaqiriladi.
func RunPlan(ctx context.Context, eng storage.Engine, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*Result, error) {
	res, err := eng.RunQuery(ctx, plan, args, opts)
	if err != nil {
		return nil, err
	}
	out := &Result{Columns: res.Columns, Rows: res.Rows}
	if plan.Totals != nil {
		var anc Ancestors
		for _, by := range plan.Totals.By {
			if !by.Hierarchy || by.Lookup == nil {
				continue
			}
			lr, err := eng.RunQuery(ctx, by.Lookup, nil, storage.QueryOptions{MaxRows: 1000000})
			if err != nil {
				return nil, err
			}
			m := map[string]string{}
			for _, r := range lr.Rows {
				id, _ := r[0].(string)
				if p, ok := r[1].(string); ok && id != "" {
					m[id] = p
				}
			}
			if anc == nil {
				anc = Ancestors{}
			}
			anc[by.Column] = m
		}
		if out.Totals, err = BuildTotalsTree(plan, res, anc); err != nil {
			return nil, err
		}
	}
	return out, nil
}
