package sqlite

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// ListBalances (2026-09-19): sahifalanadigan qoldiqlar; BatchGetBalances bilan
// BIR generator — har kalit uchun natijalar AYNAN bir xil bo'lishi shart.
func TestSQLite_ListBalances(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	wh, p1 := seedWarehouseAndItem(t, ctx, e)
	p2, p3 := newUUID(), newUUID()
	seedCatalogRow(t, ctx, e, "Items", p2, map[string]any{"code": "P2", "title": "Ikkinchi"})
	seedCatalogRow(t, ctx, e, "Items", p3, map[string]any{"code": "P3", "title": "Uchinchi"})
	d0 := time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	later := d0.AddDate(0, 1, 0)
	doc := newUUID()
	bulkInsertCommit(t, ctx, e, RegisterTable("Stock"), []storage.Record{
		stockRow(doc, 1, d0, wh, p1, "10.000", "100.00"),
		expenseRow(doc, 2, d0, wh, p1, "4.000", "40.00"),
		stockRow(doc, 3, d0, wh, p2, "5.000", "50.00"),
		expenseRow(doc, 4, d0, wh, p2, "5.000", "50.00"), // p2 qoldiq = 0
		stockRow(doc, 5, later, wh, p3, "2.000", "20.00"),
	})
	base := storage.ListBalancesQuery{Register: "Stock", Dimensions: []string{"warehouse", "product"}, Resources: []string{"quantity", "amount"}}

	rows, err := e.ListBalances(ctx, base)
	if err != nil || len(rows) != 3 {
		t.Fatalf("hammasi: %d qator err=%v", len(rows), err)
	}
	want := map[string]string{p1: "6.000", p2: "0.000", p3: "2.000"}
	for _, r := range rows {
		id := r.Dims["product"].(string)
		if r.Resources["quantity"] != want[id] {
			t.Errorf("%s qoldiq = %s, kutilgan %s", id, r.Resources["quantity"], want[id])
		}
		// Bitta generator: BatchGetBalances aynan shu natijani beradi.
		key := storage.BalanceKey{Dims: r.Dims}
		batch, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: base.Resources, Keys: []storage.BalanceKey{key}})
		if err != nil {
			t.Fatal(err)
		}
		got := batch[key.Hash()].Resources
		if got["quantity"] != r.Resources["quantity"] || got["amount"] != r.Resources["amount"] {
			t.Errorf("%s: BatchGet %v != List %v (bitta generator ajralib ketdi)", id, got, r.Resources)
		}
	}
	// Tartib o'lchovlar bo'yicha (warehouse, product).
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.Dims["product"].(string)
	}
	if !sort.StringsAreSorted(ids) {
		t.Errorf("tartib o'lchovlar bo'yicha emas: %v", ids)
	}

	q := base
	q.HideZero = true
	if rows, err = e.ListBalances(ctx, q); err != nil || len(rows) != 2 {
		t.Errorf("HideZero: %d qator err=%v (kutilgan 2)", len(rows), err)
	}
	q = base
	q.Filter = map[string]any{"product": p3}
	if rows, err = e.ListBalances(ctx, q); err != nil || len(rows) != 1 || rows[0].Dims["product"] != p3 {
		t.Errorf("filtr: %v err=%v", rows, err)
	}
	asOf := d0.Add(time.Hour)
	q = base
	q.AsOf = &asOf
	if rows, err = e.ListBalances(ctx, q); err != nil || len(rows) != 2 { // p3 keyinroq
		t.Errorf("AsOf: %d qator err=%v (kutilgan 2)", len(rows), err)
	}
	// Sahifalash: 2 + 1, kesishmaydi.
	q = base
	q.Limit = 2
	first, _ := e.ListBalances(ctx, q)
	q.Offset = 2
	second, err := e.ListBalances(ctx, q)
	if err != nil || len(first) != 2 || len(second) != 1 || first[1].Dims["product"] == second[0].Dims["product"] {
		t.Errorf("sahifalash: %v | %v err=%v", first, second, err)
	}
	// Xatolar.
	q = base
	q.Filter = map[string]any{"nosuch": "x"}
	if _, err := e.ListBalances(ctx, q); err == nil {
		t.Error("noma'lum filtr o'lchovi rad etilishi kerak edi")
	}
	q = base
	q.Limit = -1
	if _, err := e.ListBalances(ctx, q); err == nil {
		t.Error("manfiy limit rad etilishi kerak edi")
	}
}
