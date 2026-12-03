package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Konfigurator xossalar oynasi (2026-12-03): "Основные" (sinonimlar) va hujjatning sarlavha va tabel qismlari maydonlari.
func TestConfiguratorObject_Synonyms(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	url := ts.URL + "/api/v1/configurator/object/document/Sale"
	resp, body := doJSON(t, http.MethodGet, url, nil)
	if resp.StatusCode != http.StatusOK || body["synonyms_supported"] != true || body["synonyms"].(map[string]any)["ru"] != "Продажа" {
		t.Fatalf("GET: %d %v", resp.StatusCode, body)
	}
	path := body["path"].(string)
	resp, body = doJSON(t, http.MethodPut, url, map[string]any{"synonyms": map[string]any{"ru": "Реализация", "en": "Sale", "uz-Cyrl": ""}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %v", resp.StatusCode, body)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path)))
	text := string(raw)
	if !strings.Contains(text, "Реализация") || strings.Contains(text, "Сотув") || !strings.Contains(text, "tabular_sections") || !strings.Contains(text, "based_on") {
		t.Fatalf("sinonim almashishi, qolgan kalitlar saqlanishi kerak:\n%s", text)
	}
	// Noto'g'ri til belgisi - sxema rad etadi, fayl qaytadi.
	if resp, _ := doJSON(t, http.MethodPut, url, map[string]any{"synonyms": map[string]any{"!!": "x"}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri til: %d", resp.StatusCode)
	}
	if now, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path))); string(now) != text {
		t.Error("xatoda fayl eski holatida qolishi kerak")
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/object/bogus/X", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum tur: %d", resp.StatusCode)
	}
}

func TestConfiguratorFields_DocumentSections(t *testing.T) {
	ts, dir := testConfiguratorServer(t)
	base := ts.URL + "/api/v1/configurator/fields/document/Sale"
	resp, body := doJSON(t, http.MethodGet, base, nil)
	if resp.StatusCode != http.StatusOK || body["key"] != "header" || jsonText(body["sections"]) != jsonText([]any{"rows"}) {
		t.Fatalf("sarlavha: %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodGet, base+"?section=rows", nil)
	if resp.StatusCode != http.StatusOK || body["key"] != "rows" || len(body["fields"].([]any)) != 3 {
		t.Fatalf("rows: %d %v", resp.StatusCode, body)
	}
	fields := append(body["fields"].([]any), map[string]any{"name": "discount", "type": "decimal", "precision": 18, "scale": 2})
	if resp, b := doJSON(t, http.MethodPut, base+"?section=rows", map[string]any{"fields": fields}); resp.StatusCode != http.StatusOK {
		t.Fatalf("rows PUT: %d %v", resp.StatusCode, b)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "documents", "sale.yaml"))
	if !strings.Contains(string(raw), "discount") || !strings.Contains(string(raw), "Количество") {
		t.Fatalf("yangi ustun qo'shilishi, sinonimlar saqlanishi kerak:\n%s", raw)
	}
	// Yangi tabel qismi.
	if resp, b := doJSON(t, http.MethodPut, base+"?section=extras", map[string]any{"fields": []any{map[string]any{"name": "note", "type": "string", "length": 50}}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("yangi qism: %d %v", resp.StatusCode, b)
	}
	_, body = doJSON(t, http.MethodGet, base, nil)
	if !strings.Contains(jsonText(body["sections"]), "extras") {
		t.Fatalf("yangi qism ro'yxatda yo'q: %v", body["sections"])
	}
	for _, q := range []string{"?section=nope", "?section=bad%20name"} {
		if resp, _ := doJSON(t, http.MethodGet, base+q, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", q, resp.StatusCode)
		}
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/configurator/fields/catalog/Items?section=x", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("ma'lumotnomada qism: %d", resp.StatusCode)
	}
}
