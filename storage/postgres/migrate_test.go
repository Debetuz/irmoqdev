package postgres

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Schema migratsiyasi (2026-09-26) — mavjud bazani YANGI bazasiz reg'ga
// moslashtiradi. Qarang migrate.go, fayl boshidagi izoh.

func migSchema(t *testing.T, catalogYAML string) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(catalogYAML)}}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

// emptyDB — test bazasini BUTUNLAY bo'sh holatga keltiradi (freshSchema'dan
// farqli — hech qanday DDL qo'llanmaydi, migratsiya "yangi baza" holatidan
// boshlanishini sinaydi).
func emptyDB(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.ExecContext(context.Background(), "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		t.Fatalf("sxemani tozalab bo'lmadi: %v", err)
	}
}

func TestIntegration_MigrateSchema_NewTable(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	reg := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n")

	changes, err := MigrateSchema(ctx, db, reg, false)
	if err != nil {
		t.Fatalf("MigrateSchema: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != MigrateCreateTable || changes[0].Table != "catalog_items" {
		t.Fatalf("o'zgarishlar: %+v", changes)
	}
	// Jadval haqiqatan yozib bo'ladigan holatda.
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, deleted, version, created_at, updated_at) VALUES (gen_random_uuid(), 'A', false, 1, now(), now())"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	// Qayta chaqirish — idempotent, o'zgarish yo'q.
	changes2, err := MigrateSchema(ctx, db, reg, false)
	if err != nil {
		t.Fatalf("2-chaqiruv: %v", err)
	}
	if len(changes2) != 0 {
		t.Errorf("o'zgarishsiz qayta chaqiruvda o'zgarish bo'lmasligi kerak: %+v", changes2)
	}
}

func TestIntegration_MigrateSchema_AddColumn(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	v1 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n")
	if _, err := MigrateSchema(ctx, db, v1, false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, deleted, version, created_at, updated_at) VALUES ('11111111-1111-1111-1111-111111111111', 'A', false, 1, now(), now())"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	v2 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n  - name: adress\n    type: string\n    length: 100\n")
	changes, err := MigrateSchema(ctx, db, v2, false)
	if err != nil {
		t.Fatalf("v2: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != MigrateAddColumn || changes[0].Column != "adress" {
		t.Fatalf("o'zgarishlar: %+v", changes)
	}

	var title string
	var adress *string
	if err := db.QueryRowContext(ctx, "SELECT title, adress FROM catalog_items WHERE id = '11111111-1111-1111-1111-111111111111'").Scan(&title, &adress); err != nil {
		t.Fatalf("select: %v", err)
	}
	if title != "A" || adress != nil {
		t.Errorf("eski qator: title=%q adress=%v (adress NULL bo'lishi kerak)", title, adress)
	}
	// Yangi yozuv YANGI ustunni to'ldirishi mumkin.
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, adress, deleted, version, created_at, updated_at) VALUES ('22222222-2222-2222-2222-222222222222', 'B', 'Toshkent', false, 1, now(), now())"); err != nil {
		t.Fatalf("insert2: %v", err)
	}
}

