package sqlite

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Tekşiruv H6 (2026-12-20): enum maydoniga yangi qiymat va hujjatga yangi holat qöşilsa, migratsiya bazadagi
// `CHECK (... IN (...))` çeklovini yangilaydi; olib taşlangan qiymat bazada uçrasa - aniq xato, hech narsa özgarmaydi.
func enumSchema(t *testing.T, kinds, states string) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n" +
			"  - {name: kind, type: enum, values: [" + kinds + "]}\nindexes:\n  - fields: [title]\n")},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\nstates: [" + states + "]\n")},
		"registers/moves.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Moves\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n" +
			"lock_order: [item]\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3}\nattributes:\n  - {name: kind, type: enum, values: [" + kinds + "]}\n")},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func TestSQLite_MigrateSchema_EnumValues(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	if _, err := MigrateSchema(ctx, e, enumSchema(t, "a, b", "draft, approved"), false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	if err := e.Insert(ctx, storage.Record{Table: "catalog_items", ID: "i1", Fields: map[string]any{"title": "A", "kind": "a"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO document_sale (id, item, state, posted, deleted, version, created_at, updated_at) VALUES ('d1', 'i1', 'draft', 0, 0, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	idx := tableIndexes(t, e, "catalog_items")

	// Kengaytiriş: yangi qiymat c va yangi holat shipped.
	changes, err := MigrateSchema(ctx, e, enumSchema(t, "a, b, c", "draft, approved, shipped"), false)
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
	if err := e.Insert(ctx, storage.Record{Table: "catalog_items", ID: "i2", Fields: map[string]any{"title": "B", "kind": "c"}}); err != nil {
		t.Fatalf("yangi enum qiymati rad etildi: %v", err)
	}
	if _, err := e.db.ExecContext(ctx, "UPDATE document_sale SET state = 'shipped' WHERE id = 'd1'"); err != nil {
		t.Fatalf("yangi holat rad etildi: %v", err)
	}
	var title string
	if err := e.db.QueryRowContext(ctx, "SELECT title FROM catalog_items WHERE id = 'i1'").Scan(&title); err != nil || title != "A" {
		t.Fatalf("eski maʼlumot: %q %v", title, err)
	}
	if after := tableIndexes(t, e, "catalog_items"); len(after) != len(idx) {
		t.Fatalf("indekslar: oldin %v, keyin %v", idx, after)
	}
	if _, err := e.db.ExecContext(ctx, "PRAGMA foreign_key_check"); err != nil {
		t.Fatal(err)
	}
	// Takroriy migratsiya - özgariş yöq.
	if changes, err := MigrateSchema(ctx, e, enumSchema(t, "a, b, c", "draft, approved, shipped"), false); err != nil || len(changes) != 0 {
		t.Fatalf("takror: %v %+v", err, changes)
	}

	// Qisqartiriş: c yozuvda bor - aniq xato, hech narsa özgarmaydi.
	_, err = MigrateSchema(ctx, e, enumSchema(t, "a, b", "draft, approved, shipped"), false)
	if err == nil || !strings.Contains(err.Error(), "catalog_items.kind") || !strings.Contains(err.Error(), "1 ta yozuvda") {
		t.Fatalf("ishlatilgan qiymatni olib taşlaş rad etilişi kerak edi: %v", err)
	}
	if err := e.Insert(ctx, storage.Record{Table: "catalog_items", ID: "i3", Fields: map[string]any{"title": "C", "kind": "c"}}); err != nil {
		t.Fatalf("rad etilgan migratsiyadan keyin çeklov özgarib qolgan: %v", err)
	}

	// Ishlatilmagan qiymatni olib taşlaş - qöllanadi.
	if _, err := e.db.ExecContext(ctx, "UPDATE catalog_items SET kind = 'a' WHERE kind = 'c'"); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, e, enumSchema(t, "a, b", "draft, approved, shipped"), false); err != nil {
		t.Fatalf("ishlatilmagan qiymatni olib taşlaş: %v", err)
	}
	if err := e.Insert(ctx, storage.Record{Table: "catalog_items", ID: "i4", Fields: map[string]any{"title": "D", "kind": "c"}}); err == nil {
		t.Fatal("olib taşlangan qiymat hamon qabul qilinadi")
	}
}
