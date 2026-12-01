package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Ierarxik ma'lumotnoma (2026-12-01): Savdo Items — guruhlar, parent faqat guruh, aylana yo'q.

func TestSQLite_Hierarchy(t *testing.T)      { runHierarchy(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Hierarchy(t *testing.T) { runHierarchy(t, testServerPostgresSavdo(t)) }

func runHierarchy(t *testing.T, ts *httptest.Server) {
	mk := func(body map[string]any) (int, map[string]any) {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", body)
		return resp.StatusCode, got
	}
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	u := unit["id"].(string)
	code, g := mk(map[string]any{"title": "Kanselyariya", "sku": "G-1", "unit": u, "is_group": true})
	if code != http.StatusCreated {
		t.Fatalf("guruh: %d %v", code, g)
	}
	grp := g["id"].(string)
	code, sub := mk(map[string]any{"title": "Daftarlar", "sku": "G-2", "unit": u, "is_group": true, "parent": grp})
	if code != http.StatusCreated {
		t.Fatalf("ichki guruh: %d %v", code, sub)
	}
	code, it := mk(map[string]any{"title": "Daftar 48", "sku": "D-48", "unit": u, "parent": sub["id"]})
	if code != http.StatusCreated {
		t.Fatalf("element: %d %v", code, it)
	}
	// is_group berilmasa — element (false).
	_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items/"+it["id"].(string), nil)
	if got["is_group"] != false || got["parent"] != sub["id"] {
		t.Errorf("element = %v", got)
	}
	// Element ichiga joylashtirib bo'lmaydi.
	if code, b := mk(map[string]any{"title": "X", "sku": "X", "unit": u, "parent": it["id"]}); code != http.StatusBadRequest {
		t.Errorf("element ichiga: %d %v", code, b)
	}
	// Aylana: yuqori guruhni o'z ichki guruhiga ko'chirish.
	_, top := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items/"+grp, nil)
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/catalogs/Items/"+grp, map[string]any{"parent": sub["id"], "version": top["version"]}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("aylana: %d %v", resp.StatusCode, b)
	}
	// Filtrlar: guruh ichidagilar, faqat elementlar.
	if _, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items?parent="+grp, nil); len(rows) != 1 {
		t.Errorf("parent=guruh: %v", rows)
	}
	if _, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items?is_group=false", nil); len(rows) != 1 {
		t.Errorf("is_group=false: %v", rows)
	}
	// B19: guruhda faqat nom majburiy; elementda birlik hamon majburiy.
	if code, b := mk(map[string]any{"title": "Bo'sh guruh", "is_group": true}); code != http.StatusCreated {
		t.Errorf("faqat nomli guruh: %d %v", code, b)
	}
	if code, b := mk(map[string]any{"title": "Birliksiz", "sku": "Z"}); code != http.StatusBadRequest {
		t.Errorf("birliksiz element: 400 kutilgandi, %d %v", code, b)
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	for _, c := range meta["catalogs"].([]any) {
		if cm := c.(map[string]any); cm["name"] == "Items" && cm["hierarchical"] != true {
			t.Errorf("metadata hierarchical = %v", cm["hierarchical"])
		}
	}
}
