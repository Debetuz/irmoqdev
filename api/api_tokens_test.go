package api

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// API tokenlar va OpenAPI (2026-12-01, B6).
func TestSQLite_APITokens(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "integr", "password": pw, "roles": []string{"Seller"}}); code != http.StatusCreated {
		t.Fatalf("user: %d %v", code, b)
	}
	code, tk := rbacCall(t, "POST", base+"/api/v1/tokens", admin, map[string]any{"name": "1C obmen", "user": "integr"})
	if code != http.StatusCreated || !strings.HasPrefix(tk["token"].(string), "irmq_") {
		t.Fatalf("token: %d %v", code, tk)
	}
	tok := tk["token"].(string)
	// Token Seller roli bilan: kontragent ro'yxati — ha, GrossProfit — yo'q, tokenlar — yo'q.
	if code, _ := rbacCall(t, "GET", base+"/api/v1/catalogs/Counterparties", tok, nil); code != http.StatusOK {
		t.Errorf("token bilan ro'yxat: %d", code)
	}
	if code, _ := rbacCall(t, "GET", base+"/api/v1/registers/GrossProfit", tok, nil); code != http.StatusForbidden {
		t.Errorf("token rol cheklovi: %d", code)
	}
	if code, _ := rbacCall(t, "GET", base+"/api/v1/tokens", tok, nil); code != http.StatusForbidden {
		t.Errorf("token bilan tokenlar ro'yxati: %d", code)
	}
	// Ro'yxatda maxfiy qism (token matni va xesh) yo'q.
	req, _ := http.NewRequest("GET", base+"/api/v1/tokens", nil)
	req.Header.Set("Authorization", "Bearer "+admin)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(raw), "1C obmen") || strings.Contains(string(raw), "irmq_") || strings.Contains(string(raw), "hash") {
		t.Errorf("tokenlar ro'yxati: %s", raw)
	}
	// Noto'g'ri maxfiy qism — 401.
	// Oxirgi belgi albatta boshqasiga almashadi (avval "00" qo'yilardi - token tasodifan "00" bilan
	// tugasa test 1/256 ehtimol bilan yiqilardi).
	repl := "0"
	if tok[len(tok)-1] == '0' {
		repl = "1"
	}
	bad := tok[:len(tok)-1] + repl
	if code, _ := rbacCall(t, "GET", base+"/api/v1/catalogs/Counterparties", bad, nil); code != http.StatusUnauthorized {
		t.Errorf("noto'g'ri token: %d", code)
	}
	// Foydalanuvchi bloklansa — token ham ishlamaydi.
	rbacCall(t, "PUT", base+"/api/v1/users/integr", admin, map[string]any{"disabled": true})
	if code, _ := rbacCall(t, "GET", base+"/api/v1/catalogs/Counterparties", tok, nil); code != http.StatusUnauthorized {
		t.Errorf("bloklangan foydalanuvchi tokeni: %d", code)
	}
	rbacCall(t, "PUT", base+"/api/v1/users/integr", admin, map[string]any{"disabled": false})
	if code, _ := rbacCall(t, "DELETE", base+"/api/v1/tokens/"+tk["id"].(string), admin, nil); code != http.StatusNoContent {
		t.Errorf("o'chirish: %d", code)
	}
	if code, _ := rbacCall(t, "GET", base+"/api/v1/catalogs/Counterparties", tok, nil); code != http.StatusUnauthorized {
		t.Errorf("o'chirilgan token: %d", code)
	}

	// OpenAPI — ochiq (autentifikatsiyasiz ham? yo'q: withAuth — kirish yoqilgan; admin bilan).
	code, oa := rbacCall(t, "GET", base+"/api/v1/openapi.json", admin, nil)
	if code != http.StatusOK || oa["openapi"] != "3.0.3" {
		t.Fatalf("openapi: %d", code)
	}
	paths := oa["paths"].(map[string]any)
	for _, p := range []string{"/api/v1/catalogs/Counterparties", "/api/v1/documents/Sale/{id}/post", "/api/v1/registers/Stock/balances", "/api/v1/reports/Debts"} {
		if _, ok := paths[p]; !ok {
			t.Errorf("openapi'da %s yo'q", p)
		}
	}
	sch := oa["components"].(map[string]any)["schemas"].(map[string]any)["Document_Sale"].(map[string]any)
	rows := sch["properties"].(map[string]any)["sections"].(map[string]any)["properties"].(map[string]any)["rows"].(map[string]any)
	price := rows["items"].(map[string]any)["properties"].(map[string]any)["price"].(map[string]any)
	if price["type"] != "string" || price["pattern"] == nil {
		t.Errorf("decimal maydon matn bo'lishi kerak: %v", price)
	}
}
