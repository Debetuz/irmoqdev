package postgres

import (
	"context"
	"slices"
	"testing"
)

// Yangi böş baza, faqat xizmat jadvali bor baza va tayyor baza farqlanadi; search_path'dagi keyingi sxema ham köriladi.
func TestIntegration_DataTables(t *testing.T) {
	db := testDB(t)
	db.SetMaxOpenConns(1) // SET search_path bitta ulanişda
	ctx := context.Background()
	reg := mustLoadIntegrationSchema(t)
	e := &Engine{db: db}
	list := func() []string {
		t.Helper()
		got, err := e.DataTables(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if _, err := db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public; CREATE TABLE irmoq_schema_fields (id TEXT)"); err != nil {
		t.Fatal(err)
	}
	if got := list(); len(got) != 0 {
		t.Fatalf("böş bazada jadvallar: %v", got)
	}
	freshSchema(t, db, reg)
	want, err := SchemaTables(reg)
	if err != nil || len(want) == 0 {
		t.Fatalf("SchemaTables: %v %v", want, err)
	}
	check := func(what string) {
		t.Helper()
		got := list()
		for _, n := range want {
			if !slices.Contains(got, n) {
				t.Errorf("%s: %s topilmadi", what, n)
			}
		}
	}
	check("tayyor baza")
	if _, err := db.Exec("DROP SCHEMA IF EXISTS dt_first CASCADE; CREATE SCHEMA dt_first; SET search_path = dt_first, public"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = db.Exec("RESET search_path; DROP SCHEMA dt_first CASCADE") }()
	check("search_path")
}
