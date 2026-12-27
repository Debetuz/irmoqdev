package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// `length:` ikkala bazada bir xil (2026-12-27 sinovi): SQLite'da uzun matn saqlanib, keyin PostgreSQL'ga köçiriş
// toxtar edi. Uzunlik belgilarda sanaladi (kirill harfi - bitta belgi).
func TestSQLite_StringLengthEnforced(t *testing.T) {
	runStringLength(t, testServerSQLiteDemoWith(t, nil, nil))
}

func TestIntegration_StringLengthEnforced(t *testing.T) {
	runStringLength(t, testServerPostgresDemoWith(t, nil, nil))
}

func runStringLength(t *testing.T, ts *httptest.Server) {
	post := func(title string) (int, map[string]any) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": title})
		return resp.StatusCode, body
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	max := 0
	for _, c := range meta["catalogs"].([]any) {
		if m := c.(map[string]any); m["name"] == "Units" {
			for _, f := range m["fields"].([]any) {
				if fm := f.(map[string]any); fm["name"] == "title" {
					max = int(fm["length"].(float64))
				}
			}
		}
	}
	if max == 0 {
		t.Fatal("Units.title uzunligi topilmadi")
	}
	if code, body := post(strings.Repeat("ў", max)); code != http.StatusCreated {
		t.Fatalf("aynan %d belgi (kirill) qabul qilinişi kerak: %d %v", max, code, body)
	}
	code, body := post(strings.Repeat("ў", max+1))
	if code != http.StatusBadRequest || !strings.Contains(body["error"].(string), "juda uzun") {
		t.Fatalf("%d belgi rad etilişi kerak: %d %v", max+1, code, body)
	}
}
