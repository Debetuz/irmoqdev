package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// B37 (2026-12-01): ro'yxatni ustun bo'yicha saralash `?sort=maydon&order=`.

func TestSQLite_ListSort(t *testing.T)      { runListSort(t, testServerSQLiteSavdo(t)) }
func TestIntegration_ListSort(t *testing.T) { runListSort(t, testServerPostgresSavdo(t)) }

func runListSort(t *testing.T, ts *httptest.Server) {
	for _, n := range []string{"Bravo", "alfa", "Charli"} {
		if resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": n}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", n, resp.StatusCode, got)
		}
	}
	titles := func(q string) []string {
		t.Helper()
		resp, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units"+q, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", q, resp.StatusCode)
		}
		var out []string
		for _, r := range list {
			out = append(out, r["title"].(string))
		}
		return out
	}
	asc := titles("?sort=title&order=asc")
	desc := titles("?sort=title&order=desc")
	if len(asc) != 3 || asc[0] == asc[2] || asc[0] != desc[2] || asc[2] != desc[0] {
		t.Errorf("asc = %v, desc = %v", asc, desc)
	}
	if asc[1] != "Bravo" {
		t.Errorf("o'rtadagi element Bravo bo'lishi kerak: %v", asc)
	}
	// Noma'lum maydon va decimal/havola — 400.
	for _, q := range []string{"?sort=nope"} {
		if resp, _ := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units"+q, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d, 400 kutilgandi", q, resp.StatusCode)
		}
	}
	if resp, _ := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items?sort=unit", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("havola bo'yicha saralash: %d, 400 kutilgandi", resp.StatusCode)
	}
	// Hujjatlar: raqam va yaratilgan vaqt bo'yicha.
	for _, q := range []string{"?sort=number&order=desc", "?sort=created_at", "?sort=posted"} {
		if resp, _ := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Purchase"+q, nil); resp.StatusCode != http.StatusOK {
			t.Errorf("Purchase%s: %d", q, resp.StatusCode)
		}
	}
}
