package standalone

import (
	"bytes"
	"database/sql"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	_ "modernc.org/sqlite"
)

// Sxemadan olib taşlangan maydon (2026-12-19): dastur yangi relizda qayta işga tuşganda maydon ustuni maʼlumoti
// bilan saqlanadi va yangi element şu maydonsiz yaratiladi (avval NOT NULL çeklovi tufayli rad etilardi).
func TestRun_RemovedCatalogField_KeepsDataAndAllowsCreate(t *testing.T) {
	dbPath := filepath.Join(testutil.TempDir(t), "app.db")
	base, stop := startApp(t, itemsSchema(true), dbPath)
	resp, err := http.Post(base+"/api/v1/catalogs/Items", "application/json", bytes.NewBufferString(`{"title":"Noutbuk","code":"N-1"}`))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST (v1): %v %v", resp, err)
	}
	resp.Body.Close()
	if err := stop(); err != nil {
		t.Fatalf("töxtatiş: %v", err)
	}

	// v2: `code` maydoni olib taşlangan.
	base2, stop2 := startApp(t, itemsSchema(false), dbPath)
	resp, err = http.Post(base2+"/api/v1/catalogs/Items", "application/json", bytes.NewBufferString(`{"title":"Sichqoncha"}`))
	if err != nil {
		t.Fatalf("POST (v2): %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("maydon olib taşlangandan keyin element yaratilmadi: %d %s", resp.StatusCode, body)
	}
	if err := stop2(); err != nil {
		t.Fatalf("töxtatiş (v2): %v", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var code string
	if err := db.QueryRow("SELECT code FROM catalog_items WHERE title = 'Noutbuk'").Scan(&code); err != nil || code != "N-1" {
		t.Fatalf("eski qiymat saqlanmagan: %q, %v", code, err)
	}
}
