package postgres

import (
	"context"
	"testing"
)

// Tekşiruv M9 (2026-12-20): qayta nomlangan maʼlumotnomaning eski jadvali hisobotda ogohlantiriş bilan.
func TestIntegration_MigrateSchema_RenamedCatalogWarns(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	if _, err := MigrateSchema(ctx, db, migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, deleted, version, created_at, updated_at) VALUES ('11111111-1111-1111-1111-111111111111', 'A', false, 1, now(), now())"); err != nil {
		t.Fatal(err)
	}
	cs, err := MigrateSchema(ctx, db, migSchema(t, "kind: catalog\nname: Goods\nattributes:\n  - name: title\n    type: string\n    length: 50\n"), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		if c.Kind == MigrateOrphanTable && c.Table == "catalog_items" && c.To == "1" {
			return
		}
	}
	t.Fatalf("ogohlantiriş yöq: %+v", cs)
}
