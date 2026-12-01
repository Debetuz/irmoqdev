package postgres

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// ListBalances (2026-09-19): sahifalanadigan qoldiqlar; BatchGetBalances bilan
// BIR generator — har kalit uchun natijalar AYNAN bir xil bo'lishi shart.
func TestIntegration_ListBalances(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	wh, p1, p2, p3 := newUUID(), newUUID(), newUUID(), newUUID()
	if err := e.Insert(ctx, storage.Record{Table: CatalogTable("Warehouses"), ID: wh, Fields: map[string]any{"code": "WH1", "title": "Ombor"}}); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{p1, p2, p3} {
		if err := e.Insert(ctx, storage.Record{Table: CatalogTable("Items"), ID: id, Fields: map[string]any{"code": "P" + string(rune('1'+i)), "title": "Mahsulot"}}); err != nil {
			t.Fatal(err)
		}
	}
	d0 := time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	later := d0.AddDate(0, 1, 0)
	doc := newUUID()
	row := func(line int64, period time.Time, product, kind, qty, amount string) storage.Record {
		return storage.Record{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": doc, "recorder_type": "GoodsReceipt", "line_no": line, "period": period,
			"warehouse": wh, "product": product, "movement_kind": kind, "quantity": qty, "amount": amount,
		}}
	}
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.BulkInsert(ctx, RegisterTable("Stock"), []storage.Record{
		row(1, d0, p1, "receipt", "10.000", "100.00"),
		row(2, d0, p1, "expense", "4.000", "40.00"),
		row(3, d0, p2, "receipt", "5.000", "50.00"),
		row(4, d0, p2, "expense", "5.000", "50.00"), // p2 qoldiq = 0
		row(5, later, p3, "receipt", "2.000", "20.00"),
	}); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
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
	if rows, err = e.ListBalances(ctx, q); err != nil || len(rows) != 2 {
		t.Errorf("AsOf: %d qator err=%v (kutilgan 2)", len(rows), err)
	}
	q = base
	q.Limit = 2
	first, _ := e.ListBalances(ctx, q)
	q.Offset = 2
	second, err := e.ListBalances(ctx, q)
	if err != nil || len(first) != 2 || len(second) != 1 || first[1].Dims["product"] == second[0].Dims["product"] {
		t.Errorf("sahifalash: %v | %v err=%v", first, second, err)
	}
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
