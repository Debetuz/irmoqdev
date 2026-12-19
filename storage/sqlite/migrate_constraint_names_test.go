package sqlite

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Nomi CHECK / UNIQUE / CONSTRAINT / PRIMARY / FOREIGN sözi bilan boşlanadigan ustun (check_number, checked,
// unique_code ...) jadval çeklovi emas - ustun (2026-12-19: prefiks böyiça solishtiriş ularni yaşirardi).
func TestTableColumnDefs_ConstraintLikeNames(t *testing.T) {
	stmt := "CREATE TABLE t (\n" +
		"    id TEXT PRIMARY KEY,\n" +
		"    check_number TEXT NOT NULL,\n" +
		"    checked BOOLEAN NOT NULL,\n" +
		"    unique_code TEXT NOT NULL,\n" +
		"    constraint_note TEXT NOT NULL,\n" +
		"    primary_unit TEXT NOT NULL,\n" +
		"    foreign_name TEXT NOT NULL,\n" +
		"    amount DECIMAL_TEXT(18,2) NOT NULL CHECK (amount NOT GLOB '*[^0-9.-]*'),\n" +
		"    CHECK (amount <> ''),\n" +
		"    check(amount <> 'x'),\n" +
		"    UNIQUE (check_number),\n" +
		"    PRIMARY KEY (id),\n" +
		"    FOREIGN KEY (primary_unit) REFERENCES u(id),\n" +
		"    CONSTRAINT c1 CHECK (checked IN (0, 1))\n" +
		");"
	names, defs := TableColumnDefs(stmt)
	want := []string{"id", "check_number", "checked", "unique_code", "constraint_note", "primary_unit", "foreign_name", "amount"}
	if len(names) != len(want) {
		t.Fatalf("ustunlar: %v, kutilgan %v", names, want)
	}
	for i, n := range want {
		if names[i] != n {
			t.Fatalf("ustun %d: %q, kutilgan %q (hammasi: %v)", i, names[i], n, names)
		}
		if defs[n] == "" {
			t.Fatalf("%s ta'rifi yo'q", n)
		}
	}
}

// Buzuvçi migratsiya sxemada BOR `check_number` va `unique_code` ustunlarini öçirmasligi kerak.
func TestSQLite_MigrateSchema_Destructive_KeepsConstraintLikeColumns(t *testing.T) {
	e := openMigTestEngine(t)
	ctx := context.Background()
	reg, err := metadata.LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n" +
		"  - name: title\n    type: string\n    length: 50\n" +
		"  - name: check_number\n    type: string\n    length: 20\n" +
		"  - name: unique_code\n    type: string\n    length: 20\n" +
		"  - name: checked\n    type: bool\n")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSchema(ctx, e, reg, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO catalog_items (id, title, check_number, unique_code, checked, deleted, version, created_at, updated_at) "+
		"VALUES ('a','A','N-1','U-1',1,0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	cs, err := MigrateSchemaOpts(ctx, e, reg, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 0 {
		t.Fatalf("sxema o'zgarmagan, lekin buzuvchi migratsiya o'zgarish qildi: %+v", cs)
	}
	var num, code string
	if err := e.db.QueryRowContext(ctx, "SELECT check_number, unique_code FROM catalog_items WHERE id='a'").Scan(&num, &code); err != nil {
		t.Fatalf("ustunlar yo'qolgan: %v", err)
	}
	if num != "N-1" || code != "U-1" {
		t.Fatalf("qiymatlar: %q %q", num, code)
	}
}
