package sqlite

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tekşiruv M8 (2026-12-20): sxemadan olib taşlangan maydonning `id:` i keyin boşqa (yangi) maydonga berilsa, eski
// maʼlumot unga yopişmasligi kerak - xaritadagi eskirgan yozuv olib taşlanmasdi.
func TestSQLite_MigrateSchema_ReusedFieldIDStartsEmpty(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	load := func(attrs string) *metadata.SchemaRegistry {
		r, err := metadata.LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n" + attrs)}}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if _, err := MigrateSchema(ctx, e, load("  - name: note\n    id: n1\n    type: string\n    length: 50\n"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, note, deleted, version, created_at, updated_at) VALUES ('a','A','maxfiy',0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, e, load(""), false); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, e, load("  - name: memo\n    id: n1\n    type: string\n    length: 50\n"), false); err != nil {
		t.Fatal(err)
	}
	var memo *string
	if err := e.db.QueryRowContext(ctx, "SELECT memo FROM catalog_items WHERE id='a'").Scan(&memo); err != nil {
		t.Fatal(err)
	}
	if memo != nil {
		t.Fatalf("yangi maydonga eski maʼlumot yopişdi: %q", *memo)
	}
}
