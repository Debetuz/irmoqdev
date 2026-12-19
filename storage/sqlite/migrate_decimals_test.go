package sqlite

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Tekşiruv H8 (2026-12-20): maʼlumotnoma va hujjat qatoridagi decimal aniqligi özgarsa, ustun yangi turga keltiriladi
// (eski qiymat aniq köçiriladi), yangi qiymat yaxlitlanmasdan saqlanadi. Aniqlik kamaysa va qiymat sig'masa - xato.
func decSchema(t *testing.T, scale string) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: price, type: decimal, precision: 18, scale: " + scale + "}\n")},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 20}\n" +
			"tabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Items}\n    - {name: price, type: decimal, precision: 18, scale: " + scale + "}\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestSQLite_MigrateSchema_DecimalScale(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	if _, err := MigrateSchema(ctx, e, decSchema(t, "2"), false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	if err := e.Insert(ctx, storage.Record{Table: "catalog_items", ID: "i1", Fields: map[string]any{"title": "A", "price": "1.23"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO document_sale (id, note, posted, deleted, version, created_at, updated_at) VALUES ('d1', 'x', 0, 0, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO document_sale_rows (doc_id, line_no, item, price) VALUES ('d1', 1, 'i1', '5.50')"); err != nil {
		t.Fatal(err)
	}
	price := func(table, where string) string {
		t.Helper()
		var v string
		if err := e.db.QueryRowContext(ctx, "SELECT price FROM "+table+" WHERE "+where).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	// Kengaytiriş 2 -> 4.
	changes, err := MigrateSchema(ctx, e, decSchema(t, "4"), false)
	if err != nil {
		t.Fatalf("v2: %v", err)
	}
	n := 0
	for _, c := range changes {
		if c.Kind == MigrateRetypeColumn {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("ikkala ustun turi özgarişi kerak edi: %+v", changes)
	}
	if got := price("catalog_items", "id = 'i1'"); got != "1.2300" {
		t.Fatalf("eski qiymat: %s", got)
	}
	if got := price("document_sale_rows", "doc_id = 'd1'"); got != "5.5000" {
		t.Fatalf("hujjat qatori: %s", got)
	}
	if err := e.Insert(ctx, storage.Record{Table: "catalog_items", ID: "i2", Fields: map[string]any{"title": "B", "price": "1.2345"}}); err != nil {
		t.Fatal(err)
	}
	if got := price("catalog_items", "id = 'i2'"); got != "1.2345" {
		t.Fatalf("yangi qiymat yaxlitlandi: %s", got)
	}
	if changes, err := MigrateSchema(ctx, e, decSchema(t, "4"), false); err != nil || len(changes) != 0 {
		t.Fatalf("takror: %v %+v", err, changes)
	}

	// Kamaytiriş 4 -> 2: 1.2345 sig'maydi - xato, hech narsa özgarmaydi.
	_, err = MigrateSchema(ctx, e, decSchema(t, "2"), false)
	if err == nil || !strings.Contains(err.Error(), "catalog_items.price") || !strings.Contains(err.Error(), "1.2345") {
		t.Fatalf("sig'maydigan qiymat bilan kamaytiriş rad etilişi kerak edi: %v", err)
	}
	if got := price("catalog_items", "id = 'i2'"); got != "1.2345" {
		t.Fatalf("rad etilgan migratsiyadan keyin qiymat özgardi: %s", got)
	}
	// Sig'adigan bölsa - qöllanadi.
	if _, err := e.db.ExecContext(ctx, "UPDATE catalog_items SET price = '1.2300' WHERE id = 'i2'"); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, e, decSchema(t, "2"), false); err != nil {
		t.Fatalf("sig'adigan qiymatlar bilan kamaytiriş: %v", err)
	}
	if got := price("catalog_items", "id = 'i2'"); got != "1.23" {
		t.Fatalf("kamaytirişdan keyin: %s", got)
	}
}
