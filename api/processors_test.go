package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Ishlov (Processor, 2026-10-02): demo BulkItems — ma'lumotnoma elementlarini ommaviy yaratish (bitta tranzaksiya).

func TestSQLite_Processor(t *testing.T) { runProcessor(t, testServerSQLiteDemo(t, nil)) }

func TestIntegration_Processor(t *testing.T) { runProcessor(t, testServerPostgresDemo(t, nil)) }

func runProcessor(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	url := ts.URL + "/api/v1/processors/BulkItems/run"

	resp, out := doJSON(t, http.MethodPost, url, map[string]any{"params": map[string]any{"unit": unit["id"], "prefix": "Daftar", "count": 3, "price": "12.50"}})
	if resp.StatusCode != http.StatusOK || out["created"] != float64(3) {
		t.Fatalf("run: %d %v", resp.StatusCode, out)
	}
	if log, _ := out["log"].([]any); len(log) != 1 || log[0] != "3 ta tovar yaratildi" {
		t.Errorf("log: %v", out["log"])
	}
	_, items := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items", nil)
	if len(items) != 3 || items[0]["price"] != "12.50" {
		t.Errorf("yaratilgan elementlar: %v", items)
	}

	// Skript reject() — hech narsa yozilmaydi, 422.
	resp, b := doJSON(t, http.MethodPost, url, map[string]any{"params": map[string]any{"unit": unit["id"], "prefix": "X", "count": 0, "price": "1.00"}})
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("reject: %d %v", resp.StatusCode, b)
	}
	// Parametr yetishmasa — 400; noma'lum ishlov — 404; ref yo'q -> FK xatosi, hech narsa yozilmaydi.
	if resp, _ := doJSON(t, http.MethodPost, url, map[string]any{"params": map[string]any{"prefix": "X"}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("parametrsiz: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/processors/Yoq/run", map[string]any{}); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum: %d", resp.StatusCode)
	}
	resp, b = doJSON(t, http.MethodPost, url, map[string]any{"params": map[string]any{"unit": "00000000-0000-7000-8000-000000000000", "prefix": "Z", "count": 2, "price": "1.00"}})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("yo'q birlik: %d %v", resp.StatusCode, b)
	}
	if _, items = doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items", nil); len(items) != 3 {
		t.Errorf("xatodan keyin elementlar soni o'zgarmasligi kerak: %d", len(items))
	}
}
