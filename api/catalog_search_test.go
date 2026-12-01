package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// Server tomonida qidiruv (2026-12-01): GET /catalogs/{n}?q= — matn maydonlarida qism-satr,
// katta-kichik harfga sezgir emas (kirillda ham), barcha matn maydonlari bo'yicha (STIR ham).
func TestSQLite_CatalogSearch(t *testing.T)      { runCatalogSearch(t, testServerSQLiteSavdo(t)) }
func TestIntegration_CatalogSearch(t *testing.T) { runCatalogSearch(t, testServerPostgresSavdo(t)) }

func runCatalogSearch(t *testing.T, ts *httptest.Server) {
	for _, c := range []map[string]any{
		{"title": "Дафтар 48 варақ", "tin": "301000111"},
		{"title": `"BELFORT TRADE" MChJ`, "tin": "304444444"},
		{"title": "100% Kafolat_1", "tin": "305000000"},
	} {
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Counterparties", c); resp.StatusCode != http.StatusCreated {
			t.Fatalf("create: %d %v", resp.StatusCode, b)
		}
	}
	search := func(q string) []string {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Counterparties?limit=10&q="+url.QueryEscape(q), nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("q=%s: %d %v", q, resp.StatusCode, rows)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r["title"].(string))
		}
		return out
	}
	cases := map[string]int{"ДАФТАР": 1, "belfort": 1, "3044": 1, "30": 3, "%": 1, "_1": 1, "yo'q-bunday": 0, "": 3}
	for q, want := range cases {
		if got := search(q); len(got) != want {
			t.Errorf("q=%q: %d natija %v, kutilgan %d", q, len(got), got, want)
		}
	}
}

// ?ids= (2026-12-01, O2b): faqat ko'rsatilgan id'lar; noto'g'ri UUID — 400.
func TestSQLite_CatalogIDsFilter(t *testing.T) {
	ts := testServerSQLiteSavdo(t)
	var ids []string
	for _, n := range []string{"A", "B", "C"} {
		_, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": n})
		ids = append(ids, got["id"].(string))
	}
	resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units?ids="+ids[0]+","+ids[2], nil)
	if resp.StatusCode != http.StatusOK || len(rows) != 2 {
		t.Fatalf("ids: %d %v", resp.StatusCode, rows)
	}
	if resp, rows = doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units?ids=", nil); resp.StatusCode != http.StatusOK || len(rows) != 0 {
		t.Errorf("bo'sh ids: %d %v", resp.StatusCode, rows)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units?ids=abc", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri id: %d", resp.StatusCode)
	}
}
