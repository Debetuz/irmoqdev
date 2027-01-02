package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// periodKeySQL — davr kaliti ifodasi (UTC). Kalit ko'rinishlari: storage.PeriodDay...
func periodKeySQL(level string) (string, error) {
	p := "(" + colPeriod + " AT TIME ZONE 'UTC')"
	switch level {
	case storage.PeriodDay:
		return "to_char(" + p + ", 'YYYY-MM-DD')", nil
	case storage.PeriodWeek: // hafta boshi — dushanba sanasi (date_trunc('week') ISO dushanba)
		return "to_char(date_trunc('week', " + p + "), 'YYYY-MM-DD')", nil
	case storage.PeriodMonth:
		return "to_char(" + p + ", 'YYYY-MM')", nil
	case storage.PeriodQuarter:
		return "to_char(" + p + ", 'YYYY-\"Q\"Q')", nil
	case storage.PeriodYear:
		return "to_char(" + p + ", 'YYYY')", nil
	case storage.PeriodRecorder:
		return colRecorderID + "::text", nil
	}
	return "", fmt.Errorf("postgres: noma'lum davr darajasi %q (ruxsat: %v)", level, storage.PeriodLevels)
}

// ListRegisterPeriodTurnover — qarang storage.RegisterPeriodTurnoverQuery: bitta so'rov,
// GROUP BY (davr kaliti, tanlangan o'lchovlar); yig'indi NUMERIC (aniq). WithBalances —
// har davr uchun boshlang'ich/oxirgi qoldiq (periodBalancesSQL).
func (e *Engine) ListRegisterPeriodTurnover(ctx context.Context, q storage.RegisterPeriodTurnoverQuery) ([]storage.RegisterPeriodTurnoverRow, error) {
	return e.listRegisterPeriodTurnoverOn(ctx, e.db, q)
}

func (e *Engine) listRegisterPeriodTurnoverOn(ctx context.Context, conn execQuerier, q storage.RegisterPeriodTurnoverQuery) ([]storage.RegisterPeriodTurnoverRow, error) {
	return steady(e, func(c *totalsConfig) ([]storage.RegisterPeriodTurnoverRow, error) {
		return listRegisterPeriodTurnover(ctx, conn, c, q)
	})
}

