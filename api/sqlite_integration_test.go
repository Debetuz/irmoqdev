package api

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// SQLite backend bilan uchidan-uchiga (Bosqich C, 2026-09-14): xuddi shu API
// ssenariylari (Postgres testlari bilan UMUMIY run… funksiyalari) ikkinchi
// backend ustida — `posting` va `document` paketlari storage.Engine
// interfeysi orqali haqiqatan backend'dan mustaqil ishlashini tasdiqlaydi.
// Tashqi server kerak emas: testlar HAR DOIM ishlaydi.

func testServerSQLite(t *testing.T) *httptest.Server {
	t.Helper()
	ctx := context.Background()
	reg := testAPISchema(t)
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "irmoq.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatalf("sqlite.GenerateDDL: %v", err)
	}
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatalf("sqlite.ApplyDDL: %v", err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg); err != nil {
		t.Fatalf("sqlite.SeedAllChartsOfAccounts: %v", err)
	}

	ts := httptest.NewServer(NewServer(reg, eng).Routes())
	t.Cleanup(ts.Close)
	return ts
}

func TestSQLite_CatalogCRUD(t *testing.T) { runCatalogCRUD(t, testServerSQLite(t)) }

func TestSQLite_DocumentFullLifecycle(t *testing.T) {
	runDocumentFullLifecycle(t, testServerSQLite(t))
}

func TestSQLite_DocumentUpdate(t *testing.T) { runDocumentUpdate(t, testServerSQLite(t)) }

func TestSQLite_CatalogList_Pagination(t *testing.T) {
	runCatalogListPagination(t, testServerSQLite(t))
}

func TestSQLite_RegisterAndLedgerFind_Pagination(t *testing.T) {
	runRegisterAndLedgerFindPagination(t, testServerSQLite(t))
}
