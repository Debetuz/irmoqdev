package sqlgen

import (
	"slices"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// prune - virtual jadvalning shu SELECT'ga kerak bölmagan qismini hisoblamaydi (O159):
//   - sörovda işlatilmagan resurslar;
//   - natijaga taʼsir qilmaydigan ölçovlar: `SELECT SUM(b.amount_balance) FROM Register.Batches.Balance(NULL) AS b` uçun qoldiqni
//     tovar, ombor, partiya kesimida guruhlab keyin qöşiş şart emas. Bu faqat resurslar oddiy SUM() içida turganda töğri:
//     COUNT(*), MIN, şart (`WHERE b.amount_balance > 0`) qatorlarning özini köradi, ularda guruhlaş töliq qoladi.
//
// Tanilmagan ifoda yoki içki sörov bölsa jadval özgarişsiz qaytadi.
func prune(src storage.PlanSource, s *storage.PlanSelect, order []storage.PlanOrder) storage.PlanSource {
	v, ok := src.(*storage.PlanVirtual)
	if !ok || v.Kind == "info_slice_last" {
		return src
	}
	u := usage{v: v, dims: map[string]bool{}, res: map[string]bool{}, additive: true}
	for _, it := range s.Items {
		u.expr(it.Expr)
	}
	for _, j := range s.Joins {
		u.expr(j.On)
	}
	u.expr(s.Where)
	for _, e := range s.GroupBy {
		u.expr(e)
	}
	u.expr(s.Having)
	for _, o := range order {
		u.expr(o.Expr)
	}
	if u.unknown {
		return src
	}
	c := *v
	c.Resources = slices.DeleteFunc(slices.Clone(v.Resources), func(r storage.PlanColumn) bool { return !u.res[r.Name] })
	if len(c.Resources) == 0 && len(v.Resources) > 0 {
		c.Resources = v.Resources[:1] // COUNT(*) yoki faqat kalitlar: SELECT röyxati böş qolmasin
	}
	// Davrli BalanceAndTurnover'da boşlanğiç qoldiq faqat şu davrda harakati bor kalitlar uçun çiqadi: kalit özgarsa, natija ham özgaradi.
	periodic := v.Kind == "register_balance_turnover" && v.Period != ""
	if u.additive && (u.agg || len(s.GroupBy) > 0) && !periodic {
		c.Dims = slices.DeleteFunc(slices.Clone(v.Dims), func(d storage.PlanColumn) bool { return !u.dims[strings.ToLower(d.Name)] })
	}
	return &c
}

// usage - SELECT virtual jadvalning nimasini işlatadi.
type usage struct {
	v        *storage.PlanVirtual
	dims     map[string]bool
	res      map[string]bool
	agg      bool // agregat bor: natija qatori jadval qatori emas
	additive bool // resurslar faqat SUM(ustun) içida, boşqa agregat yöq
	unknown  bool // ifoda töliq öqilmadi
}

func (u *usage) column(x *storage.PColumn, summed bool) {
	if !strings.EqualFold(x.Alias, u.v.Alias) {
		if summed { // boşqa manbaning yiğindisi şu jadval qatorlari soniga bog'liq
			u.additive = false
		}
		return
	}
	name := strings.ToLower(x.Column)
	for _, d := range u.v.Dims {
		if strings.EqualFold(d.Name, name) {
			u.dims[name] = true
			if summed {
				u.additive = false
			}
			return
		}
	}
	for _, r := range u.v.Resources {
		if strings.HasPrefix(name, strings.ToLower(r.Name)+"_") {
			u.res[r.Name] = true
			if !summed {
				u.additive = false
			}
		}
	}
}

func (u *usage) expr(e storage.PlanExpr) {
	switch x := e.(type) {
	case nil, *storage.PLiteral, *storage.PParam, *storage.PResultColumn:
	case *storage.PColumn:
		u.column(x, false)
	case *storage.PCall:
		if x.Agg {
			u.agg = true
			if len(x.Args) == 1 && x.Func == "SUM" && !x.Distinct {
				if c, ok := x.Args[0].(*storage.PColumn); ok {
					u.column(c, true)
					return
				}
			}
			u.additive = false
		}
		u.all(x.Args)
		if x.Over != nil {
			u.additive = false
			u.all(x.Over.Partition)
			for _, o := range x.Over.Order {
				u.expr(o.Expr)
			}
		}
	case *storage.PCast:
		u.expr(x.X)
	case *storage.PUnary:
		u.expr(x.X)
	case *storage.PBinary:
		u.expr(x.L)
		u.expr(x.R)
	case *storage.PIsNull:
		u.expr(x.X)
	case *storage.PIn:
		u.expr(x.X)
		u.all(x.List)
		u.unknown = u.unknown || x.Sub != nil
	case *storage.PBetween:
		u.expr(x.X)
		u.expr(x.Lo)
		u.expr(x.Hi)
	case *storage.PLike:
		u.expr(x.X)
		u.expr(x.Pattern)
	case *storage.PCase:
		u.expr(x.Operand)
		for _, w := range x.Whens {
			u.expr(w.Cond)
			u.expr(w.Then)
		}
		u.expr(x.Else)
	default:
		u.unknown = true
	}
}

func (u *usage) all(es []storage.PlanExpr) {
	for _, e := range es {
		u.expr(e)
	}
}
