package sqlite

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Buxgalteriya jamlanmasida ham: butun sonli aylanma int64'dan oşsa yozuv rad etiladi, jamlanma avvalgiça qoladi.
// Qoldiq registri - posting.TestTotals_IntegerOverflow.
func TestSQLite_LedgerTotals_IntegerOverflow(t *testing.T) {
	ctx := context.Background()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"charts_of_accounts/main.yaml":      {Data: []byte("kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: acc_10, code: \"10\", title: Tovar}\n")},
		"accounting_registers/journal.yaml": {Data: []byte("kind: accounting_register\nname: Journal\nchart: Main\nresources:\n  - {name: pieces, type: int}\ntotals: {enabled: true}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	e := openMigTestEngine(t)
	ddl, err := GenerateDDL(reg)
	if err == nil {
		err = ApplyDDL(ctx, e.DB(), ddl.Statements())
	}
	if err == nil {
		err = e.ConfigureTotals(reg)
	}
	if err != nil {
		t.Fatal(err)
	}
	dt, ct := newUUID(), newUUID()
	for id, code := range map[string]string{dt: "10", ct: "60"} {
		if err := e.Insert(ctx, storage.Record{Table: ChartTable("Main"), ID: id, Fields: map[string]any{"name": "b" + code, "code": "9" + code, "title": code, "is_group": false, "is_active": true}}); err != nil {
			t.Fatal(err)
		}
	}
	const big = int64(9_000_000_000_000_000_000)
	write := func() error {
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := tx.BulkInsert(ctx, LedgerTable("Journal"), []storage.Record{{Table: LedgerTable("Journal"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": newUUID(), "recorder_type": "Doc", "line_no": int64(1), "period": utc(2026, 9, 10, 8, 0, 0, 0),
			"debit_account": dt, "credit_account": ct, "subconto_dt": `{}`, "subconto_ct": `{}`, "pieces": big}}}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if err := write(); err != nil {
		t.Fatal(err)
	}
	var ve *storage.ValueError
	if err := write(); !errors.As(err, &ve) {
		t.Errorf("sig'im xatosi kutilgan: %v", err)
	}
	got, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "Journal", Resources: []string{"pieces"}, Accounts: []string{dt, ct}})
	if err != nil || got[dt].Debit["pieces"] != "9000000000000000000" || got[ct].Credit["pieces"] != "9000000000000000000" {
		t.Errorf("aylanma: %+v, %v", got, err)
	}
	if mm, err := e.CheckTotals(ctx); err != nil || len(mm) != 0 {
		t.Errorf("CheckTotals: %+v err=%v", mm, err)
	}
}
