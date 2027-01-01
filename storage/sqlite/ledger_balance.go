package sqlite

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// BatchGetLedgerBalances — postgres tengdoshi bilan bir xil shakl va natija
// formati. Manba — provodka "yarimlari" (halvesSQL): jamlanma yoqilgan bo'lsa
// AsOf oyidan oldingi oylar jamlanmadan, oy "dumi" provodkalardan
// (ListLedgerTurnover bilan BIR generator). Yig'indi aniq butun son; Net =
// Debet − Kredit. Yig'indisi nol bo'lgan tomon "0" ko'rinishida (postgres bilan
// bir xil: bir tomonda provodka bo'lmasa o'sha tomon "0").
func (e *Engine) BatchGetLedgerBalances(ctx context.Context, lq storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	return e.batchGetLedgerBalances(ctx, e.db, lq)
}

// BatchGetLedgerBalances — storage.Tx: Engine'dagi bilan bir xil SQL, USHBU tranzaksiya ichida.
func (t *sqliteTx) BatchGetLedgerBalances(ctx context.Context, lq storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	return t.e.batchGetLedgerBalances(ctx, t.tx, lq)
}

func (e *Engine) batchGetLedgerBalances(ctx context.Context, x execQuerier, lq storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	return steady(e, func(c *totalsConfig) (map[string]storage.LedgerBalance, error) {
		return e.batchGetLedgerBalancesWith(ctx, x, c, lq)
	})
}

func (e *Engine) batchGetLedgerBalancesWith(ctx context.Context, x execQuerier, conf *totalsConfig, lq storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	if len(lq.Accounts) == 0 {
		return map[string]storage.LedgerBalance{}, nil
	}
	if len(lq.Resources) == 0 {
		return nil, fmt.Errorf("sqlite: BatchGetLedgerBalances: Resources bo'sh")
	}
	table := LedgerTable(lq.Ledger)
	cols, err := e.tableColumns(ctx, x, table)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(lq.Resources))
	kinds := make([]column, len(lq.Resources))
	scalars := make([]string, len(lq.Resources))
	for i, r := range lq.Resources {
		col, err := lookupColumn(cols, table, r)
		if err != nil {
			return nil, err
		}
		n := sqliteColumnName(r)
		expr, err := scalarExpr(table, n, col)
		if err != nil {
			return nil, err
		}
		names[i], kinds[i], scalars[i] = n, col, expr
	}

	lt := conf.readLedger(table)
	var cut *time.Time
	where := ""
	var tailArgs []any
	if lq.AsOf != nil {
		cut = lq.AsOf
		where = " WHERE " + colPeriod + " <= ?"
		tailArgs = append(tailArgs, formatTime(*lq.AsOf))
	}
	halves, args, err := lt.halvesSQL(table, names, scalars, cut, lq.Accounts)
	if err != nil {
		return nil, err
	}
	args = append(args, tailArgs...)

	sel := make([]string, 0, len(names)*2)
	for _, n := range names {
		sel = append(sel, fmt.Sprintf("SUM(d_%s)", n), fmt.Sprintf("SUM(c_%s)", n))
	}
	query := fmt.Sprintf("SELECT account, %s FROM (%s) h%s GROUP BY account", strings.Join(sel, ", "), halves, where)
	rows, err := x.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()

	out := make(map[string]storage.LedgerBalance, len(lq.Accounts))
	for rows.Next() {
		raw := make([]any, 1+len(names)*2)
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		account, _ := fromDBValue(column{kind: kindText}, raw[0])
		accountStr, _ := account.(string)
		debit := make(map[string]string, len(names))
		credit := make(map[string]string, len(names))
		net := make(map[string]string, len(names))
		for i, r := range lq.Resources {
			d, _, err := scaledDecimal(raw[1+i*2], kinds[i])
			if err != nil {
				return nil, fmt.Errorf("sqlite: BatchGetLedgerBalances: %s.%s: %w", table, r, err)
			}
			c, _, err := scaledDecimal(raw[2+i*2], kinds[i])
			if err != nil {
				return nil, fmt.Errorf("sqlite: BatchGetLedgerBalances: %s.%s: %w", table, r, err)
			}
			debit[r], credit[r] = "0", "0"
			if !d.IsZero() {
				debit[r] = formatDecimal(d, kinds[i])
			}
			if !c.IsZero() {
				credit[r] = formatDecimal(c, kinds[i])
			}
			net[r] = formatDecimal(d.Sub(c), kinds[i])
		}
		out[accountStr] = storage.LedgerBalance{Debit: debit, Credit: credit, Net: net}
	}
	return out, translateError(rows.Err())
}
