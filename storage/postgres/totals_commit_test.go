package postgres

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// Jamlanmani qurgan tranzaksiyaning COMMIT javobi yöqoldi: bazada jamlanma tölgan, server esa uni "qurilmagan" deb biladi va
// keyingi harakatlarning deltasini yozmaydi. Dastur qayta oçilganda jadval böş emasligiga qarab tayyor deb olinmasin.
func TestIntegration_TotalsRebuild_LostCommitReply(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		deliver bool // false - COMMIT serverga yetib bormagan
		between bool // hujjat server tranzaksiyani bekor qilgaç, xato qaytguniça ötadi: deltasi böş jamlanmaga tuşadi
	}{{"saqlandi, javobi yöqoldi", true, false}, {"yetib bormadi", false, false}, {"yetib bormadi, orada hujjat ötdi", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			direct := testDB(t)
			on, off := mustLoadIntegrationSchema(t), mustLoadIntegrationSchema(t)
			off.Registers["Stock"].Totals = false
			off.AccountingRegisters["JournalEntry"].Totals = false
			freshSchema(t, direct, on)
			p := &commitProxy{}
			e := NewEngine(p.open(t))
			e.ConfigureTotals(off)
			wh, item, cash, income := newUUID(), newUUID(), newUUID(), newUUID()
			for _, r := range []storage.Record{
				{Table: CatalogTable("Warehouses"), ID: wh, Fields: map[string]any{"code": "WH1", "title": "Ombor"}},
				{Table: CatalogTable("Items"), ID: item, Fields: map[string]any{"code": "P1", "title": "Mahsulot"}},
				{Table: ChartTable("Main"), ID: cash, Fields: map[string]any{"name": "acc_cash", "code": "50", "title": "Kassa", "is_group": false, "is_active": true, "parent_id": nil}},
				{Table: ChartTable("Main"), ID: income, Fields: map[string]any{"name": "acc_income", "code": "90", "title": "Daromad", "is_group": false, "is_active": true, "parent_id": nil}},
			} {
				if err := e.Insert(ctx, r); err != nil {
					t.Fatal(err)
				}
			}
			at := utc(2026, 9, 1, 0, 0, 0, 0)
			post := func(qty string) (doc string) {
				t.Helper()
				doc = newUUID()
				tx, err := e.BeginTx(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = tx.Rollback(ctx) }()
				for _, r := range []storage.Record{
					{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{"recorder_id": doc, "recorder_type": "GoodsReceipt", "line_no": int64(1), "period": at,
						"warehouse": wh, "product": item, "movement_kind": "receipt", "quantity": qty, "amount": qty}},
					{Table: LedgerTable("JournalEntry"), ID: newUUID(), Fields: map[string]any{"recorder_id": doc, "recorder_type": "Expense", "line_no": int64(1), "period": at,
						"debit_account": cash, "credit_account": income, "subconto_dt": `{}`, "subconto_ct": `{}`, "amount": qty}},
				} {
					if err := tx.BulkInsert(ctx, r.Table, []storage.Record{r}); err != nil {
						t.Fatal(err)
					}
				}
				if err := tx.Commit(ctx); err != nil {
					t.Fatal(err)
				}
				return doc
			}
			check := func(stage string, e *Engine, want string) {
				t.Helper()
				bal, err := e.ListBalances(ctx, storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"product"}, Resources: []string{"quantity"}})
				if err != nil || len(bal) != 1 || !decimal.RequireFromString(bal[0].Resources["quantity"]).Equal(decimal.RequireFromString(want)) {
					t.Errorf("%s: qoldiq %v %v, %s kutilgan", stage, bal, err, want)
				}
				led, err := e.BatchGetLedgerBalances(ctx, storage.LedgerBalanceQuery{Ledger: "JournalEntry", Resources: []string{"amount"}, Accounts: []string{cash}})
				if err != nil || !decimal.RequireFromString(led[cash].Debit["amount"]).Equal(decimal.RequireFromString(want)) {
					t.Errorf("%s: debet %+v %v, %s kutilgan", stage, led, err, want)
				}
			}
			old := post("100")
			e.ConfigureTotals(on)
			next := "20"
			if tc.between {
				next = "10"
				p.lost = func() { post("5") }
			}
			for i, rebuild := range []func() error{func() error { return e.RebuildTotals(ctx, "Stock") }, func() error { return e.RebuildLedgerTotals(ctx, "JournalEntry") }} {
				p.deliver.Store(tc.deliver)
				p.armed.Store(true)
				if err := rebuild(); err == nil || p.armed.Load() {
					t.Fatalf("test şarti bajarilmadi: COMMIT xatosi kutilgan, %v", err)
				}
				if tc.between { // keyingi oçiliş çala jamlanmani tayyor demasin
					again := NewEngine(direct)
					again.ConfigureTotals(on)
					if err := again.SyncTotals(ctx); err != nil {
						t.Fatal(err)
					}
					check("orada ötgan hujjatdan keyin oçildi", again, []string{"105", "110"}[i])
				}
			}
			post(next)
			check("aloqa tiklandi", e, "120")
			again := NewEngine(direct)
			again.ConfigureTotals(on)
			if err := again.SyncTotals(ctx); err != nil {
				t.Fatal(err)
			}
			check("qayta oçildi", again, "120")

			// Bekor qiliş ham şunday: eski server hali jamlanmasiz işlayapti.
			tx, err := e.BeginTx(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, table := range []string{RegisterTable("Stock"), LedgerTable("JournalEntry")} {
				if _, err := tx.DeleteWhere(ctx, table, []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: old}}); err != nil {
					t.Fatal(err)
				}
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			check("bekor qilindi", e, "20")
			again = NewEngine(direct)
			again.ConfigureTotals(on)
			if err := again.SyncTotals(ctx); err != nil {
				t.Fatal(err)
			}
			check("bekor qilingaç qayta oçildi", again, "20")
			if mm, err := again.CheckTotals(ctx); err != nil || len(mm) != 0 {
				t.Errorf("CheckTotals: %+v %v", mm, err)
			}
		})
	}
}
