package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Stats: faqat register_* va ledger_* qatorlari sanaladi (katalog, jamlanma, ma'lumot registri — yo'q).
func TestSQLite_Stats(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()

	st, err := e.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if st.Backend != "sqlite" || st.SizeBytes <= 0 || st.MovementRows != 0 {
		t.Fatalf("bo'sh baza: %+v", st)
	}

	whID, prodID := seedWarehouseAndItem(t, ctx, e)
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	day := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	if err := tx.BulkInsert(ctx, RegisterTable("Stock"), []storage.Record{
		stockRow(newUUID(), 1, day, whID, prodID, "1", "10"),
		stockRow(newUUID(), 1, day, whID, prodID, "2", "20"),
	}); err != nil {
		t.Fatalf("BulkInsert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	st, err = e.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if st.MovementRows != 2 {
		t.Errorf("MovementRows = %d, 2 kutilgandi (katalog qatorlari kirmaydi)", st.MovementRows)
	}
}
