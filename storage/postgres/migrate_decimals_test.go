package postgres

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Tekşiruv H8 (2026-12-20): SQLite'dagi TestSQLite_MigrateSchema_DecimalScale ning PostgreSQL tengdoşi.
func TestIntegration_MigrateSchema_DecimalScale(t *testing.T) {
	db := testDB(t)
	emptyDB(t, db)
	ctx := context.Background()
	load := func(scale string) *metadata.SchemaRegistry {
		t.Helper()
		reg, err := metadata.LoadFS(fstest.MapFS{
			"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n" +
				"  - {name: price, type: decimal, precision: 18, scale: " + scale + "}\n")},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	price := func(id string) string {
		t.Helper()
		var v string
		if err := db.QueryRowContext(ctx, "SELECT price::text FROM catalog_items WHERE id = $1", id).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	const a, b = "00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"
	if _, err := MigrateSchema(ctx, db, load("2"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, price) VALUES ($1, 'A', 1.23)", a); err != nil {
		t.Fatal(err)
	}
	changes, err := MigrateSchema(ctx, db, load("4"), false)
	if err != nil || len(changes) != 1 || changes[0].Kind != MigrateRetypeColumn {
		t.Fatalf("v2: %v %+v", err, changes)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, price) VALUES ($1, 'B', 1.2345)", b); err != nil {
		t.Fatal(err)
	}
	if got := price(b); got != "1.2345" {
		t.Fatalf("yangi qiymat yaxlitlandi: %s", got)
	}
	if got := price(a); got != "1.2300" {
		t.Fatalf("eski qiymat: %s", got)
	}
	_, err = MigrateSchema(ctx, db, load("2"), false)
	if err == nil || !strings.Contains(err.Error(), "catalog_items.price") || !strings.Contains(err.Error(), "1 ta qiymat") {
		t.Fatalf("sig'maydigan qiymat bilan kamaytiriş rad etilişi kerak edi: %v", err)
	}
	if got := price(b); got != "1.2345" {
		t.Fatalf("rad etilgandan keyin: %s", got)
	}
	if _, err := db.ExecContext(ctx, "UPDATE catalog_items SET price = 1.23 WHERE id = $1", b); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, db, load("2"), false); err != nil {
		t.Fatalf("sig'adigan qiymatlar bilan: %v", err)
	}
	if got := price(b); got != "1.23" {
		t.Fatalf("kamaytirişdan keyin: %s", got)
	}
}
