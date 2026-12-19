package sqlite

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Sxemadan olib taşlangan maydon (2026-12-19): buzuvçi rejimsiz migratsiya ustunni maʼlumoti bilan saqlaydi, lekin
// NOT NULL çeklovini olib taşlaydi - aks holda yangi yozuv şu ustunni körsatmagani uçun rad etilardi (OneBase bilan
// bir xil qoida: ustun "osirotevşaya", lekin yozuvni buzmaydi).

func orphanSchema(t *testing.T, catalogYAML string) *metadata.SchemaRegistry {
	t.Helper()
	doc := "kind: document\nname: Sale\nheader:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(catalogYAML)},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(doc)},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func tableIndexes(t *testing.T, e *Engine, table string) map[string]string {
	t.Helper()
	rows, err := e.db.Query("SELECT name, sql FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND sql IS NOT NULL", table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var n, s string
		if err := rows.Scan(&n, &s); err != nil {
			t.Fatal(err)
		}
		out[n] = s
	}
	return out
}

func TestSQLite_MigrateSchema_RemovedFieldKeepsDataAndAllowsInsert(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	v1 := orphanSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n  - name: note\n    type: string\n    length: 50\nindexes:\n  - fields: [title]\n")
	if _, err := MigrateSchema(ctx, e, v1, false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	if err := e.Insert(ctx, storage.Record{Table: "catalog_items", ID: "a", Fields: map[string]any{"title": "A", "note": "eski izoh"}}); err != nil {
		t.Fatalf("v1 insert: %v", err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO document_sale (id, item, posted, deleted, version, created_at, updated_at) VALUES ('d1', 'a', 0, 0, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')"); err != nil {
		t.Fatalf("hujjat: %v", err)
	}
	idxBefore := tableIndexes(t, e, "catalog_items")

	// v2: note olib taşlandi.
	v2 := orphanSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\nindexes:\n  - fields: [title]\n")
	changes, err := MigrateSchema(ctx, e, v2, false)
	if err != nil {
		t.Fatalf("v2: %v", err)
	}
	var relaxed bool
	for _, c := range changes {
		if c.Kind == MigrateRelaxColumn && c.Table == "catalog_items" && c.Column == "note" {
			relaxed = true
		}
		if c.Kind == MigrateDropColumn {
			t.Fatalf("buzuvçi rejimsiz ustun öçirildi: %+v", c)
		}
	}
	if !relaxed {
		t.Fatalf("note ustuni NULL qabul qiladigan qilinmadi: %+v", changes)
	}

	// Yangi yozuv note'siz qöşiladi.
	if err := e.Insert(ctx, storage.Record{Table: "catalog_items", ID: "b", Fields: map[string]any{"title": "B"}}); err != nil {
		t.Fatalf("v2 insert (note'siz): %v", err)
	}
	// Eski qiymat saqlangan.
	var note string
	if err := e.db.QueryRowContext(ctx, "SELECT note FROM catalog_items WHERE id = 'a'").Scan(&note); err != nil || note != "eski izoh" {
		t.Fatalf("eski qiymat: %q, %v", note, err)
	}
	// Indekslar va taşqi kalitlar butun.
	if got := tableIndexes(t, e, "catalog_items"); len(got) != len(idxBefore) {
		t.Errorf("indekslar: oldin %v, keyin %v", idxBefore, got)
	}
	rows, err := e.db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Errorf("taşqi kalit yaxlitligi buzildi")
	}
	rows.Close()
	var fkOn int
	if err := e.db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fkOn); err != nil || fkOn != 1 {
		t.Errorf("foreign_keys qayta yoqilmagan: %d, %v", fkOn, err)
	}

	// Takroriy migratsiya hech narsa özgartirmaydi.
	again, err := MigrateSchema(ctx, e, v2, false)
	if err != nil {
		t.Fatalf("takror: %v", err)
	}
	if len(again) != 0 {
		t.Errorf("takroriy migratsiyada özgariş: %+v", again)
	}
	// Maydon qaytarilsa eski qiymat yana körinadi.
	if _, err := MigrateSchema(ctx, e, v1, false); err != nil {
		t.Fatalf("v1 qayta: %v", err)
	}
	recs, err := e.Find(ctx, storage.Query{Table: "catalog_items", Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: "a"}}})
	if err != nil || len(recs) != 1 || recs[0].Fields["note"] != "eski izoh" {
		t.Fatalf("qaytarilgan maydon: %+v, %v", recs, err)
	}
}

func TestRelaxNotNull_OnlyNamedColumnsTopLevel(t *testing.T) {
	stmt := "CREATE TABLE t (\n  id TEXT NOT NULL,\n  note VARCHAR(20) NOT NULL CHECK (note IS NOT NULL OR id <> 'x'),\n  \"Qty\" TEXT NOT NULL DEFAULT '0',\n  PRIMARY KEY (id)\n)"
	got, err := relaxNotNull(stmt, []string{"note", "qty"})
	if err != nil {
		t.Fatal(err)
	}
	want := "CREATE TABLE t (\n  id TEXT NOT NULL,\n  note VARCHAR(20) CHECK (note IS NOT NULL OR id <> 'x'),\n  \"Qty\" TEXT DEFAULT '0',\n  PRIMARY KEY (id)\n)"
	if got != want {
		t.Fatalf("\n got: %s\nwant: %s", got, want)
	}
	if _, err := relaxNotNull(stmt, []string{"missing"}); err == nil {
		t.Fatal("topilmagan ustun xato berişi kerak")
	}
}
