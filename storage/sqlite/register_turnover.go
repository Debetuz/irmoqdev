package sqlite

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// ListRegisterTurnover — postgres tengdoshi (qarang storage.RegisterTurnoverQuery
// va postgres/register_turnover.go): uchta manba UNION ALL (jamlanma oldingi
// oylar, oy "dumi", davr harakatlari) + GROUP BY o'lchovlar. Yig'indilar ANIQ
// butun son (scalarExpr) — float yo'q.
func (e *Engine) ListRegisterTurnover(ctx context.Context, q storage.RegisterTurnoverQuery) ([]storage.RegisterTurnoverRow, error) {
	return e.listRegisterTurnoverOn(ctx, e.db, q)
}

func (e *Engine) listRegisterTurnoverOn(ctx context.Context, conn execQuerier, q storage.RegisterTurnoverQuery) ([]storage.RegisterTurnoverRow, error) {
	return steady(e, func(c *totalsConfig) ([]storage.RegisterTurnoverRow, error) {
		return e.listRegisterTurnoverWith(ctx, conn, c, q)
	})
}

func (e *Engine) listRegisterTurnoverWith(ctx context.Context, conn execQuerier, conf *totalsConfig, q storage.RegisterTurnoverQuery) ([]storage.RegisterTurnoverRow, error) {
	if len(q.Resources) == 0 {
		return nil, fmt.Errorf("sqlite: ListRegisterTurnover: Resources bo'sh")
	}
	if q.Limit < 0 || q.Offset < 0 {
		return nil, fmt.Errorf("sqlite: ListRegisterTurnover: Limit/Offset manfiy bo'lishi mumkin emas")
	}
	if q.From != nil && q.To != nil && q.To.Before(*q.From) {
		return nil, fmt.Errorf("sqlite: ListRegisterTurnover: To From'dan oldin")
	}
	table := RegisterTable(q.Register)
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return nil, err
	}
	dimCols := make([]string, len(q.Dimensions))
	dimKinds := make([]column, len(q.Dimensions))
	kindOf := map[string]column{}
	for i, n := range q.Dimensions {
		col, err := lookupColumn(cols, table, n)
		if err != nil {
			return nil, err
		}
		dimCols[i], dimKinds[i] = sqliteColumnName(n), col
		kindOf[n] = col
	}
	res := make([]string, len(q.Resources))
	resKinds := make([]column, len(q.Resources))
	scalars := make([]string, len(q.Resources))
	for i, r := range q.Resources {
		col, err := lookupColumn(cols, table, r)
		if err != nil {
			return nil, err
		}
		sc, err := scalarExpr(table, sqliteColumnName(r), col)
		if err != nil {
			return nil, err
		}
		res[i], resKinds[i], scalars[i] = sqliteColumnName(r), col, sc
	}

	var condArgs []any
	var conds []string
	filterNames := make([]string, 0, len(q.Filter))
	for n := range q.Filter {
		filterNames = append(filterNames, n)
	}
	sort.Strings(filterNames)
	for _, n := range filterNames {
		col, ok := kindOf[n]
		if !ok {
			return nil, fmt.Errorf("sqlite: ListRegisterTurnover: filtr %q registr o'lchovi emas", n)
		}
		v, err := toDBValue(col, q.Filter[n])
		if err != nil {
			return nil, fmt.Errorf("sqlite: ListRegisterTurnover: %s.%s: %w", table, n, err)
		}
		condArgs = append(condArgs, v)
		conds = append(conds, sqliteColumnName(n)+" = ?")
	}

	// "?" belgilari SQL matni tartibida to'ldiriladi: har tarmoq o'z argumentlarini
	// (avval o'z shartlari, keyin o'lchov filtri) shu tartibda qo'shadi.
	var args []any
	branch := func(from, colsSQL string, extra []string, extraArgs []any) string {
		all := append(append([]string{}, extra...), conds...)
		args = append(args, extraArgs...)
		args = append(args, condArgs...)
		w := ""
		if len(all) > 0 {
			w = " WHERE " + strings.Join(all, " AND ")
		}
		return fmt.Sprintf("SELECT %s FROM %s%s", colsSQL, from, w)
	}
	build := func(nExpr, pExpr, rExpr func(i int) string) string {
		out := append([]string{}, dimCols...)
		for i, c := range res {
			out = append(out, nExpr(i)+" AS n_"+c, pExpr(i)+" AS p_"+c, rExpr(i)+" AS r_"+c)
		}
		return strings.Join(out, ", ")
	}
	zero := func(int) string { return "0" }
	plain := func(i int) string { return scalars[i] }
	signed := func(i int) string {
		return fmt.Sprintf("CASE WHEN %s = 'receipt' THEN %s ELSE -(%s) END", colMovementKind, scalars[i], scalars[i])
	}
	kindOnly := func(kind string) func(int) string {
		return func(i int) string {
			return fmt.Sprintf("CASE WHEN %s = '%s' THEN %s ELSE 0 END", colMovementKind, kind, scalars[i])
		}
	}

	tt := conf.readTotals(table)
	var branches []string
	if q.From != nil {
		if tt != nil {
			// Jamlanma ustunlari ham xuddi shu nomlarda: scalarExpr o'sha ifodani beradi.
			branches = append(branches,
				branch(tt.totalsTable, build(plain, zero, zero), []string{totalsMonthCol + " < ?"}, []any{storage.TotalsMonthKey(*q.From)}),
				branch(table, build(signed, zero, zero),
					[]string{colPeriod + " >= ?", colPeriod + " < ?"},
					[]any{formatTime(storage.TotalsMonthStart(*q.From)), formatTime(*q.From)}),
			)
		} else {
			branches = append(branches,
				branch(table, build(signed, zero, zero), []string{colPeriod + " < ?"}, []any{formatTime(*q.From)}))
		}
	}
	var turnExtra []string
	var turnArgs []any
	if q.From != nil {
		turnExtra = append(turnExtra, colPeriod+" >= ?")
		turnArgs = append(turnArgs, formatTime(*q.From))
	}
	if q.To != nil {
		turnExtra = append(turnExtra, colPeriod+" <= ?")
		turnArgs = append(turnArgs, formatTime(*q.To))
	}
	branches = append(branches, branch(table, build(zero, kindOnly("receipt"), kindOnly("expense")), turnExtra, turnArgs))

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
	switch {
	case q.Limit > 0:
		query += fmt.Sprintf(" LIMIT %d", q.Limit)
		if q.Offset > 0 {
			query += fmt.Sprintf(" OFFSET %d", q.Offset)
		}
	case q.Offset > 0:
		query += fmt.Sprintf(" LIMIT -1 OFFSET %d", q.Offset)
	}

	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translateError(err)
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
			v, err := fromDBValue(dimKinds[i], raw[i])
			if err != nil {
				return nil, fmt.Errorf("sqlite: ListRegisterTurnover: %s.%s: %w", table, n, err)
			}
			row.Dims[n] = v
		}
		base := len(dimCols)
		targets := []map[string]string{row.Opening, row.Receipt, row.Expense, row.Closing}
		for i, r := range q.Resources {
			for j, target := range targets {
				d, _, err := scaledDecimal(raw[base+i*4+j], resKinds[i])
				if err != nil {
					return nil, fmt.Errorf("sqlite: ListRegisterTurnover: %s.%s: %w", table, r, err)
				}
				target[r] = formatDecimal(d, resKinds[i])
			}
		}
		out = append(out, row)
	}
	return out, translateError(rows.Err())
}
