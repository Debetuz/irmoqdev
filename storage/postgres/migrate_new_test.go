package postgres

import (
	"context"
	"database/sql"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Yangi obyektlar migratsiyasi (2026-10-02): registr (FK + indeks + jamlanma), topshiriq, audit jadvali mavjud bazaga qo'shiladi.
func TestIntegration_MigrateSchema_NewKindTables(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	cat := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n"
	reg1, err := metadata.LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(cat)}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, db, reg1, false); err != nil {
		t.Fatal(err)
	}

	reg2, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(cat)},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
			"lock_order: [item]\ntotals:\n  enabled: true\nresources:\n  - name: quantity\n    type: decimal\n    precision: 18\n    scale: 3\n")},
		"tasks/todo.yaml": &fstest.MapFile{Data: []byte("kind: task\nname: Todo\nheader:\n  - name: title\n    type: string\n    length: 50\n")},
		"information_registers/audited.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: Audited\nperiodic: false\naudit_trail: true\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nfields:\n  - name: note\n    type: string\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	// dry-run hech narsa yozmaydi, lekin reja to'liq.
	plan, err := MigrateSchema(ctx, db, reg2, true)
	if err != nil || len(plan) < 4 {
		t.Fatalf("dry-run: %d o'zgarish, %v", len(plan), err)
	}
	if ex, _ := tableExistsDB(ctx, db, "register_stock"); ex {
		t.Fatal("dry-run jadval yaratmasligi kerak edi")
	}
	changes, err := MigrateSchema(ctx, db, reg2, false)
	if err != nil {
		t.Fatalf("migratsiya: %v", err)
	}
	for _, table := range []string{"register_stock", "totals_stock", "task_todo", "info_audited", "sys_audit_log"} {
		if ex, _ := tableExistsDB(ctx, db, table); !ex {
			t.Errorf("%s jadvali yaratilmadi (o'zgarishlar: %+v)", table, changes)
		}
	}
	// FK ishlaydi: mavjud bo'lmagan tovarga qoldiq yozib bo'lmaydi.
	if _, err := db.ExecContext(ctx, "INSERT INTO register_stock (id, recorder_id, recorder_type, line_no, period, movement_kind, item, quantity) VALUES (gen_random_uuid(), gen_random_uuid(), 'X', 1, now(), 'receipt', gen_random_uuid(), 1)"); err == nil {
		t.Error("FK ishlamayapti: mavjud bo'lmagan item qabul qilindi")
	}
	// Qayta chaqirish — hech narsa qilmaydi (idempotent).
	again, err := MigrateSchema(ctx, db, reg2, false)
	if err != nil || len(again) != 0 {
		t.Errorf("qayta migratsiya: %+v %v", again, err)
	}
}

func tableExistsDB(ctx context.Context, db *sql.DB, table string) (bool, error) {
	var ex bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1)", table).Scan(&ex)
	return ex, err
}

// Buzuvchi migratsiya (2026-10-08): ustunni o'chirish va turini o'zgartirish faqat destructive=true bilan.
func TestIntegration_MigrateSchema_DropAndRetype(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	load := func(attrs string) *metadata.SchemaRegistry {
		r, err := metadata.LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n" + attrs)}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	v1 := load("  - name: note\n    type: string\n    length: 20\n  - name: qty\n    type: string\n    length: 20\n")
	if _, err := MigrateSchema(ctx, db, v1, false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, note, qty) VALUES (gen_random_uuid(), 'A', 'N', '12.50')"); err != nil {
		t.Fatal(err)
	}
	v2 := load("  - name: qty\n    type: decimal\n    precision: 18\n    scale: 2\n")
	// Oddiy migratsiya ustunni o'chirmaydi - faqat NOT NULL'ini olib tashlaydi (2026-12-19, migrate_orphans.go).
	if cs, err := MigrateSchema(ctx, db, v2, false); err != nil || len(cs) != 1 || cs[0].Kind != MigrateRelaxColumn {
		t.Fatalf("oddiy: %+v %v", cs, err)
	}
	cs, err := MigrateSchemaOpts(ctx, db, v2, false, true)
	if err != nil || len(cs) != 2 {
		t.Fatalf("buzuvchi: %+v %v", cs, err)
	}
	var qty string
	if err := db.QueryRowContext(ctx, "SELECT qty::text FROM catalog_items").Scan(&qty); err != nil || qty != "12.50" {
		t.Fatalf("qty: %q %v", qty, err)
	}
	if again, err := MigrateSchemaOpts(ctx, db, v2, false, true); err != nil || len(again) != 0 {
		t.Fatalf("qayta: %+v %v", again, err)
	}
}

// Mavjud registr jadvaliga yangi ustun (2026-10-09): eski qator saqlanadi, yangi ustun NULL, qayta chaqirish bo'sh.
func TestIntegration_MigrateSchema_AddColumnToExistingRegister(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	cat := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n"
	load := func(extra string) *metadata.SchemaRegistry {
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
	if _, err := MigrateSchema(ctx, db, load(""), false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title) VALUES ('11111111-1111-1111-1111-111111111111', 'A')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO register_stock (id, recorder_id, recorder_type, line_no, period, movement_kind, item, quantity) VALUES (gen_random_uuid(), gen_random_uuid(), 'X', 1, now(), 'receipt', '11111111-1111-1111-1111-111111111111', 1)"); err != nil {
		t.Fatal(err)
	}
	r2 := load("attributes:\n  - name: note\n    type: string\n    length: 20\n")
	cs, err := MigrateSchema(ctx, db, r2, false)
	if err != nil || len(cs) != 1 || cs[0].Kind != MigrateAddColumn || cs[0].Table != "register_stock" || cs[0].Column != "note" {
		t.Fatalf("o'zgarishlar: %+v %v", cs, err)
	}
	var note *string
	var q string
	if err := db.QueryRowContext(ctx, "SELECT quantity::text, note FROM register_stock").Scan(&q, &note); err != nil || q != "1.000" || note != nil {
		t.Fatalf("eski qator: %v %v %v", q, note, err)
	}
	if again, err := MigrateSchema(ctx, db, r2, false); err != nil || len(again) != 0 {
		t.Fatalf("qayta: %+v %v", again, err)
	}
}
