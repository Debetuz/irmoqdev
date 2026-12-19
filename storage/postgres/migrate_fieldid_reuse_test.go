package postgres

import (
	"context"
	"testing"
)

// Tekşiruv M8 (2026-12-20): olib taşlangan maydonning `id:` i yangi maydonga berilsa, eski maʼlumot yopişmaydi.
func TestIntegration_MigrateSchema_ReusedFieldIDStartsEmpty(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	base := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n"
	if _, err := MigrateSchema(ctx, db, migSchema(t, base+"  - name: note\n    id: n1\n    type: string\n    length: 50\n"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, note, deleted, version, created_at, updated_at) VALUES ('11111111-1111-1111-1111-111111111111', 'A', 'maxfiy', false, 1, now(), now())"); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, db, migSchema(t, base), false); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, db, migSchema(t, base+"  - name: memo\n    id: n1\n    type: string\n    length: 50\n"), false); err != nil {
		t.Fatal(err)
	}
	var memo *string
	if err := db.QueryRowContext(ctx, "SELECT memo FROM catalog_items").Scan(&memo); err != nil {
		t.Fatal(err)
	}
	if memo != nil {
		t.Fatalf("yangi maydonga eski maʼlumot yopişdi: %q", *memo)
	}
}
