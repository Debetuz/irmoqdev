package standalone

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

// B40 (2026-12-01): Savdo "Standart" nashrida ishlagan baza "Boshqaruv hisobi" nashri (qatlam) bilan
// ochilganda yangi baza talab qilinmaydi: hisoblar rejasi va buxgalteriya registri jadvallari
// migratsiya bilan qo'shiladi, rejaning hisoblari seed qilinadi, eski ma'lumot saqlanadi.
func TestRun_SavdoStandardToManagement(t *testing.T) {
	base := filepath.Join("..", "configs", "savdo")
	pro := filepath.Join("..", "configs", "savdo-boshqaruv")
	if _, err := os.Stat(filepath.Join(pro, "app_edition.yaml")); err != nil {
		t.Skip("pullik naşr qatlami (configs/savdo-boshqaruv) yo'q - yopiq repozitoriy")
	}
	standard := os.DirFS(base)
	management := metadata.NewOverlayFS(os.DirFS(base), os.DirFS(pro))
	dbPath := filepath.Join(testutil.TempDir(t), "savdo.db")

	url, stop := startApp(t, standard, dbPath)
	resp, err := http.Post(url+"/api/v1/catalogs/Units", "application/json", bytes.NewBufferString(`{"title":"dona"}`))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("Standart: Units yaratilmadi: %v %v", resp, err)
	}
	resp.Body.Close()
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	url, stop = startApp(t, management, dbPath)
	defer func() { _ = stop() }()
	get := func(path string) []byte {
		t.Helper()
		r, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", path, r.StatusCode, b)
		}
		return b
	}
	var units []map[string]any
	if err := json.Unmarshal(get("/api/v1/catalogs/Units"), &units); err != nil || len(units) != 1 {
		t.Fatalf("eski ma'lumot saqlanmadi: %v %v", units, err)
	}
	var accounts []map[string]any
	if err := json.Unmarshal(get("/api/v1/charts/Management"), &accounts); err != nil || len(accounts) == 0 {
		t.Fatalf("hisoblar rejasi seed qilinmadi: %v %v", accounts, err)
	}
	get("/api/v1/ledgers/Management")
}
