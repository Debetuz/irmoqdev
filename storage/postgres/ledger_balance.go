package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/Debetuz/irmoqdev/storage"
)

func (e *Engine) BatchGetLedgerBalances(ctx context.Context, q storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	return e.batchGetLedgerBalancesOn(ctx, e.db, q)
}

func (e *Engine) batchGetLedgerBalancesOn(ctx context.Context, conn querier, q storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	return steady(e, func(c *totalsConfig) (map[string]storage.LedgerBalance, error) {
		return batchGetLedgerBalances(ctx, conn, c.readLedger(LedgerTable(q.Ledger)), q)
	})
}

// batchGetLedgerBalances — BatchGetBalances'ning ledger (AccountingRegister)
// tengdoshi. Ledger jadvali ASIMMETRIK (bitta qator debit_account VA
// credit_account'ga BIR VAQTDA tegishli) bo'lgani uchun manba — provodka
// "yarimlari" (halvesSQL): debet yarim va kredit yarim; jamlanma yoqilgan
// bo'lsa AsOf oyidan oldingi oylar jamlanmadan, oy "dumi" provodkalardan
// (ListLedgerTurnover bilan BIR generator). Net (Debet − Kredit) SQL NUMERIC
// ayirish orqali — Go darajasida EMAS (storage.LedgerBalance doc-izohi).
func batchGetLedgerBalances(ctx context.Context, q querier, lt *pgLedgerTotals, lq storage.LedgerBalanceQuery) (map[string]storage.LedgerBalance, error) {
	if len(lq.Accounts) == 0 {
		return map[string]storage.LedgerBalance{}, nil
	}
	if len(lq.Resources) == 0 {
		return nil, fmt.Errorf("postgres: BatchGetLedgerBalances: Resources bo'sh")
	}

	res := make([]string, len(lq.Resources))
	for i, r := range lq.Resources {
		res[i] = pgColumnName(r)
	}

	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	// $1 — hisoblar ro'yxati, UUID[] sifatida ANIQ cast qilingan: pq.Array
	// parametr turini serverga bermaydi, cast bo'lmasa PostgreSQL text[] deb
	// tushunib, UUID ustuni bilan mos kelmay xato beradi.
	acct := arg(pq.Array(lq.Accounts)) + "::uuid[]"

	var cut *time.Time
	where := ""
	if lq.AsOf != nil {
		t := lq.AsOf.Round(time.Microsecond) // timestamptz aniqligi (oy kaliti shundan)
		cut = &t
		where = " WHERE " + colPeriod + " <= " + arg(t)
	}
	halves := lt.halvesSQL(LedgerTable(lq.Ledger), res, cut, acct, arg)

	cols := make([]string, 0, len(res)*3)
	for _, c := range res {
		cols = append(cols,
			fmt.Sprintf("COALESCE(SUM(d_%s), 0) AS d_%s", c, c),
			fmt.Sprintf("COALESCE(SUM(c_%s), 0) AS c_%s", c, c),
			fmt.Sprintf("COALESCE(SUM(d_%s), 0) - COALESCE(SUM(c_%s), 0) AS n_%s", c, c, c),
		)
	}
	query := fmt.Sprintf("SELECT account, %s FROM (%s) h%s GROUP BY account", strings.Join(cols, ", "), halves, where)

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()

	out := make(map[string]storage.LedgerBalance, len(lq.Accounts))
	for rows.Next() {
		raw := make([]any, 1+len(res)*3)
		ptrs := make([]any, len(raw))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, translateError(err)
		}
		account := fmt.Sprintf("%v", normalizeScanned(raw[0]))
		debit := make(map[string]string, len(res))
		credit := make(map[string]string, len(res))
		net := make(map[string]string, len(res))
		for i, r := range lq.Resources {
			base := 1 + i*3
			debit[r] = fmt.Sprintf("%v", normalizeScanned(raw[base]))
			credit[r] = fmt.Sprintf("%v", normalizeScanned(raw[base+1]))
			net[r] = fmt.Sprintf("%v", normalizeScanned(raw[base+2]))
		}
		out[account] = storage.LedgerBalance{Debit: debit, Credit: credit, Net: net}
	}
	return out, translateError(rows.Err())
}
