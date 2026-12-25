package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// totalsBatchRows — bitta INSERT'dagi qatorlar soni (parametrlar chegarasi 65535
// ichida qolish uchun: qator x ustunlar).
const totalsBatchRows = 500

// upsertTotalsBatches — jamlanma deltalarini bo'laklab yozadi: har bo'lak uchun BITTA
// `INSERT ... VALUES (...),(...) ON CONFLICT (pk) DO UPDATE SET c = t.c + EXCLUDED.c`
// (qatorma-qator so'rov o'rniga — Post'da tarmoq round-trip'lari kamayadi; benchmark:
// docs/bench). rows — cols tartibidagi qiymatlar, cols'ning birinchi len(pk) tasi —
// PRIMARY KEY (dims/hisob, subconto, oy), qolganlari qo'shiladigan ustunlar (oxirgisi —
// mov_count). casts — ustun -> "::tur" (masalan subconto uchun "::jsonb"). neg[i] — i-qator
// deltasi manfiy sonli (mov_count kamaydi): bo'lakdan keyin mov_count = 0 bo'lgan shunday
// qatorlar bitta DELETE bilan o'chiriladi (kalit "yo'q" bo'ladi).
//
// Bir chaqiruvda pk'lar takrorlanmasligi kerak (MovementDeltas/LedgerDeltas kalit bo'yicha
// birlashtiradi): aks holda PostgreSQL "ON CONFLICT DO UPDATE command cannot affect row a
// second time" beradi.
func upsertTotalsBatches(ctx context.Context, conn execQuerier, table string, cols []string, pkLen int, casts map[string]string, rows [][]any, neg []bool) error {
	if len(rows) == 0 {
		return nil
	}
	sets := make([]string, 0, len(cols)-pkLen)
	for _, c := range cols[pkLen:] {
		sets = append(sets, fmt.Sprintf("%s = %s.%s + EXCLUDED.%s", c, table, c, c))
	}
	pk := cols[:pkLen]
	for start := 0; start < len(rows); start += totalsBatchRows {
		end := start + totalsBatchRows
		if end > len(rows) {
			end = len(rows)
		}
		var args []any
		values := make([]string, 0, end-start)
		for _, r := range rows[start:end] {
			ph := make([]string, len(r))
			for i, v := range r {
				args = append(args, v)
				ph[i] = fmt.Sprintf("$%d%s", len(args), casts[cols[i]])
			}
			values = append(values, "("+strings.Join(ph, ", ")+")")
		}
		q := fmt.Sprintf("INSERT INTO %s (%s) VALUES %s ON CONFLICT (%s) DO UPDATE SET %s",
			table, strings.Join(cols, ", "), strings.Join(values, ", "), strings.Join(pk, ", "), strings.Join(sets, ", "))
		if _, err := conn.ExecContext(ctx, q, args...); err != nil {
			return translateError(err)
		}

		var dargs []any
		var dvals, conds []string
		for i := start; i < end; i++ {
			if !neg[i] {
				continue
			}
			if hasNil(rows[i][:pkLen]) { // böş ixtiyoriy ölçov: IN NULL'ni topmaydi
				eq := make([]string, pkLen)
				for j := range eq {
					eq[j] = dimEq(cols[j], rows[i][j], &dargs)
				}
				conds = append(conds, "("+strings.Join(eq, " AND ")+")")
				continue
			}
			ph := make([]string, pkLen)
			for j := 0; j < pkLen; j++ {
				dargs = append(dargs, rows[i][j])
				ph[j] = fmt.Sprintf("$%d%s", len(dargs), casts[cols[j]])
			}
			dvals = append(dvals, "("+strings.Join(ph, ", ")+")")
		}
		if len(dvals) > 0 {
			conds = append(conds, fmt.Sprintf("(%s) IN (%s)", strings.Join(pk, ", "), strings.Join(dvals, ", ")))
		}
		if len(conds) > 0 {
			dq := fmt.Sprintf("DELETE FROM %s WHERE %s = 0 AND (%s)", table, storage.TotalsCountCol, strings.Join(conds, " OR "))
			if _, err := conn.ExecContext(ctx, dq, dargs...); err != nil {
				return translateError(err)
			}
		}
	}
	return nil
}

func hasNil(vs []any) bool {
	for _, v := range vs {
		if v == nil {
			return true
		}
	}
	return false
}

// apply — registr deltalarini jamlanmaga qo'shadi (aniq NUMERIC arifmetikasi, parallel
// yozuvchilar uchun xavfsiz).
func (tt *pgTotals) apply(ctx context.Context, conn execQuerier, deltas []storage.TotalsDelta) error {
	cols := append(append(append([]string{}, tt.dimCols...), totalsMonthCol), tt.resCols...)
	cols = append(cols, storage.TotalsCountCol)
	rows := make([][]any, len(deltas))
	neg := make([]bool, len(deltas))
	for k, d := range deltas {
		r := make([]any, 0, len(cols))
		r = append(r, d.Dims...)
		r = append(r, d.Month)
		for i, res := range tt.spec.Resources {
			r = append(r, storage.FormatTotalsValue(res, d.Res[i]))
		}
		r = append(r, d.Count)
		rows[k], neg[k] = r, d.Count < 0
	}
	return upsertTotalsBatches(ctx, conn, tt.totalsTable, cols, len(tt.dimCols)+1, nil, rows, neg)
}

// apply — ledger deltalarini jamlanmaga qo'shadi (INSERT ... ON CONFLICT DO UPDATE, bo'laklab).
func (lt *pgLedgerTotals) apply(ctx context.Context, conn execQuerier, deltas []storage.LedgerTotalsDelta) error {
	cols := lt.columns()
	rows := make([][]any, len(deltas))
	neg := make([]bool, len(deltas))
	for k, d := range deltas {
		r := []any{d.Account, d.Subconto, d.Month}
		for i, res := range lt.spec.Resources {
			r = append(r, storage.FormatTotalsValue(res, d.Dt[i]))
		}
		for i, res := range lt.spec.Resources {
			r = append(r, storage.FormatTotalsValue(res, d.Ct[i]))
		}
		r = append(r, d.Count)
		rows[k], neg[k] = r, d.Count < 0
	}
	return upsertTotalsBatches(ctx, conn, lt.totalsTable, cols, 3, map[string]string{ltSubcontoCol: "::jsonb"}, rows, neg)
}
