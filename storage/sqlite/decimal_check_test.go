package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Decimal CHECK (2026-09-19): kanonik shakldagi qiymat o'tadi, aralash shkala va
// yaroqsiz matn rad etiladi — aks holda aniq yig'indi (nuqtani olib tashlash)
// jim noto'g'ri chiqardi.
func TestDecimalCheck_AcceptsCanonicalRejectsOthers(t *testing.T) {
	cases := []struct {
		scale int
		val   any
		ok    bool
	}{
		{2, "10.50", true}, {2, "-10.50", true}, {2, "0.00", true}, {2, "007.05", true},
		{2, "10.5", false}, {2, "10.500", false}, {2, "10", false}, {2, ".50", false},
		{2, "-.50", false}, {2, "1e5", false}, {2, "abc", false}, {2, "", false},
		{2, " 10.50", false}, {2, "10.50 ", false}, {2, "1,50", false}, {2, "--1.50", false},
		{2, "1-0.50", false}, {2, "1.0.50", false}, {2, "+1.50", false}, {2, nil, true},
		{3, "-2.500", true}, {3, "2.50", false},
		{0, "42", true}, {0, "-42", true}, {0, "42.0", false}, {0, "4.2", false}, {0, "", false},
	}
	e, err := Open(filepath.Join(testutil.TempDir(t), "chk.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ctx := context.Background()
	for i, c := range cases {
		table := fmt.Sprintf("t%d", i)
		ddl := fmt.Sprintf("CREATE TABLE %s (v DECIMAL_TEXT(18,%d) %s)", table, c.scale, sqliteDecimalCheck("v", c.scale))
		if _, err := e.DB().ExecContext(ctx, ddl); err != nil {
			t.Fatalf("%q: DDL: %v", ddl, err)
		}
		_, err := e.DB().ExecContext(ctx, "INSERT INTO "+table+" (v) VALUES (?)", c.val)
		if c.ok && err != nil {
			t.Errorf("scale=%d %#v: qabul qilinishi kerak edi: %v", c.scale, c.val, err)
		}
		if !c.ok && err == nil {
			t.Errorf("scale=%d %#v: rad etilishi kerak edi", c.scale, c.val)
		}
	}
}

// Har decimal ustunli jadval DDL'i CHECK olib chiqadi (fieldColumn — yagona joy).
func TestGenerateDDL_DecimalColumnsHaveCheck(t *testing.T) {
	reg := mustLoadDDLTestdata(t)
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, st := range ddl.CreateTables {
		if containsAll(st, "DECIMAL_TEXT(", "NOT GLOB '*[^0-9.-]*'") {
			found = true
		}
	}
	if !found {
		t.Error("decimal ustunli jadvalda CHECK topilmadi")
	}
}

func containsAll(s string, subs ...string) bool {
	for _, x := range subs {
		if !strings.Contains(s, x) {
			return false
		}
	}
	return true
}
