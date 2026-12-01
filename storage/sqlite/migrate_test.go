package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// Schema migratsiyasi (2026-09-26) — postgres/migrate_test.go bilan BIR XIL
// ssenariylar, boshqa backend. Qarang storage/sqlite/migrate.go.

func migSchema(t *testing.T, catalogYAML string) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(catalogYAML)}}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func openMigTestEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := Open(filepath.Join(testutil.TempDir(t), "mig.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func TestSQLite_MigrateSchema_NewTable(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	reg := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n")

	changes, err := MigrateSchema(ctx, e, reg, false)
	if err != nil {
		t.Fatalf("MigrateSchema: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != MigrateCreateTable || changes[0].Table != "catalog_items" {
		t.Fatalf("o'zgarishlar: %+v", changes)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, deleted, version, created_at, updated_at) VALUES ('a', 'A', 0, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	changes2, err := MigrateSchema(ctx, e, reg, false)
	if err != nil {
		t.Fatalf("2-chaqiruv: %v", err)
	}
	if len(changes2) != 0 {
		t.Errorf("o'zgarishsiz qayta chaqiruvda o'zgarish bo'lmasligi kerak: %+v", changes2)
	}
}

func TestSQLite_MigrateSchema_AddColumn(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	v1 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n")
	if _, err := MigrateSchema(ctx, e, v1, false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, deleted, version, created_at, updated_at) VALUES ('a', 'A', 0, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	v2 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n  - name: adress\n    type: string\n    length: 100\n")
	changes, err := MigrateSchema(ctx, e, v2, false)
	if err != nil {
		t.Fatalf("v2: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != MigrateAddColumn || changes[0].Column != "adress" {
		t.Fatalf("o'zgarishlar: %+v", changes)
	}

	var title string
	var adress *string
	if err := e.db.QueryRowContext(ctx, "SELECT title, adress FROM catalog_items WHERE id = 'a'").Scan(&title, &adress); err != nil {
		t.Fatalf("select: %v", err)
	}
	if title != "A" || adress != nil {
		t.Errorf("eski qator: title=%q adress=%v (adress NULL bo'lishi kerak)", title, adress)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, adress, deleted, version, created_at, updated_at) VALUES ('b', 'B', 'Toshkent', 0, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatalf("insert2: %v", err)
	}

	// Engine keshi yangilangan: to'g'ridan-to'g'ri Insert/Find (decimal/tur
	// yo'li) yangi ustunni ko'rishi kerak — bu keshni migratsiya tozalagani
	// uchun ishlaydi (qarang migrate.go, MigrateSchema oxiri).
	cols, err := e.tableColumns(ctx, e.db, "catalog_items")
	if err != nil {
		t.Fatalf("tableColumns: %v", err)
	}
	if _, ok := cols["adress"]; !ok {
		t.Errorf("kesh yangilanmagan: %v", cols)
	}
}

func TestSQLite_MigrateSchema_RenameByID_PreservesData(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	v1 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: manzil\n    id: addr-2026\n    type: string\n    length: 100\n")
	if _, err := MigrateSchema(ctx, e, v1, false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, manzil, deleted, version, created_at, updated_at) VALUES ('a', 'Toshkent', 0, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	v2 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: adress\n    id: addr-2026\n    type: string\n    length: 100\n")
	changes, err := MigrateSchema(ctx, e, v2, false)
	if err != nil {
		t.Fatalf("v2 (rename): %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != MigrateRenameColumn || changes[0].From != "manzil" || changes[0].Column != "adress" {
		t.Fatalf("o'zgarishlar: %+v", changes)
	}
	var adress string
	if err := e.db.QueryRowContext(ctx, "SELECT adress FROM catalog_items WHERE id = 'a'").Scan(&adress); err != nil {
		t.Fatalf("rename'dan keyin select: %v", err)
	}
	if adress != "Toshkent" {
		t.Errorf("MA'LUMOT saqlanishi kerak edi, olingani: %q", adress)
	}
}

func TestSQLite_MigrateSchema_DryRun(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	reg := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n")

	changes, err := MigrateSchema(ctx, e, reg, true)
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != MigrateCreateTable {
		t.Fatalf("dry-run rejasi: %+v", changes)
	}
	exists, err := tableExists(ctx, mustBeginTx(t, e), "catalog_items")
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Error("dry-run HECH NARSA saqlamasligi kerak, lekin jadval yaratilgan")
	}
}

func TestSQLite_MigrateSchema_RenameConflict(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	v1 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: manzil\n    id: addr-2026\n    type: string\n    length: 100\n")
	if _, err := MigrateSchema(ctx, e, v1, false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	if _, err := e.db.ExecContext(ctx, "ALTER TABLE catalog_items ADD COLUMN adress TEXT;"); err != nil {
		t.Fatal(err)
	}
	v2 := migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: adress\n    id: addr-2026\n    type: string\n    length: 100\n")
	if _, err := MigrateSchema(ctx, e, v2, false); err == nil || !strings.Contains(err.Error(), "qo'lda hal qilinsin") {
		t.Errorf("ziddiyat xatosi kutilgandi: %v", err)
	}
}

func TestSQLite_MigrateSchema_Document_NewTabularSection(t *testing.T) {
	e := openMigTestEngine(t)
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
	if _, err := MigrateSchema(ctx, e, v1, false); err != nil {
		t.Fatalf("v1: %v", err)
	}

	v2 := docSchema("tabular_sections:\n  rows:\n    - name: note2\n      type: string\n      length: 20\n")
	changes2, err := MigrateSchema(ctx, e, v2, false)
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
	if _, err := e.db.ExecContext(ctx, "INSERT INTO document_sale (id, note, posted, deleted, version, created_at, updated_at) VALUES ('a', 'x', 0, 0, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatalf("header insert: %v", err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO document_sale_rows (doc_id, line_no, note2) VALUES ('a', 1, 'y')"); err != nil {
		t.Fatalf("section insert: %v", err)
	}
}

func mustBeginTx(t *testing.T, e *Engine) *sql.Tx {
	t.Helper()
	tx, err := e.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}
