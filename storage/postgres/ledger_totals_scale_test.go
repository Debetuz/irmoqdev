package postgres

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// Buxgalteriya jamlanmasi, shkaladan ortiq kasrli summalar (2026-12-19): debet
// tomonda subconto har xil (uch qator), kredit tomonda bitta jamlanma qatori —
// ikkala tomon ham provodkalar yig'indisiga teng, Unpost'dan keyin ham.
// Stsenariy SQLite testi bilan bir xil (storage/sqlite/ledger_totals_scale_test.go).

func TestIntegration_LedgerTotals_OverScaleValues(t *testing.T) {
	a, b := totalsEngines(t)
	ctx := context.Background()
	recv, income := newUUID(), newUUID()
	for _, r := range []storage.Record{
		{Table: ChartTable("Main"), ID: recv, Fields: map[string]any{"name": "acc_recv", "code": "62", "title": "Debitorlar", "is_group": false, "is_active": true, "parent_id": nil}},
		{Table: ChartTable("Main"), ID: income, Fields: map[string]any{"name": "acc_income", "code": "90", "title": "Daromad", "is_group": false, "is_active": true, "parent_id": nil}},
	} {
		if err := a.Insert(ctx, r); err != nil {
			t.Fatalf("hisob: %v", err)
		}
	}
	table := LedgerTable("JournalEntry")
	at := utc(2026, 9, 10, 8, 0, 0, 0)
	doc1, doc2 := newUUID(), newUUID()
	entry := func(doc string, line int64, cp, amount string) storage.Record {
		return storage.Record{Table: table, ID: newUUID(), Fields: map[string]any{
			"recorder_id": doc, "recorder_type": "Expense", "line_no": line, "period": at,
			"debit_account": recv, "credit_account": income,
			"subconto_dt": `{"Counterparties":"` + cp + `"}`, "subconto_ct": `{}`, "amount": amount,
		}}
	}
	write := func(recs ...storage.Record) {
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
	rd := decimal.RequireFromString
	// expect — ikkala yo'lda ham 62 debet aylanmasi == 90 kredit aylanmasi == want.
	expect := func(stage, want string) {
		t.Helper()
		q := storage.LedgerBalanceQuery{Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{recv, income}}
		for path, e := range map[string]*Engine{"jamlanma": a, "provodkalar": b} {
			got, err := e.BatchGetLedgerBalances(ctx, q)
			if err != nil {
				t.Fatalf("%s/%s: %v", stage, path, err)
			}
			dt, ct := got[recv].Debit["amount"], got[income].Credit["amount"]
			if dt == "" || ct == "" || !rd(dt).Equal(rd(want)) || !rd(ct).Equal(rd(want)) {
				t.Errorf("%s/%s: 62 debet %q, 90 kredit %q, kutilgan %s", stage, path, dt, ct, want)
			}
		}
		if mm, err := a.CheckTotals(ctx); err != nil || len(mm) != 0 {
			t.Errorf("%s: CheckTotals: %+v err=%v", stage, mm, err)
		}
	}

	// Uch provodka 3.33333 dan: har biri 3.33 bo'lib saqlanadi.
	write(entry(doc1, 1, "A", "3.33333"), entry(doc1, 2, "B", "3.33333"), entry(doc1, 3, "C", "3.33333"))
	expect("uch provodka", "9.99")

	// Yana bitta provodka 0.005: 0.01 bo'lib saqlanadi.
	write(entry(doc2, 1, "A", "0.005"))
	expect("yana 0.005", "10.00")

	// Unpost: ikkinchi hujjat provodkasi o'chiriladi — aylanma aynan avvalgi holatga qaytadi.
	tx, err := a.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.DeleteWhere(ctx, table, []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: doc2}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	expect("Unpost'dan keyin", "9.99")
}
