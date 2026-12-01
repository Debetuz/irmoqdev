package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// movement_kind (2026-09-19): qoldiq yo'nalish bo'yicha ishoralanadi
// (receipt = +, expense = −); CHECK boshqa qiymatni rad etadi.
func TestIntegration_MovementKind_SignedBalanceAndCheck(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	whID, prodID := newUUID(), newUUID()
	if err := e.Insert(ctx, storage.Record{Table: CatalogTable("Warehouses"), ID: whID, Fields: map[string]any{"code": "WH1", "title": "Ombor"}}); err != nil {
		t.Fatalf("Warehouses: %v", err)
	}
	if err := e.Insert(ctx, storage.Record{Table: CatalogTable("Items"), ID: prodID, Fields: map[string]any{"code": "P1", "title": "Mahsulot"}}); err != nil {
		t.Fatalf("Items: %v", err)
	}
	doc := newUUID()
	now := time.Now().UTC().Truncate(time.Second)
	row := func(line int64, kind, qty, amount string) storage.Record {
		return storage.Record{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": doc, "recorder_type": "GoodsReceipt", "line_no": line, "period": now,
			"warehouse": whID, "product": prodID, "movement_kind": kind, "quantity": qty, "amount": amount,
		}}
	}
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.BulkInsert(ctx, RegisterTable("Stock"), []storage.Record{
		row(1, "receipt", "100.000", "1000.00"),
		row(2, "expense", "30.000", "300.00"),
		row(3, "receipt", "-5.000", "-50.00"), // sторно: manfiy kirim
		row(4, "expense", "-2.000", "-20.00"), // manfiy chiqim = kirim
	}); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	key := storage.BalanceKey{Dims: map[string]any{"warehouse": whID, "product": prodID}}
	res, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity", "amount"}, Keys: []storage.BalanceKey{key}})
	if err != nil {
		t.Fatal(err)
	}
	// 100 − 30 + (−5) − (−2) = 67 ; 1000 − 300 − 50 + 20 = 670
	if got := res[key.Hash()].Resources; got["quantity"] != "67.000" || got["amount"] != "670.00" {
		t.Errorf("qoldiq = %v, kutilgan quantity=67.000 amount=670.00", got)
	}

	for _, bad := range []string{"in", "Receipt", "receipt ", "", "Приход"} {
		if err := e.Insert(ctx, row(9, bad, "1.000", "1.00")); err == nil {
			t.Errorf("movement_kind=%q rad etilishi kerak edi", bad)
		}
	}
}