func TestIntegration_MigrateSchema_RenameByID_PreservesData(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	v1 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: manzil\n    id: addr-2026\n    type: string\n    length: 100\n")
	if _, err := MigrateSchema(ctx, db, v1, false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, manzil, deleted, version, created_at, updated_at) VALUES ('11111111-1111-1111-1111-111111111111', 'Toshkent', false, 1, now(), now())"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	v2 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: adress\n    id: addr-2026\n    type: string\n    length: 100\n")
	changes, err := MigrateSchema(ctx, db, v2, false)
	if err != nil {
		t.Fatalf("v2 (rename): %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != MigrateRenameColumn || changes[0].From != "manzil" || changes[0].Column != "adress" {
		t.Fatalf("o'zgarishlar: %+v", changes)
	}
	var adress string
	if err := db.QueryRowContext(ctx, "SELECT adress FROM catalog_items WHERE id = '11111111-1111-1111-1111-111111111111'").Scan(&adress); err != nil {
		t.Fatalf("rename'dan keyin select (eski ustun nomi endi ishlamasligi kerak): %v", err)
	}
	if adress != "Toshkent" {
		t.Errorf("MA'LUMOT saqlanishi kerak edi, olingani: %q", adress)
	}

	// Uchinchi marta nomi o'zgarsa — YANA rename (zanjir), ma'lumot davom saqlanadi.
	v3 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: address2\n    id: addr-2026\n    type: string\n    length: 100\n")
	if _, err := MigrateSchema(ctx, db, v3, false); err != nil {
		t.Fatalf("v3: %v", err)
	}
	var addr2 string
	if err := db.QueryRowContext(ctx, "SELECT address2 FROM catalog_items WHERE id = '11111111-1111-1111-1111-111111111111'").Scan(&addr2); err != nil || addr2 != "Toshkent" {
		t.Errorf("zanjirli rename: %v %q", err, addr2)
	}
}

func TestIntegration_MigrateSchema_DryRun(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	reg := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n")

	changes, err := MigrateSchema(ctx, db, reg, true)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != MigrateCreateTable {
		t.Fatalf("dry-run rejasi: %+v", changes)
	}
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_name = 'catalog_items')").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Error("dry-run HECH NARSA saqlamasligi kerak, lekin jadval yaratilgan")
	}
}

func TestIntegration_MigrateSchema_RenameConflict(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	v1 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: manzil\n    id: addr-2026\n    type: string\n    length: 100\n")
	if _, err := MigrateSchema(ctx, db, v1, false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	// Qo'lda: ikkalasi ham bor bo'lib qolgan holatni simulyatsiya qilamiz.
	if _, err := db.ExecContext(ctx, "ALTER TABLE catalog_items ADD COLUMN adress TEXT;"); err != nil {
		t.Fatal(err)
	}
	v2 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: adress\n    id: addr-2026\n    type: string\n    length: 100\n")
	if _, err := MigrateSchema(ctx, db, v2, false); err == nil || !strings.Contains(err.Error(), "qo'lda hal qilinsin") {
		t.Errorf("ziddiyat xatosi kutilgandi: %v", err)
	}
}

func TestIntegration_MigrateSchema_Document_NewTabularSection(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	docSchema := func(withRows string) *metadata.SchemaRegistry {
		reg, err := metadata.LoadFS(fstest.MapFS{"documents/sale.yaml": &fstest.MapFile{Data: []byte(
			"kind: document\nname: Sale\nheader:\n  - name: note\n    type: string\n    length: 50\n" + withRows)}}, ".")
		if err != nil {
			t.Fatalf("sxema: %v", err)
		}
		return reg
	}
	v1 := docSchema("")
	changes, err := MigrateSchema(ctx, db, v1, false)
	if err != nil {
		t.Fatalf("v1: %v", err)
	}
	if len(changes) != 1 || changes[0].Table != "document_sale" {
		t.Fatalf("v1 o'zgarishlar: %+v", changes)
	}

	v2 := docSchema("tabular_sections:\n  rows:\n    - name: note2\n      type: string\n      length: 20\n")
	changes2, err := MigrateSchema(ctx, db, v2, false)
	if err != nil {
		t.Fatalf("v2: %v", err)
	}
	found := false
	for _, c := range changes2 {
		if c.Kind == MigrateCreateTable && strings.Contains(c.Table, "rows") {
			found = true
		}
	}
	if !found {
		t.Fatalf("yangi tabel qism jadvali yaratilishi kerak edi: %+v", changes2)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO document_sale (id, note, posted, deleted, version, created_at, updated_at) VALUES ('11111111-1111-1111-1111-111111111111', 'x', false, false, 1, now(), now())"); err != nil {
		t.Fatalf("header insert: %v", err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO document_sale_rows (doc_id, line_no, note2) VALUES ('11111111-1111-1111-1111-111111111111', 1, 'y')"); err != nil {
		t.Fatalf("section insert: %v", err)
	}
}
