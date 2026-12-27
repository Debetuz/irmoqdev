package sqlite

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// storage.CheckNonNegative (2026-12-19): faqat shu amal KAMAYTIRGAN kalit tekşiriladi - qoldig'i allaqaçon manfiy
// bölgan kalitga kirim rad etilmaydi (aks holda xatoni tuzatib bölmasdi), yana kamaytiriş esa rad etiladi.
func TestSQLite_CheckNonNegative_OnlyDecreasedKeys(t *testing.T) {
	ctx := context.Background()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nlock_order: [item]\n" +
			"resources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	e := openMigTestEngine(t)
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyDDL(ctx, e.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	item := "01a28f00-0000-7000-8000-000000000001"
	if err := e.Insert(ctx, storage.Record{Table: "catalog_items", ID: item, Fields: map[string]any{"title": "A"}}); err != nil {
		t.Fatal(err)
	}
	mov := func(id, kind, qty string) storage.Record {
		return storage.Record{Table: "register_stock", ID: id, Fields: map[string]any{
			"recorder_id": "01a28f00-0000-7000-8000-0000000000d" + id[len(id)-1:], "recorder_type": "X", "line_no": 1,
			"period": time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), "movement_kind": kind, "item": item, "quantity": qty,
		}}
	}
	write := func(r storage.Record) error {
		tx, err := e.BeginTx(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := tx.BulkInsert(ctx, "register_stock", []storage.Record{r}); err != nil {
			return err
		}
		short, err := storage.CheckNonNegative(ctx, tx, storage.KeysOf(e), reg.Registers["Stock"], []string{"quantity"}, []storage.Record{r}, 1, nil)
		if err != nil {
			return err
		}
		if err := storage.Shortages(short); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	// Tekşiruvsiz yozilgan çiqim: qoldiq -5 (masalan non_negative keyin yoqilgan).
	tx, _ := e.BeginTx(ctx)
	if err := tx.BulkInsert(ctx, "register_stock", []storage.Record{mov("01a28f00-0000-7000-8000-000000000011", "expense", "5")}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// Kirim 2 (qoldiq -3, hali manfiy) - rad etilmaydi: kalit kamaymadi.
	if err := write(mov("01a28f00-0000-7000-8000-000000000012", "receipt", "2")); err != nil {
		t.Fatalf("manfiy qoldiqni tuzatuvçi kirim rad etildi: %v", err)
	}
	// Çiqim 1 (qoldiq -4) - rad etiladi.
	if err := write(mov("01a28f00-0000-7000-8000-000000000013", "expense", "1")); !errors.Is(err, storage.ErrInsufficientStock) {
		t.Fatalf("kamaytiruvçi çiqim rad etilmadi: %v", err)
	}
	// Storno (manfiy kirim) ham kamaytiradi - rad etiladi.
	if err := write(mov("01a28f00-0000-7000-8000-000000000014", "receipt", "-1")); !errors.Is(err, storage.ErrInsufficientStock) {
		t.Fatalf("storno rad etilmadi: %v", err)
	}
}
