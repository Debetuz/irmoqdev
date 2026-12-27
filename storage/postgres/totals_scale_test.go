package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/storage"
)

// Shkaladan ortiq kasrli qiymatlar (2026-12-19): NUMERIC(p,s) qatorni shkalagacha
// yumaloqlab saqlaydi, jamlanma deltasi ham HAR QATOR bo'yicha shu qiymatdan
// hisoblanadi — jamlanma yo'li == harakatlar yo'li, Unpost'dan keyin ham.
// Stsenariy SQLite testi bilan bir xil (storage/sqlite/totals_scale_test.go).

func TestIntegration_Totals_OverScaleValues(t *testing.T) {
	a, b := totalsEngines(t)
	ctx := context.Background()
	wh, p1, p2 := newUUID(), newUUID(), newUUID()
	seedCatalogRow(t, ctx, a, "Warehouses", wh, map[string]any{"code": "WH1", "title": "Ombor"})
	seedCatalogRow(t, ctx, a, "Items", p1, map[string]any{"code": "P1", "title": "Birinchi"})
	seedCatalogRow(t, ctx, a, "Items", p2, map[string]any{"code": "P2", "title": "Ikkinchi"})

	table := RegisterTable("Stock")
	at, later := utc(2026, 9, 10, 8, 0, 0, 0), utc(2026, 10, 15, 0, 0, 0, 0)
	docA, docB, docC := newUUID(), newUUID(), newUUID()
	row := func(doc string, line int64, product, kind, qty, amount string) storage.Record {
		return storage.Record{Table: table, ID: newUUID(), Fields: map[string]any{
			"recorder_id": doc, "recorder_type": "GoodsReceipt", "line_no": line, "period": at,
			"warehouse": wh, "product": product, "movement_kind": kind, "quantity": qty, "amount": amount,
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
	// expect — ikkala yo'l (jamlanma va harakatlar) kutilgan qoldiqni beradi: {quantity, amount}.
	expect := func(stage string, want map[string][2]string) {
		t.Helper()
		for i, asOf := range []*time.Time{nil, &later} {
			q := storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"warehouse", "product"}, Resources: []string{"quantity", "amount"}, AsOf: asOf}
			for path, e := range map[string]*Engine{"jamlanma": a, "harakatlar": b} {
				label := fmt.Sprintf("%s/%s/asof#%d", stage, path, i)
				rows, err := e.ListBalances(ctx, q)
				if err != nil {
					t.Fatalf("%s: %v", label, err)
				}
				if len(rows) != len(want) {
					t.Fatalf("%s: qatorlar soni %d, kutilgan %d: %v", label, len(rows), len(want), rows)
				}
				for _, r := range rows {
					w, ok := want[fmt.Sprint(r.Dims["product"])]
					if !ok {
						t.Fatalf("%s: kutilmagan kalit %v", label, r.Dims)
					}
					if !rd(r.Resources["quantity"]).Equal(rd(w[0])) || !rd(r.Resources["amount"]).Equal(rd(w[1])) {
						t.Errorf("%s: qoldiq %s / %s, kutilgan %s / %s", label, r.Resources["quantity"], r.Resources["amount"], w[0], w[1])
					}
				}
			}
		}
		if mm, err := a.CheckTotals(ctx); err != nil || len(mm) != 0 {
			t.Errorf("%s: CheckTotals: %+v err=%v", stage, mm, err)
		}
	}

	write(row(docA, 1, p1, "receipt", "1.000", "10.00"), row(docA, 2, p2, "receipt", "1.000", "5.00"))
	expect("toza qoldiq", map[string][2]string{p1: {"1.000", "10.00"}, p2: {"1.000", "5.00"}})

	// p1: bitta chiqim, ikkala resurs shkaladan ortiq (0.0005 -> 0.001, 0.005 -> 0.01).
	write(row(docB, 1, p1, "expense", "0.0005", "0.005"))
	// p2: bir hujjatda bir kalitga ikki kirim 0.004 (har biri 0.00) va storno -0.005 (-0.01).
	write(
		row(docC, 1, p2, "receipt", "0.000", "0.004"),
		row(docC, 2, p2, "receipt", "0.000", "0.004"),
		row(docC, 3, p2, "receipt", "0.000", "-0.005"),
	)
	expect("yozilgach", map[string][2]string{p1: {"0.999", "9.99"}, p2: {"1.000", "4.99"}})

	// Unpost: manfiy delta bazadagi qatorlardan — qoldiq aynan avvalgi holatga qaytadi.
	for _, doc := range []string{docB, docC} {
		tx, err := a.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.DeleteWhere(ctx, table, []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: doc}}); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	expect("Unpost'dan keyin", map[string][2]string{p1: {"1.000", "10.00"}, p2: {"1.000", "5.00"}})
}
