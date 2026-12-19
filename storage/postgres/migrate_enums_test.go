package postgres

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tekşiruv H6 (2026-12-20): SQLite'dagi TestSQLite_MigrateSchema_EnumValues ning PostgreSQL tengdoşi.
func TestIntegration_MigrateSchema_EnumValues(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	load := func(kinds, states string) *metadata.SchemaRegistry {
		t.Helper()
		reg, err := metadata.LoadFS(fstest.MapFS{
			"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n" +
				"  - {name: kind, type: enum, values: [" + kinds + "]}\n")},
			"documents/sale.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\nstates: [" + states + "]\n")},
			"registers/moves.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Moves\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
				"lock_order: [item]\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3}\nattributes:\n  - {name: kind, type: enum, values: [" + kinds + "]}\n")},
		}, ".")
		if err != nil {
			t.Fatalf("sxema: %v", err)
		}
		return reg
	}
	exec := func(q string) error { _, err := db.ExecContext(ctx, q); return err }
	if _, err := MigrateSchema(ctx, db, load("a, b", "draft, approved"), false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	if err := exec("INSERT INTO catalog_items (id, title, kind) VALUES ('00000000-0000-0000-0000-000000000001', 'A', 'a')"); err != nil {
		t.Fatal(err)
	}
	if err := exec("INSERT INTO document_sale (id, item, state, created_at, updated_at) VALUES ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', 'draft', now(), now())"); err != nil {
		t.Fatal(err)
	}

	changes, err := MigrateSchema(ctx, db, load("a, b, c", "draft, approved, shipped"), false)
	if err != nil {
		t.Fatalf("v2: %v", err)
	}
	got := map[string]bool{}
	for _, c := range changes {
		if c.Kind == MigrateEnumValues {
			got[c.Table+"."+c.Column] = true
		}
	}
	for _, k := range []string{"catalog_items.kind", "document_sale.state", "register_moves.kind"} {
		if !got[k] {
			t.Fatalf("%s yangilanmadi: %+v", k, changes)
		}
	}
	if err := exec("INSERT INTO catalog_items (id, title, kind) VALUES ('00000000-0000-0000-0000-000000000003', 'B', 'c')"); err != nil {
		t.Fatalf("yangi enum qiymati rad etildi: %v", err)
	}
	if err := exec("UPDATE document_sale SET state = 'shipped'"); err != nil {
		t.Fatalf("yangi holat rad etildi: %v", err)
	}
	if changes, err := MigrateSchema(ctx, db, load("a, b, c", "draft, approved, shipped"), false); err != nil || len(changes) != 0 {
		t.Fatalf("takror: %v %+v", err, changes)
	}

	_, err = MigrateSchema(ctx, db, load("a, b", "draft, approved, shipped"), false)
	if err == nil || !strings.Contains(err.Error(), "catalog_items.kind") || !strings.Contains(err.Error(), "1 ta yozuvda") {
		t.Fatalf("ishlatilgan qiymatni olib taşlaş rad etilişi kerak edi: %v", err)
	}
	if err := exec("UPDATE catalog_items SET kind = 'a' WHERE kind = 'c'"); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, db, load("a, b", "draft, approved, shipped"), false); err != nil {
		t.Fatalf("ishlatilmagan qiymatni olib taşlaş: %v", err)
	}
	if err := exec("INSERT INTO catalog_items (id, title, kind) VALUES ('00000000-0000-0000-0000-000000000004', 'D', 'c')"); err == nil {
		t.Fatal("olib taşlangan qiymat hamon qabul qilinadi")
	}
}
