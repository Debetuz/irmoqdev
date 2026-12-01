package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/autobackup"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Avtomatik zaxira API (2026-12-01, B1): sozlanmagan -> configured=false; POST -> nusxa,
// keep_last bo'yicha rotatsiya; nusxa haqiqiy IRMOQ bazasi.
func TestSQLite_Backups(t *testing.T) {
	ts0 := testServerSQLiteSavdo(t)
	if resp, b := doJSON(t, http.MethodGet, ts0.URL+"/api/v1/backups", nil); resp.StatusCode != http.StatusOK || b["configured"] != false {
		t.Fatalf("sozlanmagan: %d %v", resp.StatusCode, b)
	}
	if resp, _ := doJSON(t, http.MethodPost, ts0.URL+"/api/v1/backups", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("sozlanmagan POST: %d", resp.StatusCode)
	}

	reg := savdoSchema(t)
	dir := testutil.TempDir(t)
	dbPath := filepath.Join(dir, "savdo.db")
	eng, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, _ := sqlite.GenerateDDL(reg)
	if err := sqlite.ApplyDDL(context.Background(), eng.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(reg, eng)
	srv.Backups = autobackup.ForSQLite(dbPath, &metadata.BackupDef{Every: 24 * time.Hour, KeepLast: 2}, nil)
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	for i := 0; i < 3; i++ {
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/backups", nil); resp.StatusCode != http.StatusOK || b["last_error"] != "" {
			t.Fatalf("POST %d: %d %v", i, resp.StatusCode, b)
		}
		time.Sleep(1100 * time.Millisecond) // fayl nomi soniyagacha
	}
	_, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/backups", nil)
	files := b["files"].([]any)
	if len(files) != 2 || b["dir"] != filepath.Join(dir, "backups") {
		t.Fatalf("fayllar: %v", b)
	}
	// Nusxa ochiladi va jadvallar bor.
	bk, err := sqlite.Open(filepath.Join(dir, "backups", files[0].(map[string]any)["name"].(string)))
	if err != nil {
		t.Fatalf("nusxa ochilmadi: %v", err)
	}
	defer bk.Close()
	var n int
	if err := bk.DB().QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table'").Scan(&n); err != nil || n == 0 {
		t.Errorf("nusxada jadval yo'q: %d %v", n, err)
	}
}
