package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage/historytest"
)

// O'zgarishlar tarixi (2026-12-07): storage/historytest ssenariysi SQLite'da.
func TestSQLite_History(t *testing.T) {
	reg := historytest.Schema(t)
	e, err := Open(filepath.Join(testutil.TempDir(t), "hist.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if err := ApplyDDL(context.Background(), e.DB(), ddl.Statements()); err != nil {
		t.Fatalf("ApplyDDL: %v", err)
	}
	if err := e.ConfigureTotals(reg); err != nil {
		t.Fatalf("ConfigureTotals: %v", err)
	}
	historytest.Run(t, e, CatalogTable("Items"), CatalogTable("Units"), DocumentTable("Sale"), DocumentSectionTable("Sale", "rows"))
}
