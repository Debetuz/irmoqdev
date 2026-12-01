package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// Aylanma-saldo subconto kesimida (2026-09-19). Stsenariy Postgres testi bilan
// AYNAN bir xil (storage/postgres/turnover_test.go).

func decEq(t *testing.T, what, got, want string) {
	t.Helper()
	g, err := decimal.NewFromString(got)
	if err != nil {
		t.Errorf("%s: %q decimal emas: %v", what, got, err)
		return
	}
	if !g.Equal(decimal.RequireFromString(want)) {
		t.Errorf("%s = %s, kutilgan %s", what, got, want)
	}
}

func TestIntegration_ListLedgerTurnover(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()
	cash, recv, income := newUUID(), newUUID(), newUUID()
	for _, r := range []storage.Record{
		{Table: ChartTable("Main"), ID: cash, Fields: map[string]any{"name": "acc_cash", "code": "50", "title": "Kassa", "is_group": false, "is_active": true, "parent_id": nil}},
		{Table: ChartTable("Main"), ID: recv, Fields: map[string]any{"name": "acc_recv", "code": "62", "title": "Debitorlar", "is_group": false, "is_active": true, "parent_id": nil}},
		{Table: ChartTable("Main"), ID: income, Fields: map[string]any{"name": "acc_income", "code": "90", "title": "Daromad", "is_group": false, "is_active": true, "parent_id": nil}},
	} {
		if err := e.Insert(ctx, r); err != nil {
			t.Fatalf("hisob: %v", err)
		}
	}
	entry := func(day time.Time, dt, ct, subDt, subCt, amount string) storage.Record {
		return storage.Record{Table: LedgerTable("JournalEntry"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": newUUID(), "recorder_type": "Expense", "line_no": int64(1),
			"period": day, "debit_account": dt, "credit_account": ct,
			"subconto_dt": subDt, "subconto_ct": subCt, "amount": amount,
		}}
	}
	d := func(m time.Month, day int) time.Time { return time.Date(2026, m, day, 0, 0, 0, 0, time.UTC) }
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	if err := tx.BulkInsert(ctx, LedgerTable("JournalEntry"), []storage.Record{
		entry(d(1, 10), cash, recv, `{}`, `{"Counterparties":"A"}`, "100.00"),
		entry(d(1, 20), recv, income, `{"Counterparties":"A"}`, `{}`, "30.00"),
		entry(d(2, 5), recv, income, `{"Counterparties":"B"}`, `{}`, "70.50"),
		entry(d(2, 10), cash, recv, `{}`, `{"Counterparties":"B"}`, "20.00"),
		entry(d(1, 25), recv, income, `{"Counterparties":"C"}`, `{}`, "10.00"),
		entry(d(1, 26), cash, recv, `{}`, `{"Counterparties":"C"}`, "10.00"),
	}); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("BulkInsert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	from, to := d(2, 1), time.Date(2026, 2, 28, 23, 59, 59, 0, time.UTC)
	rows, err := e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{
		Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{recv},
		SubcontoBy: []string{"Counterparties"}, From: &from, To: &to,
	})
	if err != nil {
		t.Fatalf("ListLedgerTurnover: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("qatorlar soni = %d, kutilgan 3 (A, B, C): %+v", len(rows), rows)
	}
	want := []struct {
		sub                     string
		open, dt, ct, closeWant string
	}{
		{"A", "-70.00", "0", "0", "-70.00"},
		{"B", "0", "70.50", "20.00", "50.50"},
		{"C", "0", "0", "0", "0"},
	}
	for i, w := range want {
		r := rows[i]
		if r.Account != recv || r.Subconto["Counterparties"] != w.sub {
			t.Errorf("qator %d: account=%s subconto=%v, kutilgan %s/%s", i, r.Account, r.Subconto, recv, w.sub)
		}
		decEq(t, w.sub+".opening", r.Opening["amount"], w.open)
		decEq(t, w.sub+".debit", r.DebitTurnover["amount"], w.dt)
		decEq(t, w.sub+".credit", r.CreditTurnover["amount"], w.ct)
		decEq(t, w.sub+".closing", r.Closing["amount"], w.closeWant)
	}

	// HideZero: C (nol) yashiriladi.
	hidden, err := e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{
		Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{recv},
		SubcontoBy: []string{"Counterparties"}, From: &from, To: &to, HideZero: true,
	})
	if err != nil || len(hidden) != 2 {
		t.Fatalf("HideZero: %d qator, err=%v (kutilgan 2)", len(hidden), err)
	}

	// To dan keyingi harakatlar hisobga olinmaydi; From nil — ochilish 0.
	jan := time.Date(2026, 1, 31, 23, 59, 59, 0, time.UTC)
	rows, err = e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{
		Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{recv},
		SubcontoBy: []string{"Counterparties"}, To: &jan,
	})
	if err != nil || len(rows) != 2 { // A va C (B fevralda)
		t.Fatalf("To=yanvar: %d qator, err=%v (kutilgan 2: A, C)", len(rows), err)
	}
	decEq(t, "A.opening (From nil)", rows[0].Opening["amount"], "0")
	decEq(t, "A.debit", rows[0].DebitTurnover["amount"], "30.00")
	decEq(t, "A.credit", rows[0].CreditTurnover["amount"], "100.00")
	decEq(t, "A.closing", rows[0].Closing["amount"], "-70.00")

	// Subconto filtri.
	rows, err = e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{
		Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{recv},
		SubcontoBy: []string{"Counterparties"}, Subconto: map[string]string{"Counterparties": "B"},
	})
	if err != nil || len(rows) != 1 || rows[0].Subconto["Counterparties"] != "B" {
		t.Fatalf("filtr B: %+v err=%v", rows, err)
	}
	decEq(t, "B.closing (filtr)", rows[0].Closing["amount"], "50.50")

	// Subconto kesimisiz, hamma hisoblar: kassa, debitorlar, daromad.
	rows, err = e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{Ledger: "JournalEntry", Resources: []string{"amount"}})
	if err != nil || len(rows) != 3 {
		t.Fatalf("hisoblar kesimi: %d qator err=%v", len(rows), err)
	}
	byAcc := map[string]storage.LedgerTurnoverRow{}
	for _, r := range rows {
		byAcc[r.Account] = r
	}
	decEq(t, "cash.closing", byAcc[cash].Closing["amount"], "130.00") // 100 + 20 + 10 (debit)
	decEq(t, "recv.closing", byAcc[recv].Closing["amount"], "-19.50") // Dt 30+70.50+10 = 110.50, Kt 100+20+10 = 130
	decEq(t, "income.closing", byAcc[income].Closing["amount"], "-110.50")

	// Sahifalash: 1 ta qator, 1 ta o'tkazib.
	page, err := e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{
		Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{recv},
		SubcontoBy: []string{"Counterparties"}, Limit: 1, Offset: 1,
	})
	if err != nil || len(page) != 1 || page[0].Subconto["Counterparties"] != "B" {
		t.Fatalf("sahifa: %+v err=%v", page, err)
	}

	// Xavfsizlik: yaroqsiz subconto turi rad etiladi (SQL'ga yozilmaydi).
	if _, err := e.ListLedgerTurnover(ctx, storage.LedgerTurnoverQuery{
		Ledger: "JournalEntry", Resources: []string{"amount"}, SubcontoBy: []string{"x') OR 1=1 --"},
	}); err == nil {
		t.Error("yaroqsiz subconto turi rad etilishi kerak edi")
	}
}
