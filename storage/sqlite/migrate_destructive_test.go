package sqlite

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Buzuvchi migratsiya (2026-10-08): sxemadan olib tashlangan ustun faqat destructive=true bilan o'chadi.
func TestSQLite_MigrateSchema_DropColumn_OptIn(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	load := func(extra string) *metadata.SchemaRegistry {
		r, err := metadata.LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n" + extra)}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	full := load("  - name: note\n    type: string\n    length: 20\n")
	slim := load("")
	if _, err := MigrateSchema(ctx, e, full, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, note, deleted, version, created_at, updated_at) VALUES ('a','A','N',0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	// Oddiy migratsiya ustunni o'chirmaydi - faqat NOT NULL'ini olib tashlaydi (2026-12-19, migrate_orphans.go).
	if cs, err := MigrateSchema(ctx, e, slim, false); err != nil || len(cs) != 1 || cs[0].Kind != MigrateRelaxColumn {
		t.Fatalf("oddiy: %+v %v", cs, err)
	}
	// dry-run: reja bor, lekin ustun qoladi.
	cs, err := MigrateSchemaOpts(ctx, e, slim, true, true)
	if err != nil || len(cs) != 1 || cs[0].Kind != MigrateDropColumn || cs[0].Column != "note" {
		t.Fatalf("dry-run: %+v %v", cs, err)
	}
	var n int
	_ = e.db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_table_info('catalog_items') WHERE name='note'").Scan(&n)
	if n != 1 {
		t.Fatal("dry-run ustunni o'chirmasligi kerak")
	}
	cs, err = MigrateSchemaOpts(ctx, e, slim, false, true)
	if err != nil || len(cs) != 1 {
		t.Fatalf("drop: %+v %v", cs, err)
	}
	_ = e.db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_table_info('catalog_items') WHERE name='note'").Scan(&n)
	if n != 0 {
		t.Fatal("ustun o'chishi kerak edi")
	}
	var title string
	if err := e.db.QueryRowContext(ctx, "SELECT title FROM catalog_items WHERE id='a'").Scan(&title); err != nil || title != "A" {
		t.Fatalf("qolgan ma'lumot: %q %v", title, err)
	}
	// Qayta chaqirish bo'sh.
	if cs, err := MigrateSchemaOpts(ctx, e, slim, false, true); err != nil || len(cs) != 0 {
		t.Fatalf("qayta: %+v %v", cs, err)
	}
}

// Tur o'zgarishi (2026-10-09): SQLite jadvalni qayta quradi - ma'lumot, indeks va boshqa jadvallarning FK'si saqlanadi.
func TestSQLite_MigrateSchema_RetypeRebuildsTable(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	load := func(qty string) *metadata.SchemaRegistry {
		r, err := metadata.LoadFS(fstest.MapFS{
			"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n" + qty)},
			"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
				"lock_order: [item]\nresources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n")},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	v1 := load("  - name: qty\n    type: string\n    length: 20\n")
	v2 := load("  - name: qty\n    type: decimal\n    precision: 18\n    scale: 2\n")
	if _, err := MigrateSchema(ctx, e, v1, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, qty, deleted, version, created_at, updated_at) VALUES ('a','A','12.5',0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO register_stock (id, recorder_id, recorder_type, line_no, period, movement_kind, item, quantity, created_at) VALUES ('r','d','X',1,'2026-01-01T00:00:00Z','receipt','a','1.000','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	cs, err := MigrateSchemaOpts(ctx, e, v2, false, true)
	if err != nil || len(cs) != 1 || cs[0].Kind != MigrateRetypeColumn || cs[0].Column != "qty" {
		t.Fatalf("o'zgarishlar: %+v %v", cs, err)
	}
	var qty, title string
	if err := e.db.QueryRowContext(ctx, "SELECT qty, title FROM catalog_items WHERE id='a'").Scan(&qty, &title); err != nil || qty != "12.50" || title != "A" {
		t.Fatalf("qayta qurilgan qator: %q %q %v", qty, title, err)
	}
	// FK ishlaydi (yoqilgan) va bola jadval ma'lumoti butun.
	var n int
	_ = e.db.QueryRowContext(ctx, "SELECT count(*) FROM register_stock").Scan(&n)
	if n != 1 {
		t.Fatalf("bola jadval: %d", n)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO register_stock (id, recorder_id, recorder_type, line_no, period, movement_kind, item, quantity, created_at) VALUES ('r2','d','X',2,'2026-01-01T00:00:00Z','receipt','NOPE','1.000','2026-01-01T00:00:00Z')"); err == nil {
		t.Fatal("FK qayta yoqilishi kerak edi")
	}
	// Yangi tur CHECK'i ishlaydi: noto'g'ri shakl rad etiladi.
	if _, err := e.db.ExecContext(ctx, "UPDATE catalog_items SET qty='12.5' WHERE id='a'"); err == nil {
		t.Fatal("decimal CHECK qayta qurilgan jadvalda bo'lishi kerak edi")
	}
	if again, err := MigrateSchemaOpts(ctx, e, v2, false, true); err != nil || len(again) != 0 {
		t.Fatalf("qayta: %+v %v", again, err)
	}
	// Yaroqsiz qiymat: matn decimalga o'tmasa - xato va jadval o'zgarmaydi.
	v3 := load("  - name: qty\n    type: string\n    length: 20\n")
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, qty, deleted, version, created_at, updated_at) VALUES ('b','B','10.00',0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if cs, err := MigrateSchemaOpts(ctx, e, v3, false, true); err != nil || len(cs) != 1 {
		t.Fatalf("decimal->string: %+v %v", cs, err)
	}
}
