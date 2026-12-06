package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Hujjat sanasi (2026-12-06): `date` ustuni yo'q eski bazada EnsureDocumentDates ustunni qo'shadi va to'ldiradi -
// o'tkazilgan hujjatga harakatlarining eng erta sanasi, o'tkazilmaganiga yaratilgan vaqtning devor soati.
func TestSQLite_EnsureDocumentDates_OldBase(t *testing.T) {
	e, reg := testEngine(t)
	ctx := context.Background()
	table := DocumentTable("GoodsReceipt")
	// Eski (format 3) baza: ustun va indeks yo'q.
	for _, q := range []string{
		"DROP INDEX " + safeIdent("idx", table, metadata.DocumentDateColumn),
		"ALTER TABLE " + table + " DROP COLUMN " + metadata.DocumentDateColumn,
	} {
		if _, err := e.DB().ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	e.ForgetColumns()

	whID, prodID := seedWarehouseAndItem(t, ctx, e)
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
	bulkInsertCommit(t, ctx, e, RegisterTable("Stock"), []storage.Record{
		stockRow(posted, 1, t2, whID, prodID, "1.000", "1.00"),
		stockRow(posted, 2, t1, whID, prodID, "2.000", "2.00"),
	})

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
		got, ok := r.Fields[metadata.DocumentDateColumn].(time.Time)
		if !ok {
			t.Fatalf("%s: date o'qilmadi: %#v", r.ID, r.Fields[metadata.DocumentDateColumn])
		}
		switch r.ID {
		case posted:
			if !got.Equal(t1) {
				t.Errorf("o'tkazilgan hujjat sanasi = %v, kutilgan %v (eng erta harakat)", got, t1)
			}
		case draft:
			created, _ := r.Fields["created_at"].(time.Time)
			if want := metadata.WallClock(created); !got.Equal(want) {
				t.Errorf("qoralama sanasi = %v, kutilgan %v (yaratilgan vaqt, devor soati)", got, want)
			}
		}
	}
	// Takroriy chaqiruv hech narsa o'zgartirmaydi.
	if n, err := e.EnsureDocumentDates(ctx, reg); err != nil || n != 0 {
		t.Fatalf("takroriy: n=%d err=%v", n, err)
	}
	var idx int
	if err := e.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name=?",
		safeIdent("idx", table, metadata.DocumentDateColumn)).Scan(&idx); err != nil || idx != 1 {
		t.Fatalf("sana indeksi yaratilmadi: %d %v", idx, err)
	}
	// Yangi hujjat date bilan yoziladi, ro'yxat date bo'yicha tartiblanadi.
	if _, err := e.Find(ctx, storage.Query{Table: table, OrderBy: []string{metadata.DocumentDateColumn, "id"}}); err != nil {
		t.Fatalf("date bo'yicha tartib: %v", err)
	}
}
