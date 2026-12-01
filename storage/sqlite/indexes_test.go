package sqlite

import (
	"context"
	"path/filepath"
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
