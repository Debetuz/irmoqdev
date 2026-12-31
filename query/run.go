package query

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/shopspring/decimal"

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
	return RunScoped(ctx, eng, reg, src, args, nil, opts)
}

// RunScoped - Run, lekin har manba foydalanuvçining qator çeklovi bilan öqiladi (scope.go). scope nil - çeklovsiz.
func RunScoped(ctx context.Context, eng storage.Engine, reg *metadata.SchemaRegistry, src string, args map[string]any, scope ScopeFunc, opts storage.QueryOptions) (*Result, error) {
	plan, err := Prepare(src, reg)
	if err != nil {
		return nil, err
	}
	if scope != nil {
		if err := applyScope(plan, reg, scope); err != nil {
			return nil, err
		}
	}
	return RunPlan(ctx, eng, plan, args, opts)
}

// RunPlan — tayyor reja (Prepare natijasi) bilan; bir so'rov ko'p marta turli parametrlar bilan bajarilsa Prepare bir marta chaqiriladi.
func RunPlan(ctx context.Context, eng storage.Engine, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*Result, error) {
	if types := widerParamTypes(plan.Params, args); len(types) > 0 && plan.WithParamTypes != nil {
		var err error
		if plan, err = plan.WithParamTypes(types); err != nil {
			return nil, err
		}
	}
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

// JSONArgs - JSON'dan (UseNumber) öqilgan parametrlarda sonni matnga aylantiradi, röyxat elementlari va jadval qatorlarida ham:
// decimal float orqali ötmasin. args joyida özgaradi.
func JSONArgs(args map[string]any) {
	for k, v := range args {
		args[k] = jsonArg(v)
	}
}

func jsonArg(v any) any {
	switch x := v.(type) {
	case json.Number:
		return x.String()
	case []any:
		for i, it := range x {
			x[i] = jsonArg(it)
		}
	case map[string]any:
		JSONArgs(x)
	}
	return v
}

// widerParamTypes - qiymati rejadagi turiga siğmaydigan decimal parametrlar va ularga YETARLI tur (nom -> tur). Rejada parametr
// turi qöşni ustundan olinadi (`i.price * &R` - R narx turida), qiymat esa köpröq kasr xonali bölişi mumkin. Şkala faqat
// kengayadi. Qiymat 38 raqamga umuman siğmasa yozilmaydi: taqqoslaşda bu zararsiz, boşqa joyda sqlgen aniq xato beradi.
// Notöğri qiymat ötkazib yuboriladi - xatosini sqlgen.BindArgs aytadi.
func widerParamTypes(params []storage.PlanParam, args map[string]any) map[string]storage.ColType {
	var out map[string]storage.ColType
	for _, p := range params {
		if p.Type.Kind != storage.ValDecimal {
			continue
		}
		var d decimal.Decimal
		switch x := args[p.Name].(type) {
		case string:
			if metadata.DecimalTextOK(x) != nil {
				continue
			}
			var err error
			if d, err = decimal.NewFromString(x); err != nil {
				continue
			}
		case decimal.Decimal:
			d = x
		case int:
			d = decimal.NewFromInt(int64(x))
		case int64:
			d = decimal.NewFromInt(x)
		default:
			continue
		}
		if e := d.Exponent(); e > maxDecimalPrecision || e < -1000 {
			continue // 38 raqamga siğmaydi; ulkan darajani matnga yoymaymiz
		}
		whole, frac, _ := strings.Cut(d.Abs().String(), ".") // String() - ortiqça nollarsiz, sqlgen.BindArgs bilan bir xil
		whole = strings.TrimLeft(whole, "0")
		if len(whole) <= p.Type.Precision-p.Type.Scale && len(frac) <= p.Type.Scale {
			continue
		}
		scale := maxInt(p.Type.Scale, len(frac))
		if len(whole)+scale > maxDecimalPrecision {
			continue
		}
		if out == nil {
			out = map[string]storage.ColType{}
		}
		out[p.Name] = decimalType(maxInt(p.Type.Precision-p.Type.Scale, len(whole))+scale, scale).ColType
	}
	return out
}
