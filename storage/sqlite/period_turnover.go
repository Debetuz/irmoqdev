package sqlite

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// periodKeySQL — davr kaliti ifodasi (UTC); postgres tengdoshi bilan BIR XIL kalit
// ko'rinishlari. `period` matni qat'iy formatda (timeLayout) — birinchi 19 belgi
// "YYYY-MM-DDTHH:MM:SS", strftime/date shunga ishlaydi.
func periodKeySQL(level string) (string, error) {
	p := "substr(" + colPeriod + ", 1, 19)"
	switch level {
	case storage.PeriodDay:
		return "date(" + p + ")", nil
	case storage.PeriodWeek: // hafta boshi — dushanba: 6 kun orqaga, keyingi dushanbagacha
		return "date(" + p + ", '-6 days', 'weekday 1')", nil
	case storage.PeriodMonth:
		return "strftime('%Y-%m', " + p + ")", nil
	case storage.PeriodQuarter:
		return "(strftime('%Y', " + p + ") || '-Q' || CAST((CAST(strftime('%m', " + p + ") AS INTEGER) - 1) / 3 + 1 AS TEXT))", nil
	case storage.PeriodYear:
		return "strftime('%Y', " + p + ")", nil
	case storage.PeriodRecorder:
		return colRecorderID, nil
	}
	return "", fmt.Errorf("sqlite: noma'lum davr darajasi %q (ruxsat: %v)", level, storage.PeriodLevels)
}

// ListRegisterPeriodTurnover — postgres tengdoshi (qarang storage.RegisterPeriodTurnoverQuery).
// Yig'indilar ANIQ butun son (scalarExpr) — float yo'q. WithBalances — har davr uchun
// boshlang'ich/oxirgi qoldiq (postgres periodBalancesSQL bilan bir xil usul).
func (e *Engine) ListRegisterPeriodTurnover(ctx context.Context, q storage.RegisterPeriodTurnoverQuery) ([]storage.RegisterPeriodTurnoverRow, error) {
	return e.listRegisterPeriodTurnoverOn(ctx, e.db, q)
}

func (e *Engine) listRegisterPeriodTurnoverOn(ctx context.Context, conn execQuerier, q storage.RegisterPeriodTurnoverQuery) ([]storage.RegisterPeriodTurnoverRow, error) {
	return steady(e, func(c *totalsConfig) ([]storage.RegisterPeriodTurnoverRow, error) {
		return e.listRegisterPeriodTurnoverWith(ctx, conn, c, q)
	})
}

