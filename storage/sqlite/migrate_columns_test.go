package sqlite

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Mavjud registr jadvaliga yangi ustun (2026-10-08): ma'lumot saqlanadi, yangi ustun NULL, qayta chaqirish bo'sh.
func TestSQLite_MigrateSchema_AddColumnToExistingRegister(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	cat := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n"
	reg := func(extra string) *metadata.SchemaRegistry {
		r, err := metadata.LoadFS(fstest.MapFS{
			"catalogs/items.yaml": &fstest.MapFile{Data: []byte(cat)},
			"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
				"lock_order: [item]\nresources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n" + extra)},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if _, err := MigrateSchema(ctx, e, reg(""), false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, deleted, version, created_at, updated_at) VALUES ('a','A',0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO register_stock (id, recorder_id, recorder_type, line_no, period, movement_kind, item, quantity, created_at) VALUES ('r','d','X',1,'2026-01-01T00:00:00Z','receipt','a','1.000','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	r2 := reg("attributes:\n  - name: note\n    type: string\n    length: 20\n")
	changes, err := MigrateSchema(ctx, e, r2, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Kind != MigrateAddColumn || changes[0].Table != "register_stock" || changes[0].Column != "note" {
		t.Fatalf("o'zgarishlar: %+v", changes)
	}
	var note *string
	var q string
	if err := e.db.QueryRowContext(ctx, "SELECT quantity, note FROM register_stock WHERE id='r'").Scan(&q, &note); err != nil || q != "1.000" || note != nil {
		t.Fatalf("eski qator: %v %v %v", q, note, err)
	}
	again, err := MigrateSchema(ctx, e, r2, false)
	if err != nil || len(again) != 0 {
		t.Fatalf("qayta: %+v %v", again, err)
	}
}
