package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// OIDC guruh -> rol xaritasi (2026-10-02): har kirishda SSO-foydalanuvchi rollari yangilanadi; admin'ga xaritalash rad etiladi.
func TestOIDC_GroupRoleMap(t *testing.T) {
	dir := t.TempDir()
	authPath := filepath.Join(dir, "auth.json")
	idp := newFakeIdP(t)
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	write := func(roleMap map[string]string) {
		raw, _ := json.Marshal(map[string]any{
			"issuer": idp.srv.URL, "client_id": "irmoq", "client_secret": "s", "redirect_url": base + "/api/v1/auth/oidc/callback",
			"auto_create": true, "default_roles": []string{"ItemsClerk"}, "groups_claim": "groups", "role_map": roleMap,
		})
		if err := os.WriteFile(filepath.Join(dir, "oidc.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(map[string]string{"sellers": "RegionalSeller", "keepers": "Storekeeper"})
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": "correct-horse-1"})
	admin := rbacLogin(t, base, "boss", "correct-horse-1")

	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	sso := func(groups any) int {
		t.Helper()
		idp.claim = map[string]any{"email": "g@example.com", "email_verified": true, "groups": groups}
		resp, err := noRedirect.Get(base + "/api/v1/auth/oidc/login")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		loc, _ := url.Parse(resp.Header.Get("Location"))
		idp.nonce = loc.Query().Get("nonce")
		resp, err = noRedirect.Get(base + "/api/v1/auth/oidc/callback?code=good-code&state=" + url.QueryEscape(loc.Query().Get("state")))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusFound && strings.HasPrefix(resp.Header.Get("Location"), "/#oidc_token=") {
			return http.StatusOK
		}
		return resp.StatusCode
	}
	rolesOf := func() []any {
		t.Helper()
		req, _ := http.NewRequest("GET", base+"/api/v1/users", nil)
		req.Header.Set("Authorization", "Bearer "+admin)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var users []map[string]any
		_ = jsonDecode(resp, &users)
		for _, u := range users {
			if u["name"] == "g@example.com" {
				return u["roles"].([]any)
			}
		}
		return nil
	}

	if code := sso([]any{"sellers", "other"}); code != http.StatusOK {
		t.Fatalf("sso: %d", code)
	}
	if r := rolesOf(); len(r) != 1 || r[0] != "RegionalSeller" {
		t.Errorf("1-kirish rollari: %v", r)
	}
	// Guruhlar o'zgardi -> rollar yangilanadi (tartiblangan, takrorsiz).
	sso([]any{"keepers", "sellers"})
	if r := rolesOf(); len(r) != 2 || r[0] != "RegionalSeller" || r[1] != "Storekeeper" {
		t.Errorf("2-kirish rollari: %v", r)
	}
	// Mos guruh yo'q -> default_roles; bitta matn ham qabul qilinadi.
	sso([]any{"nobody"})
	if r := rolesOf(); len(r) != 1 || r[0] != "ItemsClerk" {
		t.Errorf("default rollari: %v", r)
	}
	sso("keepers")
	if r := rolesOf(); len(r) != 1 || r[0] != "Storekeeper" {
		t.Errorf("matn guruh: %v", r)
	}
	// Parolli (admin yaratgan) foydalanuvchi rollari tegilmaydi.
	rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "pw@example.com", "password": "correct-horse-1", "roles": []string{"Storekeeper"}})
	idp.claim = map[string]any{"email": "pw@example.com", "email_verified": true, "groups": []any{"sellers"}}
	resp, _ := noRedirect.Get(base + "/api/v1/auth/oidc/login")
	resp.Body.Close()
	loc, _ := url.Parse(resp.Header.Get("Location"))
	idp.nonce = loc.Query().Get("nonce")
	resp, _ = noRedirect.Get(base + "/api/v1/auth/oidc/callback?code=good-code&state=" + url.QueryEscape(loc.Query().Get("state")))
	resp.Body.Close()
	rolesOfUser := func(name string) []any {
		t.Helper()
		req, _ := http.NewRequest("GET", base+"/api/v1/users", nil)
		req.Header.Set("Authorization", "Bearer "+admin)
		r2, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r2.Body.Close()
		var users []map[string]any
		_ = jsonDecode(r2, &users)
		for _, u := range users {
			if u["name"] == name {
				return u["roles"].([]any)
			}
		}
		return nil
	}
	if r := rolesOfUser("pw@example.com"); len(r) != 1 || r[0] != "Storekeeper" {
		t.Errorf("parolli foydalanuvchi rollari o'zgargan: %v", r)
	}
	// admin'ga xaritalash — rad etiladi.
	write(map[string]string{"sellers": "admin"})
	if code := sso([]any{"sellers"}); code == http.StatusOK {
		t.Error("admin'ga xaritalash rad etilishi kerak edi")
	}
}
