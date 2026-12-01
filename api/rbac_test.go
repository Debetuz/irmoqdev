package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Rollar va ruxsatlar (2026-10-01): demo sxemadagi Storekeeper / Accountant rollari ustida.

func rbacCall(t *testing.T, method, url, token string, body any) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rd)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out) // massiv/bo'sh javoblar uchun out nil
	return resp.StatusCode, out
}

func rbacLogin(t *testing.T, base, user, pass string) string {
	t.Helper()
	code, body := rbacCall(t, "POST", base+"/api/v1/auth/login", "", map[string]string{"username": user, "password": pass})
	if code != http.StatusOK {
		t.Fatalf("login %s: %d %v", user, code, body)
	}
	return body["token"].(string)
}

func metaNames(t *testing.T, base, token, group string) map[string]bool {
	t.Helper()
	code, body := rbacCall(t, "GET", base+"/api/v1/metadata", token, nil)
	if code != http.StatusOK {
		t.Fatalf("metadata: %d", code)
	}
	out := map[string]bool{}
	list, _ := body[group].([]any)
	for _, it := range list {
		out[it.(map[string]any)["name"].(string)] = true
	}
	return out
}

func TestRBAC_Flow(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"

	// 1. Ochiq rejim: hamma narsa ochiq, `me` — auth yo'q.
	if code, _ := rbacCall(t, "GET", base+"/api/v1/catalogs/Items", "", nil); code != http.StatusOK {
		t.Fatalf("ochiq rejim: %d", code)
	}
	if _, me := rbacCall(t, "GET", base+"/api/v1/auth/me", "", nil); me["auth_enabled"] != false {
		t.Fatalf("me: %v", me)
	}

	// 2. Birinchi foydalanuvchi majburan admin va autentifikatsiyani yoqadi.
	code, u := rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw, "roles": []string{"Storekeeper"}})
	if code != http.StatusCreated || u["roles"].([]any)[0] != "admin" {
		t.Fatalf("birinchi foydalanuvchi: %d %v", code, u)
	}
	if code, b := rbacCall(t, "GET", base+"/api/v1/catalogs/Items", "", nil); code != http.StatusUnauthorized || b["code"] != "auth_required" {
		t.Fatalf("auth yoqilgach tokensiz: %d %v", code, b)
	}
	admin := rbacLogin(t, base, "boss", pw)

	// 3. Qolgan foydalanuvchilar (admin yaratadi).
	for _, nu := range []map[string]any{
		{"name": "keeper", "password": pw, "roles": []string{"Storekeeper"}},
		{"name": "acc", "password": pw, "roles": []string{"Accountant"}},
		{"name": "nobody", "password": pw, "roles": []string{}},
	} {
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, nu); code != http.StatusCreated {
			t.Fatalf("yaratish %v: %d %v", nu["name"], code, b)
		}
	}
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "x1", "password": pw, "roles": []string{"Nope"}}); code != http.StatusBadRequest {
		t.Errorf("noma'lum rol: %d %v", code, b)
	}
	if code, _ := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "keeper", "password": pw}); code != http.StatusConflict {
		t.Errorf("takroriy nom: %d", code)
	}

	// 4. Omborchi: faqat o'z ruxsatlari.
	keeper := rbacLogin(t, base, "keeper", pw)
	expect := func(tok, method, path string, body any, want int) {
		t.Helper()
		if code, b := rbacCall(t, method, base+path, tok, body); code != want {
			t.Errorf("%s %s: %d (kutilgan %d) %v", method, path, code, want, b)
		}
	}
	randID := "11111111-1111-1111-1111-111111111111"
	expect(keeper, "GET", "/api/v1/catalogs/Items", nil, 200)
	expect(keeper, "GET", "/api/v1/catalogs/Counterparties", nil, 200)
	expect(keeper, "POST", "/api/v1/catalogs/Counterparties", map[string]any{"title": "X", "tin": "100000001"}, 403) // faqat read
	expect(keeper, "GET", "/api/v1/documents/Sale", nil, 403)
	expect(keeper, "GET", "/api/v1/documents/Receipt", nil, 200)
	expect(keeper, "POST", "/api/v1/documents/Sale/"+randID+"/post", map[string]any{}, 403)
	if code, _ := rbacCall(t, "POST", base+"/api/v1/documents/Receipt/"+randID+"/post", keeper, map[string]any{}); code == 403 {
		t.Error("Receipt'ni o'tkazishga ruxsat bor edi")
	}
	expect(keeper, "GET", "/api/v1/registers/Stock", nil, 200)
	expect(keeper, "GET", "/api/v1/ledgers/Journal", nil, 403)
	expect(keeper, "GET", "/api/v1/reports/StockByItem", nil, 200)
	expect(keeper, "GET", "/api/v1/reports/ItemPrices", nil, 403)
	expect(keeper, "POST", "/api/v1/query", map[string]any{"query": "SELECT 1"}, 403)
	expect(keeper, "GET", "/api/v1/users", nil, 403)
	expect(keeper, "GET", "/api/v1/configurator/tree", nil, 403)
	expect(keeper, "GET", "/api/v1/schema", nil, 200) // ochiq (faqat nomlar)

	names := metaNames(t, base, keeper, "catalogs")
	if !names["Items"] || !names["Units"] || len(names) != 3 {
		t.Errorf("omborchi ma'lumotnomalari: %v", names)
	}
	if docs := metaNames(t, base, keeper, "documents"); len(docs) != 1 || !docs["Receipt"] {
		t.Errorf("omborchi hujjatlari: %v", docs)
	}
	if reps := metaNames(t, base, keeper, "reports"); len(reps) != 2 {
		t.Errorf("omborchi hisobotlari: %v", reps)
	}
	if _, body := rbacCall(t, "GET", base+"/api/v1/metadata", keeper, nil); body["me"].(map[string]any)["query"] != false || body["me"].(map[string]any)["admin"] != false {
		t.Errorf("me: %v", body["me"])
	}

	// 5. Buxgalter: hammasini o'qiydi, yozmaydi, so'rov konsoli ochiq.
	acc := rbacLogin(t, base, "acc", pw)
	expect(acc, "GET", "/api/v1/documents/Sale", nil, 200)
	expect(acc, "GET", "/api/v1/ledgers/Journal", nil, 200)
	expect(acc, "POST", "/api/v1/catalogs/Items", map[string]any{"title": "X"}, 403)
	expect(acc, "POST", "/api/v1/documents/Receipt/"+randID+"/unpost", map[string]any{}, 403)
	expect(acc, "POST", "/api/v1/query", map[string]any{"query": "SELECT i.title FROM Catalog.Items AS i"}, 200)
	expect(acc, "GET", "/api/v1/roles", nil, 403)

	// 6. Rolsiz foydalanuvchi: kirishi mumkin, lekin hech narsa ko'rmaydi.
	nobody := rbacLogin(t, base, "nobody", pw)
	expect(nobody, "GET", "/api/v1/catalogs/Items", nil, 403)
	if names := metaNames(t, base, nobody, "catalogs"); len(names) != 0 {
		t.Errorf("rolsiz foydalanuvchi ma'lumotnoma ko'rmasligi kerak: %v", names)
	}

	// 7. Admin: ro'yxat, rollar; bloklash mavjud sessiyani ham yaroqsiz qiladi.
	if code, _ := rbacCall(t, "GET", base+"/api/v1/users", admin, nil); code != 200 {
		t.Errorf("users: %d", code)
	}
	expect(admin, "GET", "/api/v1/roles", nil, 200)
	expect(admin, "GET", "/api/v1/documents/Sale", nil, 200)
	expect(admin, "PUT", "/api/v1/users/keeper", map[string]any{"disabled": true}, 200)
	expect(keeper, "GET", "/api/v1/catalogs/Items", nil, 401)
	if code, _ := rbacCall(t, "POST", base+"/api/v1/auth/login", "", map[string]string{"username": "keeper", "password": pw}); code != http.StatusUnauthorized {
		t.Errorf("bloklangan foydalanuvchi kira olmasligi kerak: %d", code)
	}

	// 8. Oxirgi adminni o'zgartirib/o'chirib bo'lmaydi.
	if code, b := rbacCall(t, "PUT", base+"/api/v1/users/boss", admin, map[string]any{"roles": []string{}}); code != http.StatusConflict || b["code"] != "last_admin" {
		t.Errorf("oxirgi admin roli: %d %v", code, b)
	}
	expect(admin, "DELETE", "/api/v1/users/boss", nil, 409)
	expect(admin, "DELETE", "/api/v1/users/nobody", nil, 204)
	expect(admin, "DELETE", "/api/v1/users/nobody", nil, 404)

	// 9. O'z parolini almashtirish.
	if code, _ := rbacCall(t, "POST", base+"/api/v1/auth/password", acc, map[string]string{"old_password": "wrong-old-pass", "new_password": "brand-new-pass-2"}); code != http.StatusUnauthorized {
		t.Errorf("noto'g'ri eski parol: %d", code)
	}
	expect(acc, "POST", "/api/v1/auth/password", map[string]string{"old_password": pw, "new_password": "brand-new-pass-2"}, 200)
	rbacLogin(t, base, "acc", "brand-new-pass-2")
	if code, _ := rbacCall(t, "POST", base+"/api/v1/auth/login", "", map[string]string{"username": "acc", "password": pw}); code != http.StatusUnauthorized {
		t.Errorf("eski parol ishlamasligi kerak: %d", code)
	}
}

// RBAC'dan oldingi auth.json (login -> oddiy bcrypt matni) to'liq huquqli admin sifatida ishlaydi.
func TestRBAC_LegacyAuthFile(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	hash, _ := bcrypt.GenerateFromPassword([]byte("legacy-pass-1"), bcrypt.MinCost)
	data, _ := json.Marshal(map[string]any{"users": map[string]string{"old": string(hash)}})
	if err := os.WriteFile(authPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath })
	tok := rbacLogin(t, ts.URL, "old", "legacy-pass-1")
	if code, _ := rbacCall(t, "GET", ts.URL+"/api/v1/ledgers/Journal", tok, nil); code != http.StatusOK {
		t.Errorf("eski format foydalanuvchisi admin bo'lishi kerak: %d", code)
	}
	if code, _ := rbacCall(t, "GET", ts.URL+"/api/v1/users", tok, nil); code != http.StatusOK {
		t.Errorf("admin /users ko'rishi kerak: %d", code)
	}
}
