package sqlite

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// B-F7: SQLite yiğindini int64'da hisoblaydi (şkala 2 da çegara 92 233 720 368 547 758.07). Undan katta qoldiqda javob
// yo aniq son, yo storage.ValueError; avval jamlanma yöli jim 92233720368547758.07 qaytarardi.
func TestSQLite_BigBalance_ExactOrError(t *testing.T) {
	// Bitta oyning özi siğmaydi: jamlanmada 19 xonali bitta qator.
	t.Run("bitta oy", func(t *testing.T) { bigBalance(t, 12, 0) })
	// Har oy alohida siğadi, yiğindi siğmaydi.
	t.Run("ikki oy", func(t *testing.T) { bigBalance(t, 10, 2) })
}

// bigBalance - iyunda va iyulda berilgan sondagi 9 000 000 000 000 000.00 lik kirim (har oy bitta hujjat).
func bigBalance(t *testing.T, inJune, inJuly int) {
	a, b := totalsEngines(t)
	ctx := context.Background()
	wh, item := seedWarehouseAndItem(t, ctx, a)
	recv, income := newUUID(), newUUID()
	for _, r := range []storage.Record{
		{Table: ChartTable("Main"), ID: recv, Fields: map[string]any{"name": "acc_recv", "code": "62", "title": "Debitorlar", "is_group": false, "is_active": true, "parent_id": nil}},
		{Table: ChartTable("Main"), ID: income, Fields: map[string]any{"name": "acc_income", "code": "90", "title": "Daromad", "is_group": false, "is_active": true, "parent_id": nil}},
	} {
		if err := a.Insert(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	insert := func(table string, recs []storage.Record) {
		t.Helper()
		tx, err := a.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.BulkInsert(ctx, table, recs); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	const one = "9000000000000000.00"
	june, july := utc(2026, 6, 10, 0, 0, 0, 0), utc(2026, 7, 10, 0, 0, 0, 0)
	write := func(at time.Time, n int) {
		t.Helper()
		var moves, entries []storage.Record
		doc := newUUID()
		for i := 0; i < n; i++ {
			moves = append(moves, stockRow(doc, int64(i), at, wh, item, "1.000", one))
			entries = append(entries, storage.Record{Table: LedgerTable("JournalEntry"), ID: newUUID(), Fields: map[string]any{
				"recorder_id": doc, "recorder_type": "Expense", "line_no": int64(i), "period": at,
				"debit_account": recv, "credit_account": income, "subconto_dt": `{}`, "subconto_ct": `{}`, "amount": one,
			}})
		}
		insert(RegisterTable("Stock"), moves)
		insert(LedgerTable("JournalEntry"), entries)
	}

	dims := []string{"warehouse", "product"}
	res := []string{"amount"}
	type read struct {
		name string
		get  func(e *Engine, from, to time.Time) (string, error) // to dagi qoldiq
	}
	reads := []read{
		{"ListBalances", func(e *Engine, _, _ time.Time) (string, error) {
			rows, err := e.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: dims, Resources: res})
			if err != nil || len(rows) != 1 {
				return fmt.Sprint(rows), err
			}
			return rows[0].Resources["amount"], nil
		}},
		{"ListBalances/AsOf", func(e *Engine, _, to time.Time) (string, error) {
			rows, err := e.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: dims, Resources: res, AsOf: &to})
			if err != nil || len(rows) != 1 {
				return fmt.Sprint(rows), err
			}
			return rows[0].Resources["amount"], nil
		}},
		{"BatchGetBalances", func(e *Engine, _, _ time.Time) (string, error) {
			m, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: res,
				Keys: []storage.BalanceKey{{Dims: map[string]any{"warehouse": wh, "product": item}}}})
			if err != nil || len(m) != 1 {
				return fmt.Sprint(m), err
			}
			for _, v := range m {
				return v.Resources["amount"], nil
			}
			return "", nil
		}},
		{"ListRegisterTurnover", func(e *Engine, from, to time.Time) (string, error) {
			rows, err := e.ListRegisterTurnover(ctx, storage.RegisterTurnoverQuery{Register: "Stock", Dimensions: dims, Resources: res, From: &from, To: &to})
			if err != nil || len(rows) != 1 {
				return fmt.Sprint(rows), err
			}
			return rows[0].Closing["amount"], nil
		}},
		{"ListRegisterPeriodTurnover", func(e *Engine, from, to time.Time) (string, error) {
			rows, err := e.ListRegisterPeriodTurnover(ctx, storage.RegisterPeriodTurnoverQuery{Register: "Stock", Dimensions: dims, Resources: res,
				Period: storage.PeriodMonth, From: &from, To: &to, WithBalances: true, FillGaps: true})
			if err != nil || len(rows) == 0 {
				return fmt.Sprint(rows), err
			}
			return rows[len(rows)-1].Closing["amount"], nil
		}},
		{"ListLedgerTurnover", func(e *Engine, from, to time.Time) (string, error) {
			rows, err := e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{Ledger: "JournalEntry", Resources: res, Accounts: []string{recv}, From: &from, To: &to})
			if err != nil || len(rows) != 1 {
				return fmt.Sprint(rows), err
			}
			return rows[0].Closing["amount"], nil
		}},
		{"BatchGetLedgerBalances", func(e *Engine, _, _ time.Time) (string, error) {
			m, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "JournalEntry", Resources: res, Accounts: []string{recv}})
			return m[recv].Net["amount"], err
		}},
	}
	check := func(stage string, from, to time.Time, want string, mustFit bool) {
		t.Helper()
		for path, e := range map[string]*Engine{"jamlanma": a, "harakatlar": b} {
			for _, r := range reads {
				got, err := r.get(e, from, to)
				var ve *storage.ValueError
				switch {
				case err == nil && got != want:
					t.Errorf("%s/%s/%s: %s, kutilgan %s", stage, path, r.name, got, want)
				case err != nil && (mustFit || !errors.As(err, &ve)):
					t.Errorf("%s/%s/%s: %v", stage, path, r.name, err)
				}
			}
		}
	}
	day := 24 * time.Hour
	// 10 ta = 9.0 x 10^16 (siğadi), 12 ta = 1.08 x 10^17 (siğmaydi).
	const total = "108000000000000000.00"
	write(june, inJune)
	if inJuly > 0 {
		check("siğadi", june.Add(-day), june.Add(day), "90000000000000000.00", true)
		write(july, inJuly)
	}
	check("harakat davr içida", june.Add(-day), july.Add(day), total, false)
	check("oldingi oylar", july.Add(30*day), july.Add(40*day), total, false) // hammasi oldingi oylar jamlanmasidan
	if mm, err := a.CheckTotals(ctx); err != nil || len(mm) != 0 {
		t.Errorf("CheckTotals: %+v err=%v", mm, err)
	}
}
