package api

import (
	"net/http"
	"path/filepath"
	"testing"
)

// Nomsiz elementlar (2026-12-06): Savdo to'liq nomlangan - ru, uz-Cyrl, uz-Latn va en tillarida ro'yxat bo'sh.
func TestSQLite_MissingNames_Savdo(t *testing.T) {
	ts := testServerSQLiteSavdo(t)
	for _, lang := range []string{"ru", "uz-Cyrl", "uz-Latn", "en"} {
		resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/missing-names?lang="+lang, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", lang, resp.StatusCode, body)
		}
		if items, _ := body["items"].([]any); len(items) != 0 {
			t.Errorf("%s: Savdo'da nomsiz elementlar: %v", lang, items)
		}
	}
}

// Faqat administrator: oddiy foydalanuvchiga 403.
func TestSQLite_MissingNames_AdminOnly(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { s.AuthPath = authPath })
	const pw = "correct-horse-1"
	rbacCall(t, "POST", ts.URL+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, ts.URL, "boss", pw)
	rbacCall(t, "POST", ts.URL+"/api/v1/users", admin, map[string]any{"name": "seller", "password": pw, "roles": []string{"Seller"}})
	seller := rbacLogin(t, ts.URL, "seller", pw)
	if code, _ := rbacCall(t, "GET", ts.URL+"/api/v1/missing-names", seller, nil); code != http.StatusForbidden {
		t.Errorf("sotuvchi: %d (403 kutilgan)", code)
	}
	if code, _ := rbacCall(t, "GET", ts.URL+"/api/v1/missing-names?lang=ru", admin, nil); code != http.StatusOK {
		t.Errorf("admin: %d", code)
	}
}
