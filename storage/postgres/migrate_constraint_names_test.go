package postgres

import "testing"

// Nomi CHECK / UNIQUE / CONSTRAINT sözi bilan boşlanadigan ustun jadval çeklovi emas (2026-12-19).
func TestTableColumnDefs_ConstraintLikeNames(t *testing.T) {
	stmt := "CREATE TABLE t (\n" +
		"    id UUID PRIMARY KEY,\n" +
		"    check_number VARCHAR(20) NOT NULL,\n" +
		"    checked BOOLEAN NOT NULL,\n" +
		"    unique_code VARCHAR(20) NOT NULL,\n" +
		"    constraint_note TEXT NOT NULL,\n" +
		"    kind VARCHAR(8) NOT NULL CHECK (kind IN ('a', 'b')),\n" +
		"    CHECK (kind <> ''),\n" +
		"    UNIQUE (check_number),\n" +
		"    PRIMARY KEY (id),\n" +
		"    CONSTRAINT c1 CHECK (checked)\n" +
		");"
	names, _ := TableColumnDefs(stmt)
	want := []string{"id", "check_number", "checked", "unique_code", "constraint_note", "kind"}
	if len(names) != len(want) {
		t.Fatalf("ustunlar: %v, kutilgan %v", names, want)
	}
	for i, n := range want {
		if names[i] != n {
			t.Fatalf("ustun %d: %q, kutilgan %q", i, names[i], n)
		}
	}
}
