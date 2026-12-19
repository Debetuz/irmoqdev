package postgres

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Sxemadan olib taşlangan maydon (2026-12-19) - sqlite/migrate_orphan_test.go bilan bir xil ssenariy.
func TestIntegration_MigrateSchema_RemovedFieldKeepsDataAndAllowsInsert(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	load := func(cat string) *metadata.SchemaRegistry {
		doc := "kind: document\nname: Sale\nheader:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n"
		r, err := metadata.LoadFS(fstest.MapFS{
			"catalogs/items.yaml": &fstest.MapFile{Data: []byte(cat)},
			"documents/sale.yaml": &fstest.MapFile{Data: []byte(doc)},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	v1 := load("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n  - name: note\n    type: string\n    length: 50\n")
	v2 := load("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n")
	if _, err := MigrateSchema(ctx, db, v1, false); err != nil {
		t.Fatalf("v1: %v", err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, note) VALUES ('00000000-0000-0000-0000-00000000000a', 'A', 'eski izoh')"); err != nil {
		t.Fatalf("v1 insert: %v", err)
	}
	changes, err := MigrateSchema(ctx, db, v2, false)
	if err != nil {
		t.Fatalf("v2: %v", err)
	}
	if len(changes) != 1 || changes[0].Kind != MigrateRelaxColumn || changes[0].Column != "note" {
		t.Fatalf("o'zgarishlar: %+v", changes)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title) VALUES ('00000000-0000-0000-0000-00000000000b', 'B')"); err != nil {
		t.Fatalf("v2 insert (note'siz): %v", err)
	}
	var note string
	if err := db.QueryRowContext(ctx, "SELECT note FROM catalog_items WHERE title = 'A'").Scan(&note); err != nil || note != "eski izoh" {
		t.Fatalf("eski qiymat: %q, %v", note, err)
	}
	if again, err := MigrateSchema(ctx, db, v2, false); err != nil || len(again) != 0 {
		t.Fatalf("takror: %+v, %v", again, err)
	}
}
