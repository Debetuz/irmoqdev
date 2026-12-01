package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Maydonlar muharriri (2026-10-08): ro'yxat almashtiriladi, mavjud maydonning id/synonyms kalitlari saqlanadi, xatoda fayl qaytadi.
func TestConfiguratorFields_RoundTrip(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	file := filepath.Join(dir, "processors", "bulk_items.yaml")
	if _, err := os.Stat(file); err != nil {
		t.Skip("demo sxemada BulkItems fayli yo'q")
	}
	url := ts.URL + "/api/v1/configurator/fields/processor/BulkItems"
	resp, body := doJSON(t, http.MethodGet, url, nil)
	if resp.StatusCode != http.StatusOK || body["key"] != "params" || len(body["fields"].([]any)) < 2 {
		t.Fatalf("GET: %d %v", resp.StatusCode, body)
	}
	fields := body["fields"].([]any)
	// Yangi maydon qo'shamiz, mavjudlari o'zgarishsiz qaytariladi.
	fields = append(fields, map[string]any{"name": "extra", "type": "string", "length": 40})
	resp, body = doJSON(t, http.MethodPut, url, map[string]any{"fields": fields})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}
	after, _ := os.ReadFile(file)
	if !strings.Contains(string(after), "extra") || !strings.Contains(string(after), "synonyms") || !strings.Contains(string(after), "script") {
		t.Errorf("yangi maydon, sinonimlar va skript saqlanishi kerak:\n%s", after)
	}
	// Ishlov skripti va sinonimlar.
	scriptText := "log(1)" + "\n"
	resp, body = doJSON(t, http.MethodPut, url, map[string]any{"fields": fields, "script_inline": scriptText, "synonyms": map[string]any{"ru": "Тест"}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT script: %d %v", resp.StatusCode, body)
	}
	_, body = doJSON(t, http.MethodGet, url, nil)
	if body["script_inline"] != scriptText || body["synonyms"].(map[string]any)["ru"] != "Тест" {
		t.Errorf("skript/sinonim: %v %v", body["script_inline"], body["synonyms"])
	}
	// Noma'lum tur — 400, fayl o'zgarmaydi.
	cur, _ := os.ReadFile(file)
	resp, _ = doJSON(t, http.MethodPut, url, map[string]any{"fields": []any{map[string]any{"name": "x", "type": "bogus"}}})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri tur: %d", resp.StatusCode)
	}
	if now, _ := os.ReadFile(file); string(now) != string(cur) {
		t.Error("xatoda fayl eski holatida qolishi kerak")
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/fields/role/X", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("qo'llab-quvvatlanmagan tur: %d", resp.StatusCode)
	}
}
