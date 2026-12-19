package postgres

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tekşiruv M12 (2026-12-20, PostgreSQL).

// Enum'ga uzunroq qiymat (yoki string uzunligi oşirilsa) - ustun buzuvçi rejimsiz kengaytiriladi: avval CHECK yangilanib,
// ustun eski VARCHAR(n) da qolar va yangi qiymat "value too long" bilan rad etilardi.
func TestIntegration_MigrateSchema_WidensVarchar(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	v1 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 5\n  - name: kind\n    type: enum\n    values: [a, b]\n")
	if _, err := MigrateSchema(ctx, db, v1, false); err != nil {
		t.Fatal(err)
	}
	v2 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 40\n  - name: kind\n    type: enum\n    values: [a, b, uzunroq_qiymat]\n")
	if _, err := MigrateSchema(ctx, db, v2, false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, kind, deleted, version, created_at, updated_at) VALUES ('11111111-1111-1111-1111-111111111111', 'uzun sarlavha matni', 'uzunroq_qiymat', false, 1, now(), now())"); err != nil {
		t.Fatalf("kengaytirilmagan: %v", err)
	}
}

// Kalit (PRIMARY KEY) ustuni buzuvçi rejimda ham jim öçirilmaydi - aks holda jadval kalitsiz qolardi.
func TestIntegration_MigrateSchema_DropPrimaryKeyColumnRefused(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	load := func(dims string) *metadata.SchemaRegistry {
		r, err := metadata.LoadFS(fstest.MapFS{"information_registers/prices.yaml": &fstest.MapFile{Data: []byte(
			"kind: information_register\nname: Prices\nperiodic: false\ndimensions:\n" + dims + "fields:\n  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n")}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if _, err := MigrateSchema(ctx, db, load("  - name: item\n    type: string\n    length: 20\n  - name: shop\n    type: string\n    length: 20\n"), false); err != nil {
		t.Fatal(err)
	}
	_, err := MigrateSchemaOpts(ctx, db, load("  - name: item\n    type: string\n    length: 20\n"), false, true)
	if err == nil || !strings.Contains(err.Error(), "kalit") {
		t.Fatalf("kalit ustunini öçiriş rad etilişi kerak edi: %v", err)
	}
}

// id böyiça qayta nomlangan havola ustunining FK cheklovi ham yangi nom oladi.
func TestIntegration_MigrateSchema_RenameKeepsFKName(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	load := func(name string) *metadata.SchemaRegistry {
		r, err := metadata.LoadFS(fstest.MapFS{
			"catalogs/units.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Units\nattributes:\n  - name: title\n    type: string\n    length: 20\n")},
			"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: " + name + "\n    id: it-unit\n    type: ref\n    ref: Catalog.Units\n")},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// Ikkala maʼlumotnoma bir qadamda: Items (nom tartibida oldin) Units'ga havola qiladi.
	if _, err := MigrateSchema(ctx, db, load("unit"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, db, load("base_unit"), false); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pg_constraint WHERE conrelid = 'catalog_items'::regclass AND conname = $1", safeIdent("fk", "catalog_items", "base_unit")).Scan(&n); err != nil || n != 1 {
		t.Fatalf("FK yangi nom bilan topilmadi: %d %v", n, err)
	}
}