func (e *Engine) listRegisterPeriodTurnoverWith(ctx context.Context, conn execQuerier, conf *totalsConfig, q storage.RegisterPeriodTurnoverQuery) ([]storage.RegisterPeriodTurnoverRow, error) {
	if len(q.Resources) == 0 {
		return nil, fmt.Errorf("sqlite: ListRegisterPeriodTurnover: Resources bo'sh")
	}
	if q.Limit < 0 || q.Offset < 0 {
		return nil, fmt.Errorf("sqlite: ListRegisterPeriodTurnover: Limit/Offset manfiy bo'lishi mumkin emas")
	}
	if q.From != nil && q.To != nil && q.To.Before(*q.From) {
		return nil, fmt.Errorf("sqlite: ListRegisterPeriodTurnover: To From'dan oldin")
	}
	if (q.WithBalances || q.FillGaps) && q.Period == storage.PeriodRecorder {
		return nil, fmt.Errorf("sqlite: ListRegisterPeriodTurnover: hujjat darajasida qoldiq/to'ldirish qo'llanmaydi")
	}
	pk, err := periodKeySQL(q.Period)
	if err != nil {
		return nil, err
	}
	table := RegisterTable(q.Register)
	cols, err := e.tableColumns(ctx, conn, table)
	if err != nil {
		return nil, err
	}
	dimCols := make([]string, len(q.Dimensions))
	dimKinds := make([]column, len(q.Dimensions))
	for i, n := range q.Dimensions {
		col, err := lookupColumn(cols, table, n)
		if err != nil {
			return nil, err
		}
		dimCols[i], dimKinds[i] = sqliteColumnName(n), col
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

	var filterConds []string
	var filterArgs []any
	filterNames := make([]string, 0, len(q.Filter))
	for n := range q.Filter {
		filterNames = append(filterNames, n)
	}
	sort.Strings(filterNames)
	for _, n := range filterNames {
		col, err := lookupColumn(cols, table, n)
		if err != nil {
			return nil, err
		}
		v, err := toDBValue(col, q.Filter[n])
		if err != nil {
			return nil, fmt.Errorf("sqlite: ListRegisterPeriodTurnover: %s.%s: %w", table, n, err)
		}
		filterConds = append(filterConds, sqliteColumnName(n)+" = ?")
		filterArgs = append(filterArgs, v)
	}
	if len(q.Where) > 0 {
		sql, sargs, err := buildWhere(table, cols, q.Where)
		if err != nil {
			return nil, err
		}
		filterConds, filterArgs = append(filterConds, sql), append(filterArgs, sargs...)
	}

	var query string
	var args []any
	stride := 3
	recorder := q.Period == storage.PeriodRecorder
	if q.WithBalances {
		stride = 5
		query, args = conf.periodBalancesSQL(q, pk, dimCols, res, scalars, filterConds, filterArgs)
	} else {
		var conds []string
		if q.From != nil {
			conds = append(conds, colPeriod+" >= ?")
			args = append(args, formatTime(*q.From))
		}
		if q.To != nil {
			conds = append(conds, colPeriod+" <= ?")
			args = append(args, formatTime(*q.To))
		}
		conds = append(conds, filterConds...)
		args = append(args, filterArgs...)

		sel := []string{pk + " AS pk"}
		group := []string{"pk"}
		if recorder {
			sel = append(sel, colRecorderType+" AS rt")
			group = append(group, "rt")
		}
		sel = append(sel, dimCols...)
		group = append(group, dimCols...)
		var nonZero []string
		for i, c := range res {
			rc := fmt.Sprintf("SUM(CASE WHEN %s = 'receipt' THEN %s ELSE 0 END)", colMovementKind, scalars[i])
			ex := fmt.Sprintf("SUM(CASE WHEN %s = 'expense' THEN %s ELSE 0 END)", colMovementKind, scalars[i])
			sel = append(sel, rc+" AS rc_"+c, ex+" AS ex_"+c,
				fmt.Sprintf("SUM(CASE WHEN %s = 'receipt' THEN %s ELSE -(%s) END) AS to_%s", colMovementKind, scalars[i], scalars[i], c))
			nonZero = append(nonZero, rc+" <> 0", ex+" <> 0")
		}
		query = fmt.Sprintf("SELECT %s FROM %s", strings.Join(sel, ", "), table)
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
		if !q.FillGaps {
			query += sqliteLimit(q.Limit, q.Offset)
		}
	}

	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translateError(err)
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
		str := func(v any) string {
			if b, ok := v.([]byte); ok {
				return string(b)
			}
			return fmt.Sprintf("%v", v)
		}
		row := storage.RegisterPeriodTurnoverRow{
			Period:  str(raw[0]),
			Dims:    make(map[string]any, len(dimCols)),
			Receipt: map[string]string{}, Expense: map[string]string{}, Turnover: map[string]string{},
		}
		if q.WithBalances {
			row.Opening, row.Closing = map[string]string{}, map[string]string{}
		}
		if recorder {
			row.RecorderType = str(raw[1])
		}
		for i, n := range q.Dimensions {
			v, err := fromDBValue(dimKinds[i], raw[head+i])
			if err != nil {
				return nil, fmt.Errorf("sqlite: ListRegisterPeriodTurnover: %s.%s: %w", table, n, err)
			}
			row.Dims[n] = v
		}
		base := head + len(dimCols)
		targets := []map[string]string{row.Receipt, row.Expense, row.Turnover, row.Opening, row.Closing}
		for i, r := range q.Resources {
			for j := 0; j < stride; j++ {
				d, _, err := scaledDecimal(raw[base+i*stride+j], resKinds[i])
				if err != nil {
					return nil, fmt.Errorf("sqlite: ListRegisterPeriodTurnover: %s.%s: %w", table, r, err)
				}
				targets[j][r] = formatDecimal(d, resKinds[i])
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

// sqliteLimit — LIMIT/OFFSET bo'lagi (SQLite'da OFFSET faqat LIMIT bilan; LIMIT -1 — cheklovsiz).
func sqliteLimit(limit, offset int) string {
	switch {
	case limit > 0 && offset > 0:
		return fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)
	case limit > 0:
		return fmt.Sprintf(" LIMIT %d", limit)
	case offset > 0:
		return fmt.Sprintf(" LIMIT -1 OFFSET %d", offset)
	}
	return ""
}

// periodBalancesSQL — postgres tengdoshi (qarang postgres/period_turnover.go): jamlanma oldingi
// oylar + oy dumi (yoki From'dan oldingi barcha harakatlar) davr kaliti ” bilan, [From, To]
// harakatlari davr kaliti bilan; GROUP BY (davr, o'lchovlar); boshlang'ich qoldiq — oldingi
// qatorlar yig'indisi (SUM OVER, SQLite 3.25+). "?" belgilari SQL matni tartibida to'ldiriladi.
func (conf *totalsConfig) periodBalancesSQL(q storage.RegisterPeriodTurnoverQuery, pk string, dimCols, res, scalars, filterConds []string, filterArgs []any) (string, []any) {
	table := RegisterTable(q.Register)
	tt := conf.readTotals(table)
	var args []any
	branch := func(from, colsSQL string, extra []string, extraArgs []any) string {
		all := append(append([]string{}, extra...), filterConds...)
		args = append(args, extraArgs...)
		args = append(args, filterArgs...)
		w := ""
		if len(all) > 0 {
			w = " WHERE " + strings.Join(all, " AND ")
		}
		return fmt.Sprintf("SELECT %s FROM %s%s", colsSQL, from, w)
	}
	cols := func(pkExpr string, nExpr, pExpr, rExpr func(i int) string) string {
		out := []string{pkExpr + " AS pk"}
		out = append(out, dimCols...)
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

	var branches []string
	sentinel := "''"
	if q.From != nil {
		if tt != nil {
			branches = append(branches,
				branch(tt.totalsTable, cols(sentinel, plain, zero, zero), []string{totalsMonthCol + " < ?"}, []any{storage.TotalsMonthKey(*q.From)}),
				branch(table, cols(sentinel, signed, zero, zero),
					[]string{colPeriod + " >= ?", colPeriod + " < ?"},
					[]any{formatTime(storage.TotalsMonthStart(*q.From)), formatTime(*q.From)}),
			)
		} else {
			branches = append(branches,
				branch(table, cols(sentinel, signed, zero, zero), []string{colPeriod + " < ?"}, []any{formatTime(*q.From)}))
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
	branches = append(branches, branch(table, cols(pk, zero, kindOnly("receipt"), kindOnly("expense")), turnExtra, turnArgs))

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
	if !q.FillGaps {
		query += sqliteLimit(q.Limit, q.Offset)
	}
	return query, args
}
