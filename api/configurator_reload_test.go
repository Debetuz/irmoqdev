package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Konfigurator "Play" — issiq qayta yuklash (2026-09-24): xavfsiz o'zgarish
// DARHOL kuchga kiradi, baza shaklini o'zgartiradigan o'zgarish RAD etiladi.

func TestConfiguratorReload(t *testing.T) {
	ts, dir := testConfiguratorServer(t)

	reload := func() (int, map[string]any) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil)
		return resp.StatusCode, body
	}

	// O'zgarishsiz — 200, "changed": false.
	if code, body := reload(); code != http.StatusOK || body["changed"] != false {
		t.Fatalf("o'zgarishsiz: %d %v", code, body)
	}

	// Xavfsiz o'zgarish (hisobot sarlavhasi — bazaga tegmaydi): darhol ko'rinadi.
	rep := filepath.Join(dir, "reports", "item_prices.yaml")
	raw, err := os.ReadFile(rep)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rep, []byte(strings.Replace(string(raw), "title: ", "title: YANGI ", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, body := reload(); code != http.StatusOK || body["changed"] != true {
		t.Fatalf("xavfsiz o'zgarish: %d %v", code, body)
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	got := ""
	for _, r := range meta["reports"].([]any) {
		if m := r.(map[string]any); m["name"] == "ItemPrices" {
			got, _ = m["title"].(string)
		}
	}
	if !strings.HasPrefix(got, "YANGI ") {
		t.Errorf("qayta yuklashdan keyin yangi sarlavha kutilgandi: %q", got)
	}

	// Catalog'ga yangi maydon (2026-09-26'dan beri MIGRATSIYA qilinadi, endi
	// 409 EMAS) — darhol ko'rinadi, ustun haqiqiy bazada ham bor.
	cat := filepath.Join(dir, "catalogs", "units.yaml")
	rawCat, err := os.ReadFile(cat)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cat, append(rawCat, []byte("  - name: note\n    type: string\n    length: 30\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	code, body := reload()
	if code != http.StatusOK || body["changed"] != true {
		t.Fatalf("catalog'ga yangi maydon migratsiya bilan qabul qilinishi kerak: %d %v", code, body)
	}
	if migrated, _ := body["migrated"].(float64); migrated < 1 {
		t.Errorf("migrated soni >=1 kutilgandi: %v", body["migrated"])
	}
	note, _ := body["note"].(string)
	if !strings.Contains(note, "ADD COLUMN") && !strings.Contains(note, "note") {
		t.Errorf("note migratsiya tafsilotini o'z ichiga olishi kerak: %q", note)
	}
	_, meta = doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	found := false
	for _, c := range meta["catalogs"].([]any) {
		if m := c.(map[string]any); m["name"] == "Units" {
			for _, f := range m["fields"].([]any) {
				if f.(map[string]any)["name"] == "note" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Error("migratsiya qilingan maydon reyestrda ko'rinishi kerak")
	}

	// Register'ga yangi resurs-ustun qo'shish (2026-10-08) — endi migratsiya (ADD COLUMN); ustunni OLIB TASHLASH hamon 409.
	reg := filepath.Join(dir, "registers", "stock.yaml")
	rawReg, err := os.ReadFile(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reg, append(rawReg, []byte("  - name: batch\n    type: decimal\n    precision: 18\n    scale: 3\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	code, body = reload()
	if code != http.StatusOK {
		t.Fatalf("register'ga yangi ustun migratsiya bo'lishi kerak: %d %v", code, body)
	}
	if err := os.WriteFile(reg, rawReg, 0o644); err != nil {
		t.Fatal(err)
	}
	code, body = reload()
	if code != http.StatusConflict || body["code"] != "schema_db_change" {
		t.Fatalf("register ustunini olib tashlash 409 bo'lishi kerak: %d %v", code, body)
	}
	// allow_destructive bilan esa ustun O'CHIRILADI (2026-10-08).
	resp, dbody := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", map[string]any{"allow_destructive": true})
	if resp.StatusCode != http.StatusOK || !strings.Contains(dbody["note"].(string), "O'CHIRILDI") {
		t.Fatalf("allow_destructive: %d %v", resp.StatusCode, dbody)
	}

	// Noto'g'ri sxema — 400, reyestr o'zgarmaydi.
	if err := os.WriteFile(cat, []byte("kind: catalog\nname: Units\nattributes: [[["), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, body := reload(); code != http.StatusBadRequest {
		t.Fatalf("noto'g'ri sxema: %d %v", code, body)
	}
	_, meta = doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if len(meta["catalogs"].([]any)) == 0 {
		t.Error("noto'g'ri sxemadan keyin ham eski reyestr ishlashi kerak")
	}
}

func TestConfiguratorReload_Disabled(t *testing.T) {
	ts := testServerSQLiteDemo(t, fixedNow) // SchemaDir yo'q (go:embed/vaqtinchalik)
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil)
	if resp.StatusCode != http.StatusNotImplemented || body["code"] != "configurator_disabled" {
		t.Fatalf("SchemaDir'siz 501 kutilgandi: %d %v", resp.StatusCode, body)
	}
}
