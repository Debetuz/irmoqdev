package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// movement_kind (2026-09-19): qoldiq yo'nalish bo'yicha ishoralanadi
// (receipt = +, expense = −); CHECK boshqa qiymatni rad etadi.
func TestSQLite_MovementKind_SignedBalanceAndCheck(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	doc := newUUID()
	now := time.Now().UTC().Truncate(time.Second)

	bulkInsertCommit(t, ctx, e, RegisterTable("Stock"), []storage.Record{
		stockRow(doc, 1, now, whID, prodID, "100.000", "1000.00"),
		expenseRow(doc, 2, now, whID, prodID, "30.000", "300.00"),
		stockRow(doc, 3, now, whID, prodID, "-5.000", "-50.00"),   // sторно: manfiy KIRIM
		expenseRow(doc, 4, now, whID, prodID, "-2.000", "-20.00"), // manfiy chiqim = kirim
	})
	key := storage.BalanceKey{Dims: map[string]any{"warehouse": whID, "product": prodID}}
	res, err := e.BatchGetBalances(ctx, storage.BalanceQuery{Register: "Stock", Resources: []string{"quantity", "amount"}, Keys: []storage.BalanceKey{key}})
	if err != nil {
		t.Fatal(err)
	}
	// 100 − 30 + (−5) − (−2) = 67 ; 1000 − 300 − 50 + 20 = 670
	if got := res[key.Hash()].Resources; got["quantity"] != "67.000" || got["amount"] != "670.00" {
		t.Errorf("qoldiq = %v, kutilgan quantity=67.000 amount=670.00", got)
	}

	// CHECK: faqat receipt/expense.
	for _, bad := range []string{"in", "Receipt", "receipt ", "", "Приход"} {
		r := stockRow(doc, 9, now, whID, prodID, "1.000", "1.00")
		r.Fields["movement_kind"] = bad
		if err := e.Insert(ctx, r); err == nil {
			t.Errorf("movement_kind=%q rad etilishi kerak edi", bad)
		}
	}
	// movement_kind'siz qator ham rad etiladi (NOT NULL).
	r := stockRow(doc, 10, now, whID, prodID, "1.000", "1.00")
	delete(r.Fields, "movement_kind")
	if err := e.Insert(ctx, r); err == nil {
		t.Error("movement_kind'siz qator rad etilishi kerak edi")
	}
}
