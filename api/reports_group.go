package api

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// groupedInDB - registr hisoboti yig'indisini BAZADA hisoblaydi (sörov tili bilan): harakatlarning özi öqilmaydi, şuning uçun
// reportMaxRows çegarasi guruhlar soniga tegişli, harakatlar soniga emas (O145). Qaytaradi: har guruh va yönaliş uçun bitta
// qator va manbadagi harakatlar soni. ok=false - hisobot yoki filtr bu yölga sig'maydi, çaqiruvçi harakatlarni özi öqiydi.
func (s *Server) groupedInDB(ctx context.Context, rep *metadata.ReportDef, where []storage.Condition) (recs []storage.Record, sourceRows int, ok bool) {
	src, args, ok := groupedQuery(rep, where)
	if !ok {
		return nil, 0, false
	}
	plan, err := query.Prepare(src, s.reg())
	if err != nil {
		return nil, 0, false // masalan maydon nomi sörov tilida band söz
	}
	res, err := query.RunPlan(ctx, s.Store, plan, args, storage.QueryOptions{MaxRows: reportMaxRows})
	if err != nil {
		log.Printf("hisobot %q: bazada yig'ib bölmadi, harakatlar öqiladi: %v", rep.Name, err)
		return nil, 0, false
	}
	names := append(append([]string{}, rep.GroupBy...), rep.Totals...)
	for _, row := range res.Rows {
		f := make(map[string]any, len(names)+1)
		for i, n := range names {
			f[n] = row[i]
		}
		f[metadata.MovementKindColumn] = row[len(names)]
		n, err := toInt64(row[len(names)+1])
		if err != nil {
			return nil, 0, false
		}
		sourceRows += int(n)
		recs = append(recs, storage.Record{Fields: f})
	}
	return recs, sourceRows, true
}

// groupedQuery - groupedInDB sörovi: guruh maydonlari (davr - boşiga keltirilgan), yig'indilar, yönaliş va harakatlar soni.
func groupedQuery(rep *metadata.ReportDef, where []storage.Condition) (src string, args map[string]any, ok bool) {
	if rep.SourceKind != "register" || !rep.Grouped() {
		return "", nil, false
	}
	var keys, items []string
	for _, g := range rep.GroupBy {
		f, _ := rep.Field(g)
		e := "s." + g
		if b := rep.GroupBucket[g]; b != "" {
			e = fmt.Sprintf("BEGINOFPERIOD(s.%s, '%s')", g, b)
		} else if f.Type == metadata.TypeTimestamp {
			return "", nil, false // aniq vaqt böyiça guruh harakatlarni deyarli qisqartirmaydi
		}
		keys = append(keys, e)
	}
	keys = append(keys, "s."+metadata.MovementKindColumn)
	items = append(items, keys[:len(keys)-1]...)
	for _, t := range rep.Totals {
		items = append(items, "SUM(s."+t+")")
	}
	items = append(items, keys[len(keys)-1], "COUNT(*)")
	for i := range items {
		items[i] += fmt.Sprintf(" AS c%d", i)
	}
	args = map[string]any{}
	var conds []string
	for i, c := range where {
		p := fmt.Sprintf("P%d", i)
		if c.Value == nil {
			return "", nil, false
		}
		switch c.Op {
		case storage.OpEq:
			conds = append(conds, "s."+c.Column+" = &"+p)
		case storage.OpGte:
			conds = append(conds, "s."+c.Column+" >= &"+p)
		case storage.OpLte:
			conds = append(conds, "s."+c.Column+" <= &"+p)
		case storage.OpIn:
			conds = append(conds, "s."+c.Column+" IN (&"+p+")")
		default:
			return "", nil, false
		}
		args[p] = c.Value
	}
	src = "SELECT " + strings.Join(items, ", ") + " FROM Register." + rep.SourceName + " AS s"
	if len(conds) > 0 {
		src += " WHERE " + strings.Join(conds, " AND ")
	}
	by := strings.Join(keys, ", ")
	return src + " GROUP BY " + by + " ORDER BY " + by, args, true
}
