package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tekşiruv H8 (2026-12-20): Konfigurator "▶" bilan maʼlumotnoma maydonining aniqligi 2 -> 4 qilinsa, yangi qiymat
// yaxlitlanmasdan saqlanadi. Avval "▶" ötardi, lekin ustun eski turda qolib, "1.2345" jim "1.23" bölardi.
func TestConfiguratorReload_DecimalScaleWidened(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "catalogs", "items.yaml")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	was := strings.ReplaceAll(string(raw), "\r\n", "\n") // Windows'da git faylni CRLF bilan çiqaradi (core.autocrlf)
	src := strings.Replace(was, "    precision: 18\n    scale: 2\n", "    precision: 18\n    scale: 4\n", 1)
	if src == was {
		t.Fatal("namuna sxemada price aniqligi topilmadi")
	}
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reload: %d %v", resp.StatusCode, body)
	}
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "X", "unit": unit["id"], "price": "1.2345"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("yaratiş: %d %v", resp.StatusCode, b)
	}
	_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items/"+b["id"].(string), nil)
	if p, _ := got["price"].(string); p != "1.2345" {
		t.Fatalf("narx yaxlitlandi: %v", got["price"])
	}
}
