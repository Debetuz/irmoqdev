package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// B66: e'lon qilingan indekslarni sinxronlash.
func TestSQLite_SyncIndexes(t *testing.T) {
	plain, withUnique := testutil.IndexSchemas(t)
	e, err := Open(filepath.Join(testutil.TempDir(t), "ix.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := GenerateDDL(plain)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyDDL(context.Background(), e.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	testutil.RunIndexSyncContract(t, e, CatalogTable("Parts"), plain, withUnique)
}

// O171: hujjat indeksi sana va jadval qismida; filtr uni haqiqatan işlatadi.
func TestSQLite_SyncIndexes_Section(t *testing.T) {
	plain, indexed := testutil.SectionIndexSchemas(t)
	e, err := Open(filepath.Join(testutil.TempDir(t), "ix.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := GenerateDDL(plain)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyDDL(context.Background(), e.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	column := func(q string) []string {
		rows, err := e.DB().Query(q)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return out
	}
	if _, err := e.SyncIndexes(context.Background(), indexed, false); err != nil {
		t.Fatal(err)
	}
	for table, where := range map[string]string{"document_sale": "buyer = 'a' ORDER BY date DESC", "document_sale_rows": "item = 'a'"} {
		q := "EXPLAIN QUERY PLAN SELECT * FROM " + table + " WHERE " + where
		var id, parent, notUsed int
		var detail string
		if err := e.DB().QueryRow(q).Scan(&id, &parent, &notUsed, &detail); err != nil || !strings.Contains(detail, "USING INDEX dix_") {
			t.Errorf("%s: indeks işlatilmadi: %q %v", table, detail, err)
		}
	}
	testutil.RunSectionIndexContract(t, e, plain, indexed, func() []string {
		return column("SELECT name || ' ' || tbl_name || substr(sql, instr(sql, ' (') + 1, length(sql)) FROM sqlite_master WHERE type = 'index' AND name LIKE 'dix%' ORDER BY 1")
	})
}
