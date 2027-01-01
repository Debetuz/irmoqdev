package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// ListRegisterTurnover — qarang storage.RegisterTurnoverQuery. OneBase'dagi
// `genBalancesAndTurnoversFromTotals` usuli: bitta so'rov, uchta manba
// UNION ALL — (1) From oyidan oldingi oylar jamlanmasi, (2) oy boshidan From'gacha
// "dum" harakatlar (ishorali), (3) [From, To] davr harakatlari (kirim/chiqim
// alohida) — so'ng o'lchovlar bo'yicha GROUP BY. Jamlanma yo'q bo'lsa (1) yo'q va
// (2) — From'dan oldingi BARCHA harakatlar.
func (e *Engine) ListRegisterTurnover(ctx context.Context, q storage.RegisterTurnoverQuery) ([]storage.RegisterTurnoverRow, error) {
	return e.listRegisterTurnoverOn(ctx, e.db, q)
}

func (e *Engine) listRegisterTurnoverOn(ctx context.Context, conn execQuerier, q storage.RegisterTurnoverQuery) ([]storage.RegisterTurnoverRow, error) {
	return steady(e, func(c *totalsConfig) ([]storage.RegisterTurnoverRow, error) {
		return listRegisterTurnover(ctx, conn, c, q)
	})
}

func listRegisterTurnover(ctx context.Context, conn execQuerier, conf *totalsConfig, q storage.RegisterTurnoverQuery) ([]storage.RegisterTurnoverRow, error) {
	if len(q.Resources) == 0 {
		return nil, fmt.Errorf("postgres: ListRegisterTurnover: Resources bo'sh")
	}
	if q.Limit < 0 || q.Offset < 0 {
		return nil, fmt.Errorf("postgres: ListRegisterTurnover: Limit/Offset manfiy bo'lishi mumkin emas")
	}
	if q.From != nil && q.To != nil && q.To.Before(*q.From) {
		return nil, fmt.Errorf("postgres: ListRegisterTurnover: To From'dan oldin")
	}
	isDim := make(map[string]bool, len(q.Dimensions))
	dimCols := make([]string, len(q.Dimensions))
	for i, n := range q.Dimensions {
		isDim[n] = true
		dimCols[i] = pgColumnName(n)
	}
	res := make([]string, len(q.Resources))
	for i, r := range q.Resources {
		res[i] = pgColumnName(r)
	}

	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	var conds []string
	for _, n := range sortedMapKeys(q.Filter) {
		if !isDim[n] {
			return nil, fmt.Errorf("postgres: ListRegisterTurnover: filtr %q registr o'lchovi emas", n)
		}
		conds = append(conds, fmt.Sprintf("%s = %s", pgColumnName(n), arg(q.Filter[n])))
	}
	table := RegisterTable(q.Register)
	tt := conf.readTotals(table)

	// and — shartlar ro'yxatiga cond'ni qo'shib, " WHERE ..." qaytaradi.
	where := func(extra ...string) string {
		all := append(append([]string{}, extra...), conds...)
		if len(all) == 0 {
			return ""
		}
		return " WHERE " + strings.Join(all, " AND ")
	}
	// Ustunlar: har resurs uchun n (boshlang'ich hissa), p (kirim), r (chiqim).
	cols := func(nExpr, pExpr, rExpr func(c string) string) string {
		out := append([]string{}, dimCols...)
		for _, c := range res {
			out = append(out, nExpr(c)+" AS n_"+c, pExpr(c)+" AS p_"+c, rExpr(c)+" AS r_"+c)
		}
		return strings.Join(out, ", ")
	}
	zero := func(string) string { return "0" }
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
	if from != nil {
		fromPh := arg(*from)
		if tt != nil {
			mk := arg(storage.TotalsMonthKey(*from))
			ms := arg(storage.TotalsMonthStart(*from))
			branches = append(branches,
				fmt.Sprintf("SELECT %s FROM %s%s", cols(func(c string) string { return c }, zero, zero), tt.totalsTable, where(totalsMonthCol+" < "+mk)),
				fmt.Sprintf("SELECT %s FROM %s%s", cols(signed, zero, zero), table, where(colPeriod+" >= "+ms, colPeriod+" < "+fromPh)),
			)
		} else {
			branches = append(branches,
				fmt.Sprintf("SELECT %s FROM %s%s", cols(signed, zero, zero), table, where(colPeriod+" < "+fromPh)))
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
		fmt.Sprintf("SELECT %s FROM %s%s", cols(zero, kindOnly("receipt"), kindOnly("expense")), table, where(turnExtra...)))

	sel := append([]string{}, dimCols...)
	var nonZero []string
	for _, c := range res {
		sel = append(sel,
			fmt.Sprintf("SUM(n_%s) AS o_%s", c, c),
			fmt.Sprintf("SUM(p_%s) AS p_%s", c, c),
			fmt.Sprintf("SUM(r_%s) AS r_%s", c, c),
			fmt.Sprintf("SUM(n_%s) + SUM(p_%s) - SUM(r_%s) AS c_%s", c, c, c, c),
		)
		nonZero = append(nonZero, fmt.Sprintf("SUM(n_%s) <> 0 OR SUM(p_%s) <> 0 OR SUM(r_%s) <> 0", c, c, c))
	}
	query := fmt.Sprintf("SELECT %s FROM (%s) u", strings.Join(sel, ", "), strings.Join(branches, " UNION ALL "))
	if len(dimCols) > 0 {
		query += " GROUP BY " + strings.Join(dimCols, ", ")
	}
	if q.HideZero {
		query += " HAVING " + strings.Join(nonZero, " OR ")
	}
	if len(dimCols) > 0 {
		query += " ORDER BY " + strings.Join(dimCols, ", ")
	}
	if q.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", q.Limit)
	}
	if q.Offset > 0 {
		query += fmt.Sprintf(" OFFSET %d", q.Offset)
	}

	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		if err = translateError(err); noSuchDim(q.Filter, err) {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()

	var out []storage.RegisterTurnoverRow
	for rows.Next() {
		raw := make([]any, len(dimCols)+4*len(res))
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		row := storage.RegisterTurnoverRow{
			Dims:    make(map[string]any, len(dimCols)),
			Opening: map[string]string{}, Receipt: map[string]string{}, Expense: map[string]string{}, Closing: map[string]string{},
		}
		for i, n := range q.Dimensions {
			row.Dims[n] = normalizeScanned(raw[i])
		}
		base := len(dimCols)
		for i, r := range q.Resources {
			row.Opening[r] = fmt.Sprintf("%v", normalizeScanned(raw[base+i*4]))
			row.Receipt[r] = fmt.Sprintf("%v", normalizeScanned(raw[base+i*4+1]))
			row.Expense[r] = fmt.Sprintf("%v", normalizeScanned(raw[base+i*4+2]))
			row.Closing[r] = fmt.Sprintf("%v", normalizeScanned(raw[base+i*4+3]))
		}
		out = append(out, row)
	}
	return out, translateError(rows.Err())
}
