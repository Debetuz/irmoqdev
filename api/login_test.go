package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func loginServer(t *testing.T, now *time.Time) *Server {
	t.Helper()
	dir := t.TempDir()
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret-pass"), bcrypt.MinCost)
	data, _ := json.Marshal(AuthConfig{Users: map[string]UserEntry{"ali": {Hash: string(hash)}}})
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return &Server{SchemaDir: dir, Now: func() time.Time { return *now }}
}

func postLogin(s *Server, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(body))
	req.RemoteAddr = "10.0.0.1:5555"
	rec := httptest.NewRecorder()
	s.handleLogin(rec, req)
	return rec
}

func TestLogin_RateLimit(t *testing.T) {
	now := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	s := loginServer(t, &now)
	bad := `{"username":"ali","password":"wrong-pass"}`
	for i := 0; i < loginMaxFailures; i++ {
		if rec := postLogin(s, bad); rec.Code != http.StatusUnauthorized {
			t.Fatalf("urinish %d: status=%d", i, rec.Code)
		}
	}
	rec := postLogin(s, `{"username":"ali","password":"secret-pass"}`) // to'g'ri parol ham bloklangan IP'dan o'tmaydi
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("429 va Retry-After kutilgan: %d %v", rec.Code, rec.Header())
	}
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["code"] != "rate_limited" {
		t.Errorf("code=%q", body["code"])
	}
	now = now.Add(loginBlockFor + time.Second) // blok tugadi
	if rec := postLogin(s, `{"username":"ali","password":"secret-pass"}`); rec.Code != http.StatusOK {
		t.Fatalf("blokdan keyin kirish: %d", rec.Code)
	}
}

func TestLogin_SuccessResetsCounter(t *testing.T) {
	now := time.Now()
	s := loginServer(t, &now)
	for round := 0; round < 3; round++ { // har safar 4 xato + 1 muvaffaqiyat — hech qachon bloklanmaydi
		for i := 0; i < loginMaxFailures-1; i++ {
			postLogin(s, `{"username":"ali","password":"wrong-pass"}`)
		}
		if rec := postLogin(s, `{"username":"ali","password":"secret-pass"}`); rec.Code != http.StatusOK {
			t.Fatalf("round %d: %d", round, rec.Code)
		}
	}
}

// Öz logini bilan muvaffaqiyatli kiriş boşqa login böyiça xato urinişlarni keçirmaydi: bitta toğri parolni bilgan
// kişi oraga öz kirişini qöşib, boşqaning parolini çeksiz taxmin qila olmasin (2026-12-27 sinovi).
func TestLogin_SuccessKeepsOtherUsersFailures(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	s := loginServer(t, &now)
	for i := 0; i < loginMaxFailures; i++ {
		if rec := postLogin(s, `{"username":"boss","password":"guess-000`+string(rune('0'+i))+`"}`); rec.Code != http.StatusUnauthorized {
			t.Fatalf("taxmin %d: status=%d", i, rec.Code)
		}
		if i < loginMaxFailures-1 {
			if rec := postLogin(s, `{"username":"ali","password":"secret-pass"}`); rec.Code != http.StatusOK {
				t.Fatalf("öz kirişi %d: status=%d", i, rec.Code)
			}
		}
	}
	if rec := postLogin(s, `{"username":"boss","password":"guess-9999"}`); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("%d xato urinişdan keyin 429 kutilgan: %d", loginMaxFailures, rec.Code)
	}
}

func TestLogin_Limits(t *testing.T) {
	now := time.Now()
	s := loginServer(t, &now)
	long := strings.Repeat("a", loginPassMaxLen+1)
	if rec := postLogin(s, `{"username":"ali","password":"`+long+`"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("uzun parol: %d", rec.Code)
	}
	if rec := postLogin(s, `{"username":"`+strings.Repeat("u", loginNameMaxLen+1)+`","password":"x"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("uzun login: %d", rec.Code)
	}
	huge := `{"username":"ali","password":"` + strings.Repeat("p", loginBodyLimit) + `"}`
	if rec := postLogin(s, huge); rec.Code != http.StatusBadRequest {
		t.Errorf("katta tana: %d", rec.Code)
	}
}

func TestSetupAuth_MinPassword(t *testing.T) {
	s := &Server{SchemaDir: t.TempDir()}
	do := func(pw string) int {
		b, _ := json.Marshal(map[string]string{"username": "admin", "password": pw})
		rec := httptest.NewRecorder()
		s.handleSetupAuth(rec, httptest.NewRequest("POST", "/api/auth/setup", bytes.NewReader(b)))
		return rec.Code
	}
	if c := do("short"); c != http.StatusBadRequest {
		t.Errorf("qisqa parol: %d", c)
	}
	if c := do("long-enough-1"); c != http.StatusOK {
		t.Errorf("yaroqli parol: %d", c)
	}
}
