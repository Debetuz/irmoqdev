package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// groupedInDB - registr hisoboti yig'indisini BAZADA hisoblaydi (sörov tili bilan): harakatlarning özi öqilmaydi, şuning uçun
// reportMaxRows çegarasi guruhlar soniga tegişli, harakatlar soniga emas (O145). Qaytaradi: har guruh va yönaliş uçun bitta
// qator va manbadagi harakatlar soni. ok=false - hisobot yoki filtr bu yölga sig'maydi, çaqiruvçi harakatlarni özi öqiydi;
// err - vaqt yoki guruhlar çegarasi tugadi, harakatlarni öqişning foydasi yöq.
func (s *Server) groupedInDB(ctx context.Context, rep *metadata.ReportDef, where []storage.Condition) (recs []storage.Record, sourceRows int, ok bool, err error) {
	src, args, ok := groupedQuery(rep, where)
	if !ok {
		return nil, 0, false, nil
	}
	plan, err := query.Prepare(src, s.reg())
	if err != nil {
		return nil, 0, false, nil // masalan maydon nomi sörov tilida band söz
	}
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	res, err := query.RunPlan(ctx, s.Store, plan, args, storage.QueryOptions{MaxRows: 2 * reportMaxRows}) // kirim va çiqim alohida qator
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return nil, 0, false, fmt.Errorf("report %q: hisoblaş %s da tugamadi - filtr bering (?maydon=qiymat): %w", rep.Name, queryTimeout, ctx.Err())
	case errors.Is(err, storage.ErrResultTooLarge):
		return nil, 0, false, tooManyGroups(rep)
	default:
		log.Printf("hisobot %q: bazada yig'ib bölmadi, harakatlar öqiladi: %v", rep.Name, err)
		return nil, 0, false, nil
	}
	groups := map[string]bool{}
	names := append(append([]string{}, rep.GroupBy...), rep.Totals...)
	for _, row := range res.Rows {
		f := make(map[string]any, len(names)+1)
		for i, n := range names {
			f[n] = row[i]
		}
		f[metadata.MovementKindColumn] = row[len(names)]
		n, err := toInt64(row[len(names)+1])
		if err != nil {
			return nil, 0, false, nil
		}
		sourceRows += int(n)
		recs = append(recs, storage.Record{Fields: f})
		groups[fmt.Sprint(row[:len(rep.GroupBy)]...)] = true
	}
	if len(groups) > reportMaxRows {
		return nil, 0, false, tooManyGroups(rep)
	}
	return recs, sourceRows, true, nil
}

func tooManyGroups(rep *metadata.ReportDef) error {
	return fmt.Errorf("report %q: %d dan ortiq guruh - filtr bering (?maydon=qiymat) yoki yirikroq guruhlang", rep.Name, reportMaxRows)
}

// groupedQuery - groupedInDB sörovi: guruh maydonlari (davr - boşiga keltirilgan), yig'indilar, yönaliş va harakatlar soni. Tartib -
// guruhning birinçi harakati böyiça: hisobot saralaşida teng çiqqan guruhlar harakatlar öqilgandagi tartibda qoladi.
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
		if f, _ := rep.Field(c.Column); c.Value == nil || f.Type == metadata.TypeDecimal {
			return "", nil, false // kasr filtrini SQLite ustun aniqligiga yaxlitlab solişdiradi, sörov tili esa aniq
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
	return src + " GROUP BY " + by + " ORDER BY MIN(s.period), " + by, args, true
}
