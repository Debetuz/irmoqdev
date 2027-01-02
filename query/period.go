package query

import (
	"slices"

	"github.com/Debetuz/irmoqdev/storage"
)

// PeriodEndParams - davr oxiri parametrlari: hisobot va dataset ularga keyingi davrning boşini oladi, u davrga kirmaydi.
var PeriodEndParams = []string{"PeriodEnd", "To", "DateTo", "End", "NextMonthStart"}

// ExclusiveEnd - rejadagi virtual jadvallarda davr oxiri kirmaydi: `Turnover(&From, &To)` va `Balance(&To)` şu lahzaning
// öziga yozilgan harakatni olmaydi (`< &To`). Faqat PeriodEndParams dagi nomlar: `Balance(&Now)` avvalgidek (`<=`).
// Hisobot va dataset uçun; skriptdagi query.run da &To - hujjatning öz lahzasi, u kiradi.
func ExclusiveEnd(plan *storage.PlanQuery) error {
	srcs, err := planSourceNodes(plan)
	if err != nil {
		return err
	}
	for _, src := range srcs {
		if v, ok := src.(*storage.PlanVirtual); ok {
			v.ExclusiveEnd = isPeriodEnd(v.To) || isPeriodEnd(v.AsOf)
		}
	}
	if inner := plan.WithParamTypes; inner != nil {
		plan.WithParamTypes = func(types map[string]storage.ColType) (*storage.PlanQuery, error) {
			p, err := inner(types) // yangi reja: belgi unga ham kerak
			if err != nil {
				return nil, err
			}
			return p, ExclusiveEnd(p)
		}
	}
	return nil
}

func isPeriodEnd(e storage.PlanExpr) bool {
	p, ok := e.(*storage.PParam)
	return ok && slices.Contains(PeriodEndParams, p.Name)
}