func listRegisterPeriodTurnover(ctx context.Context, conn execQuerier, conf *totalsConfig, q storage.RegisterPeriodTurnoverQuery) ([]storage.RegisterPeriodTurnoverRow, error) {
	if len(q.Resources) == 0 {
		return nil, fmt.Errorf("postgres: ListRegisterPeriodTurnover: Resources bo'sh")
	}
	if q.Limit < 0 || q.Offset < 0 {
		return nil, fmt.Errorf("postgres: ListRegisterPeriodTurnover: Limit/Offset manfiy bo'lishi mumkin emas")
	}
	if q.From != nil && q.To != nil && q.To.Before(*q.From) {
		return nil, fmt.Errorf("postgres: ListRegisterPeriodTurnover: To From'dan oldin")
	}
	if (q.WithBalances || q.FillGaps) && q.Period == storage.PeriodRecorder {
		return nil, fmt.Errorf("postgres: ListRegisterPeriodTurnover: hujjat darajasida qoldiq/to'ldirish qo'llanmaydi")
	}
	pk, err := periodKeySQL(q.Period)
	if err != nil {
		return nil, err
	}
	dimCols := make([]string, len(q.Dimensions))
	for i, n := range q.Dimensions {
		if !subcontoKeyRe.MatchString(n) {
			return nil, fmt.Errorf("postgres: ListRegisterPeriodTurnover: o'lchov nomi %q identifikator emas", n)
		}
		dimCols[i] = pgColumnName(n)
	}
	res := make([]string, len(q.Resources))
	for i, r := range q.Resources {
		if !subcontoKeyRe.MatchString(r) {
			return nil, fmt.Errorf("postgres: ListRegisterPeriodTurnover: resurs nomi %q identifikator emas", r)
		}
		res[i] = pgColumnName(r)
	}

	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	var filterConds []string
	for _, n := range sortedMapKeys(q.Filter) {
		if !subcontoKeyRe.MatchString(n) {
			return nil, fmt.Errorf("postgres: ListRegisterPeriodTurnover: filtr nomi %q identifikator emas", n)
		}
		filterConds = append(filterConds, fmt.Sprintf("%s = %s", pgColumnName(n), arg(q.Filter[n])))
	}
	if len(q.Where) > 0 {
		sql, sargs, err := buildWhereAt(q.Where, len(args))
		if err != nil {
			return nil, err
		}
		filterConds, args = append(filterConds, sql), append(args, sargs...)
	}

	var query string
	stride := 3
	recorder := q.Period == storage.PeriodRecorder
	if q.WithBalances {
		stride = 5
		query = conf.periodBalancesSQL(q, pk, dimCols, res, filterConds, arg)
	} else {
		var conds []string
		if q.From != nil {
			conds = append(conds, colPeriod+" >= "+arg(*q.From))
		}
		if q.To != nil {
			conds = append(conds, colPeriod+" <= "+arg(*q.To))
		}
		conds = append(conds, filterConds...)
		sel := []string{pk + " AS pk"}
		group := []string{"pk"}
		if recorder {
			sel = append(sel, colRecorderType+" AS rt")
			group = append(group, "rt")
		}
		sel = append(sel, dimCols...)
		group = append(group, dimCols...)
		var nonZero []string
		for _, c := range res {
			rc := fmt.Sprintf("SUM(CASE WHEN %s = 'receipt' THEN %s ELSE 0 END)", colMovementKind, c)
			ex := fmt.Sprintf("SUM(CASE WHEN %s = 'expense' THEN %s ELSE 0 END)", colMovementKind, c)
			sel = append(sel, rc+" AS rc_"+c, ex+" AS ex_"+c,
				fmt.Sprintf("SUM(CASE WHEN %s = 'receipt' THEN %s ELSE -%s END) AS to_%s", colMovementKind, c, c, c))
			nonZero = append(nonZero, rc+" <> 0", ex+" <> 0")
		}
		query = fmt.Sprintf("SELECT %s FROM %s", strings.Join(sel, ", "), RegisterTable(q.Register))
		if len(conds) > 0 {
			query += " WHERE " + strings.Join(conds, " AND ")
		}
		query += " GROUP BY " + strings.Join(group, ", ")
		if q.HideZero && !q.FillGaps {
			query += " HAVING " + strings.Join(nonZero, " OR ")
		}
		order := []string{"pk"}
		if recorder {
			order = []string{"MIN(" + colPeriod + ")", "pk"}
		}
		order = append(order, dimCols...)
		query += " ORDER BY " + strings.Join(order, ", ")
		if q.Limit > 0 && !q.FillGaps {
			query += fmt.Sprintf(" LIMIT %d", q.Limit)
		}
		if q.Offset > 0 && !q.FillGaps {
			query += fmt.Sprintf(" OFFSET %d", q.Offset)
		}
	}

	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		if err = translateError(err); noSuchDim(q.Filter, err) {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()

	head := 1
	if recorder {
		head = 2
	}
	var out []storage.RegisterPeriodTurnoverRow
	for rows.Next() {
		raw := make([]any, head+len(dimCols)+stride*len(res))
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		row := storage.RegisterPeriodTurnoverRow{
			Period:  fmt.Sprintf("%v", normalizeScanned(raw[0])),
			Dims:    make(map[string]any, len(dimCols)),
			Receipt: map[string]string{}, Expense: map[string]string{}, Turnover: map[string]string{},
		}
		if q.WithBalances {
			row.Opening, row.Closing = map[string]string{}, map[string]string{}
		}
		if recorder {
			row.RecorderType = fmt.Sprintf("%v", normalizeScanned(raw[1]))
		}
		for i, n := range q.Dimensions {
			row.Dims[n] = normalizeScanned(raw[head+i])
		}
		base := head + len(dimCols)
		for i, r := range q.Resources {
			at := func(j int) string { return fmt.Sprintf("%v", normalizeScanned(raw[base+i*stride+j])) }
			row.Receipt[r], row.Expense[r], row.Turnover[r] = at(0), at(1), at(2)
			if q.WithBalances {
				row.Opening[r], row.Closing[r] = at(3), at(4)
			}
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, translateError(err)
	}
	if q.FillGaps {
		return storage.FillPeriodGaps(q, out)
	}
	return out, nil
}

// periodBalancesSQL — har (davr, o'lchovlar) uchun kirim, chiqim, aylanma, boshlang'ich va
// oxirgi qoldiq (OneBase `ОстаткиИОбороты` usuli + oyna funksiyasi). Manbalar UNION ALL:
// (1) From oyidan oldingi oylar jamlanmasi (jamlanma yoqilgan bo'lsa), (2) oy boshidan
// From'gacha "dum" harakatlar (jamlanmasiz — From'dan oldingi BARCHA harakatlar) — ikkalasi
// davr kaliti ” (sentinel: birinchi tartiblanadi), (3) [From, To] harakatlari davr kaliti
// bilan (kirim/chiqim alohida). GROUP BY (davr, o'lchovlar); boshlang'ich qoldiq = shu
// o'lchovlar kaliti bo'yicha OLDINGI qatorlar (sentinel ham) sof yig'indisi (SUM OVER).
func (conf *totalsConfig) periodBalancesSQL(q storage.RegisterPeriodTurnoverQuery, pk string, dimCols, res, filterConds []string, arg func(any) string) string {
	table := RegisterTable(q.Register)
	tt := conf.readTotals(table)
	where := func(extra ...string) string {
		all := append(append([]string{}, extra...), filterConds...)
		if len(all) == 0 {
			return ""
		}
		return " WHERE " + strings.Join(all, " AND ")
	}
	cols := func(pkExpr string, nExpr, pExpr, rExpr func(c string) string) string {
		out := []string{pkExpr + " AS pk"}
		out = append(out, dimCols...)
		for _, c := range res {
			out = append(out, nExpr(c)+" AS n_"+c, pExpr(c)+" AS p_"+c, rExpr(c)+" AS r_"+c)
		}
		return strings.Join(out, ", ")
	}
	zero := func(string) string { return "0" }
	plain := func(c string) string { return c }
	signed := func(c string) string {
		return fmt.Sprintf("CASE WHEN %s = 'receipt' THEN %s ELSE -%s END", colMovementKind, c, c)
	}
	kindOnly := func(kind string) func(string) string {
		return func(c string) string {
			return fmt.Sprintf("CASE WHEN %s = '%s' THEN %s ELSE 0 END", colMovementKind, kind, c)
		}
	}

	var branches []string
	var from, to *time.Time
	if q.From != nil {
		t := q.From.Round(time.Microsecond) // timestamptz aniqligi (oy kaliti shundan)
		from = &t
	}
	if q.To != nil {
		t := q.To.Round(time.Microsecond)
		to = &t
	}
	sentinel := "''::text"
	if from != nil {
		fromPh := arg(*from)
		if tt != nil {
			mk := arg(storage.TotalsMonthKey(*from))
			ms := arg(storage.TotalsMonthStart(*from))
			branches = append(branches,
				fmt.Sprintf("SELECT %s FROM %s%s", cols(sentinel, plain, zero, zero), tt.totalsTable, where(totalsMonthCol+" < "+mk)),
				fmt.Sprintf("SELECT %s FROM %s%s", cols(sentinel, signed, zero, zero), table, where(colPeriod+" >= "+ms, colPeriod+" < "+fromPh)),
			)
		} else {
			branches = append(branches,
				fmt.Sprintf("SELECT %s FROM %s%s", cols(sentinel, signed, zero, zero), table, where(colPeriod+" < "+fromPh)))
		}
	}
	var turnExtra []string
	if from != nil {
		turnExtra = append(turnExtra, colPeriod+" >= "+arg(*from))
	}
	if to != nil {
		turnExtra = append(turnExtra, colPeriod+" <= "+arg(*to))
	}
	branches = append(branches,
		fmt.Sprintf("SELECT %s FROM %s%s", cols(pk, zero, kindOnly("receipt"), kindOnly("expense")), table, where(turnExtra...)))

	partition := ""
	if len(dimCols) > 0 {
		partition = "PARTITION BY " + strings.Join(dimCols, ", ") + " "
	}
	inner := append([]string{"pk"}, dimCols...)
	outer := append([]string{"pk"}, dimCols...)
	var nonZero []string
	for _, c := range res {
		inner = append(inner,
			fmt.Sprintf("SUM(p_%s) AS rc_%s", c, c),
			fmt.Sprintf("SUM(r_%s) AS ex_%s", c, c),
			fmt.Sprintf("SUM(n_%s) AS nn_%s", c, c),
			fmt.Sprintf("COALESCE(SUM(SUM(n_%s) + SUM(p_%s) - SUM(r_%s)) OVER (%sORDER BY pk ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING), 0) AS op_%s", c, c, c, partition, c),
		)
		outer = append(outer,
			"rc_"+c, "ex_"+c, fmt.Sprintf("rc_%s - ex_%s AS to_%s", c, c, c), "op_"+c,
			fmt.Sprintf("op_%s + nn_%s + rc_%s - ex_%s AS cl_%s", c, c, c, c, c))
		nonZero = append(nonZero, fmt.Sprintf("rc_%s <> 0 OR ex_%s <> 0 OR op_%s <> 0", c, c, c))
	}
	groupCols := append([]string{"pk"}, dimCols...)
	// FillGaps: "asos" qatorlar (pk = '', From'dan oldingi qoldiq) ham qaytadi — FillPeriodGaps ularni ishlatadi.
	baseFilter := " WHERE pk <> ''"
	if q.FillGaps {
		baseFilter = ""
	}
	query := fmt.Sprintf("SELECT %s FROM (SELECT %s FROM (%s) u GROUP BY %s) g%s",
		strings.Join(outer, ", "), strings.Join(inner, ", "), strings.Join(branches, " UNION ALL "), strings.Join(groupCols, ", "), baseFilter)
	if q.HideZero && !q.FillGaps {
		query += " AND (" + strings.Join(nonZero, " OR ") + ")"
	}
	query += " ORDER BY " + strings.Join(append([]string{"pk"}, dimCols...), ", ")
	if q.Limit > 0 && !q.FillGaps {
		query += fmt.Sprintf(" LIMIT %d", q.Limit)
	}
	if q.Offset > 0 && !q.FillGaps {
		query += fmt.Sprintf(" OFFSET %d", q.Offset)
	}
	return query
}
