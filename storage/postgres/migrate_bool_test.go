package postgres

import (
	"context"
	"testing"
)

// Tekşiruv M3 (2026-12-20): keyin qöşilgan bool rekvizit va `hierarchical: true` eski qatorlarda false oladi.
func TestIntegration_MigrateSchema_AddedBoolIsFalseInOldRows(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	if _, err := MigrateSchema(ctx, db, migSchema(t, "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, deleted, version, created_at, updated_at) VALUES ('11111111-1111-1111-1111-111111111111', 'A', false, 1, now(), now())"); err != nil {
		t.Fatal(err)
	}
	next := migSchema(t, "kind: catalog\nname: Items\nhierarchical: true\nattributes:\n  - name: title\n    type: string\n    length: 50\n  - name: archived\n    type: bool\n")
	if _, err := MigrateSchema(ctx, db, next, false); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM catalog_items WHERE archived = false AND is_group = false").Scan(&n); err != nil || n != 1 {
		t.Fatalf("eski qator false emas: %d %v", n, err)
	}
}
