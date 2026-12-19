package sqlite

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tekşiruv M9 (2026-12-20): maʼlumotnoma qayta nomlansa migratsiya yangi böş jadval yaratadi, eski maʼlumot köçmaydi -
// endi bu jim emas: hisobotda eski jadval yozuvlari soni bilan ogohlantiriş.
func TestSQLite_MigrateSchema_RenamedCatalogWarns(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	load := func(name string) *metadata.SchemaRegistry {
		r, err := metadata.LoadFS(fstest.MapFS{"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: " + name + "\nattributes:\n  - name: title\n    type: string\n    length: 50\n")}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if _, err := MigrateSchema(ctx, e, load("Items"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, deleted, version, created_at, updated_at) VALUES ('a','A',0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	cs, err := MigrateSchema(ctx, e, load("Goods"), false)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range cs {
		if c.Kind == MigrateOrphanTable && c.Table == "catalog_items" && c.To == "1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("ogohlantiriş yöq: %+v", cs)
	}
}
