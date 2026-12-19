package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tekşiruv M1 (2026-12-20): "▶" baza migratsiyasini saqlagandan keyin indeks takrorlari tufayli rad etsa, baza yangi
// sxemada (ustun qayta nomlangan), server esa eski reyestrda qolar va har yozuv "noma'lum ustun" bilan yiqilardi.
// Endi migratsiya saqlangan bölsa yangi sxema qabul qilinadi, noyob indeks esa yoqilmay ogohlantiriş körsatiladi.
func TestConfiguratorReload_IndexDuplicatesAfterMigration(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	cat := filepath.Join(dir, "catalogs", "units.yaml")
	base, err := os.ReadFile(cat)
	if err != nil {
		t.Fatal(err)
	}
	write := func(extra string) {
		t.Helper()
		if err := os.WriteFile(cat, append(append([]byte{}, base...), []byte(extra)...), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reload := func() (int, map[string]any) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil)
		return resp.StatusCode, body
	}
	write("  - name: code\n    id: unit-code\n    type: string\n    length: 20\n")
	if code, body := reload(); code != http.StatusOK {
		t.Fatalf("code qöşiş: %d %v", code, body)
	}
	for _, title := range []string{"A", "B"} {
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": title, "code": "X"}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("element: %d %v", resp.StatusCode, b)
		}
	}
	write("  - name: sku\n    id: unit-code\n    type: string\n    length: 20\nindexes:\n  - {fields: [sku], unique: true}\n")
	code, body := reload()
	if code != http.StatusOK || body["changed"] != true || !strings.Contains(body["note"].(string), "sku") {
		t.Fatalf("migratsiyadan keyin yangi sxema qabul qilinişi kerak edi: %d %v", code, body)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "C", "sku": "Y"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("yangi ustun bilan yoziş: %d %v", resp.StatusCode, b)
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if p, _ := meta["index_problems"].([]any); len(p) == 0 {
		t.Fatalf("indeks muammosi körsatilişi kerak edi: %v", meta["index_problems"])
	}
}

// Buzuvçi rejim: tasdiqdan oldin nima özgarişi körsatiladi, tasdiqdan keyin SQLite'da avval zaxira olinadi.
func TestConfiguratorReload_DestructivePreviewAndBackup(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	reg := filepath.Join(dir, "registers", "stock.yaml")
	raw, err := os.ReadFile(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reg, []byte(strings.Replace(string(raw), "scale: 3", "scale: 2", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(body["error"].(string), "Buzuvçi rejimda bajariladi") || !strings.Contains(body["error"].(string), "quantity") {
		t.Fatalf("oldindan reja körsatilişi kerak edi: %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", map[string]any{"allow_destructive": true})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body["note"].(string), "before-destructive") {
		t.Fatalf("buzuvçi migratsiya va zaxira: %d %v", resp.StatusCode, body)
	}
}

// Tekşiruv M6 (2026-12-20): registr rekvizitini olib taşlaş xavfsiz - "▶" uni rad etmaydi (ustun maʼlumoti bilan
// saqlanadi); kalit ustunini olib taşlaş esa hamon rad etiladi.
func TestConfiguratorReload_RegisterAttributeRemoved(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	reg := filepath.Join(dir, "registers", "stock.yaml")
	raw, err := os.ReadFile(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reg, append(append([]byte{}, raw...), []byte("attributes:\n  - name: note\n    type: string\n    length: 30\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("rekvizit qöşiş: %d %v", resp.StatusCode, body)
	}
	if err := os.WriteFile(reg, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("rekvizitni olib taşlaş rad etilmasligi kerak edi: %d %v", resp.StatusCode, body)
	}
	// Kirim hujjati Stock'ga yozadi - olib taşlangan ustun yozuvga xalaqit bermaydi.
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	resp, it := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "A", "unit": unit["id"], "price": "1.00"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, it)
	}
	resp, rec := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{
		"header":   map[string]any{"supplier": demoCounterparty(t, ts, "K")},
		"sections": map[string]any{"rows": []map[string]any{{"item": it["id"], "quantity": "1.000", "price": "1.00"}}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("kirim: %d %v", resp.StatusCode, rec)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/"+rec["id"].(string)+"/post", map[string]any{"period": "2026-01-10T10:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ötkaziş: %d %v", resp.StatusCode, b)
	}
}
