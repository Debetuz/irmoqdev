package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Hujjat sanasi (2026-12-06): `date` ustuni yo'q eski bazada EnsureDocumentDates ustunni qo'shadi, to'ldiradi va
// majburiy qiladi - sqlite.TestSQLite_EnsureDocumentDates_OldBase bilan bir xil ssenariy.
func TestIntegration_EnsureDocumentDates_OldBase(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()
	table := DocumentTable("GoodsReceipt")
	if _, err := db.ExecContext(ctx, "ALTER TABLE "+table+" DROP COLUMN "+metadata.DocumentDateColumn); err != nil {
		t.Fatal(err)
	}

	whID, prodID := newUUID(), newUUID()
	seedCatalogRow(t, ctx, e, "Warehouses", whID, map[string]any{"code": "WH1", "title": "Ombor"})
	seedCatalogRow(t, ctx, e, "Items", prodID, map[string]any{"code": "P1", "title": "Mahsulot"})
	posted, draft := newUUID(), newUUID()
	for _, d := range []struct {
		id     string
		posted bool
	}{{posted, true}, {draft, false}} {
		if err := e.Insert(ctx, storage.Record{Table: table, ID: d.id, Fields: map[string]any{
			"number": "N-" + d.id[:4], "doc_date": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), "warehouse": whID,
			"quality": "New", "posted": d.posted,
		}}); err != nil {
			t.Fatalf("hujjat yozilmadi: %v", err)
		}
	}
	t1 := time.Date(2026, 2, 5, 9, 30, 0, 0, time.UTC)
	t2 := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	row := func(line int64, p time.Time, recType string) storage.Record {
		return storage.Record{Table: RegisterTable("Stock"), ID: newUUID(), Fields: map[string]any{
			"recorder_id": posted, "recorder_type": recType, "line_no": line, "period": p,
			"warehouse": whID, "product": prodID, "movement_kind": "receipt", "quantity": "1.000", "amount": "1.00",
		}}
	}
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.BulkInsert(ctx, RegisterTable("Stock"), []storage.Record{
		row(1, t2, "GoodsReceipt"), row(2, t1, "GoodsReceipt"),
		row(3, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), "Other"), // boshqa hujjat turi hisobga olinmaydi
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	n, err := e.EnsureDocumentDates(ctx, reg)
	if err != nil {
		t.Fatalf("EnsureDocumentDates: %v", err)
	}
	if n != 2 {
		t.Fatalf("to'ldirilgan = %d, kutilgan 2", n)
	}
	recs, err := e.Find(ctx, storage.Query{Table: table})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		got, _ := r.Fields[metadata.DocumentDateColumn].(time.Time)
		switch r.ID {
		case posted:
			if !got.Equal(t1) {
				t.Errorf("o'tkazilgan hujjat sanasi = %v, kutilgan %v", got, t1)
			}
		case draft:
			created, _ := r.Fields["created_at"].(time.Time)
			if want := metadata.WallClock(created); !got.Equal(want) {
				t.Errorf("qoralama sanasi = %v, kutilgan %v", got, want)
			}
		}
	}
	var nullable string
	if err := db.QueryRowContext(ctx, "SELECT is_nullable FROM information_schema.columns WHERE table_name = $1 AND column_name = $2",
		table, metadata.DocumentDateColumn).Scan(&nullable); err != nil || nullable != "NO" {
		t.Fatalf("ustun majburiy bo'lmadi: %q %v", nullable, err)
	}
	if n, err := e.EnsureDocumentDates(ctx, reg); err != nil || n != 0 {
		t.Fatalf("takroriy: n=%d err=%v", n, err)
	}
	// Zaxira qiymat: to'g'ridan-to'g'ri yozuv ham o'tadi.
	if err := e.Insert(ctx, storage.Record{Table: table, ID: newUUID(), Fields: map[string]any{
		"number": "N-new", "doc_date": t1, "warehouse": whID, "quality": "New",
	}}); err != nil {
		t.Fatalf("date'siz yozuv: %v", err)
	}
}
