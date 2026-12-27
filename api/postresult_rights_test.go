package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// Ötkaziş javobi huquqni aylanib ötmasin (2026-12-27 sinovi): `/post` javobidagi `movements`, `entries`, `records`
// - hujjatdan hosil bölgan maʼlumot. Registrni öqiş huquqi yöq, maydoni yaşirin yoki qatorlari çeklangan
// foydalanuvçiga ular qaytarilmaydi; administrator va huquqi bor foydalanuvçi uçun javob avvalgidek.
func TestSQLite_PostResultRights(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runPostResultRights(t, testServerSQLiteReg(t, errInfoReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func TestIntegration_PostResultRights(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	runPostResultRights(t, testServerPostgresReg(t, errInfoReg(t), nil, func(s *Server) { s.AuthPath = path }))
}

func runPostResultRights(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	token := ""
	call := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, method, base+path, token, body)
	}
	mk := func(path string, body map[string]any) string {
		t.Helper()
		code, b := call("POST", path, body)
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", path, code, b)
		}
		return b["id"].(string)
	}
	place := mk("catalogs/Places", map[string]any{"title": "Asosiy"})
	item := mk("catalogs/Items", map[string]any{"title": "Un", "kind": "goods"})
	const secret = "maxfiy-qiymat-7"
	docBody := func() map[string]any {
		return map[string]any{"header": map[string]any{"place": place, "secret": secret},
			"sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "2"}}}}
	}
	call("POST", "users", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, ts.URL, "boss", pw)
	token = admin
	login := func(role string, attrs map[string]string) {
		t.Helper()
		token = admin
		if code, b := call("POST", "users", map[string]any{"name": "u" + role, "password": pw, "roles": []string{role}, "attrs": attrs}); code != http.StatusCreated {
			t.Fatalf("foydalanuvçi %s: %d %v", role, code, b)
		}
		token = rbacLogin(t, ts.URL, "u"+role, pw)
	}
	// post - Receipt yaratib ötkazadi; javob va uning matni.
	post := func() (map[string]any, string) {
		t.Helper()
		id := mk("documents/Receipt", docBody())
		code, b := call("POST", "documents/Receipt/"+id+"/post", map[string]any{})
		if code != http.StatusOK {
			t.Fatalf("ötkaziş: %d %v", code, b)
		}
		raw, _ := json.Marshal(b)
		return b, string(raw)
	}
	count := func(b map[string]any, key string) int {
		list, _ := b[key].([]any)
		return len(list)
	}

	// Administrator: harakatlar avvalgidek qaytadi.
	b, raw := post()
	if count(b, "movements") != 1 || !strings.Contains(raw, item) {
		t.Fatalf("administrator harakatlarni olişi kerak: %s", raw)
	}

	// Blind: registrni öqiy olmaydi - harakat (tovar, joy, miqdor) qaytmasin.
	login("Blind", nil)
	b, raw = post()
	if count(b, "movements") != 0 || strings.Contains(raw, item) || strings.Contains(raw, place) {
		t.Errorf("registr huquqi yöq foydalanuvçiga harakat qaytdi: %s", raw)
	}
	if b["operative"] == nil || b["attempts"] == nil {
		t.Errorf("boşqa kalitlar yöqolmasin: %s", raw)
	}

	// Half: registrni öqiy oladi, heç narsa yaşirin emas - harakat qaytadi.
	login("Half", nil)
	if b, raw = post(); count(b, "movements") != 1 {
		t.Errorf("huquqi bor foydalanuvçi harakatni olişi kerak: %s", raw)
	}

	// Rowed: registrda faqat öz tovari qatorlari - begona tovar harakati qaytmasin.
	token = admin
	other := mk("catalogs/Items", map[string]any{"title": "Şakar", "kind": "goods"})
	login("Rowed", map[string]string{"item": other})
	if b, raw = post(); count(b, "movements") != 0 || strings.Contains(raw, item) {
		t.Errorf("qatorlari çeklangan foydalanuvçiga begona harakat qaytdi: %s", raw)
	}
}
