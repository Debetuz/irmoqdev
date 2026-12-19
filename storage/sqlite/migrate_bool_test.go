package sqlite

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Tekşiruv M3 (2026-12-20): keyin qöşilgan bool rekvizit va `hierarchical: true` eski qatorlarda NULL qolib,
// `?archived=false` va `?is_group=false` filtrlaridan tuşib qolardi. Endi eski qatorlar false oladi.
func TestSQLite_MigrateSchema_AddedBoolIsFalseInOldRows(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	load := func(yaml string) *metadata.SchemaRegistry {
		r, err := metadata.LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(yaml)}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	base := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n"
	if _, err := MigrateSchema(ctx, e, load(base), false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, deleted, version, created_at, updated_at) VALUES ('a','A',0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	next := "kind: catalog\nname: Items\nhierarchical: true\nattributes:\n  - name: title\n    type: string\n    length: 50\n  - name: archived\n    type: bool\n"
	if _, err := MigrateSchema(ctx, e, load(next), false); err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"archived", "is_group"} {
		recs, err := e.Find(ctx, storage.Query{Table: "catalog_items", Where: []storage.Condition{{Column: col, Op: storage.OpEq, Value: false}}})
		if err != nil {
			t.Fatal(err)
		}
		if len(recs) != 1 {
			t.Errorf("%s=false: %d qator (1 kutilgan)", col, len(recs))
		}
	}
}
