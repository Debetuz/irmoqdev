package launcher

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func loginTestServer(t *testing.T) *Server {
	t.Helper()
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".irmoq"), 0o755); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret-pass"), bcrypt.MinCost)
	if err := saveAuthConfig(&AuthConfig{PasswordHash: string(hash)}); err != nil {
		t.Fatal(err)
	}
	return &Server{}
}

func launcherLogin(s *Server, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(body))
	req.RemoteAddr = "10.0.0.2:1"
	rec := httptest.NewRecorder()
	s.handleLogin(rec, req)
	return rec
}

func TestLauncherLogin_RateLimitAndLimits(t *testing.T) {
	s := loginTestServer(t)
	if rec := launcherLogin(s, `{"password":"`+strings.Repeat("a", loginPassMaxLen+1)+`"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("uzun parol: %d", rec.Code)
	}
	for i := 0; i < loginMaxFailures; i++ {
		if rec := launcherLogin(s, `{"password":"wrong-pass"}`); rec.Code != http.StatusUnauthorized {
			t.Fatalf("urinish %d: %d", i, rec.Code)
		}
	}
	rec := launcherLogin(s, `{"password":"secret-pass"}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("429 kutilgan: %d", rec.Code)
	}
}

// Parol qöyilmagan paytda berilgan sessiya parol qöyilgandan keyin işlamaydi (2026-12-27).
func TestLauncherOpenSessionEndsAfterSetup(t *testing.T) {
	s := loginTestServer(t)
	if err := saveAuthConfig(&AuthConfig{}); err != nil {
		t.Fatal(err)
	}
	get := func(token string) int {
		req := httptest.NewRequest("GET", "/api/bases", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		s.withAuth(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })(rec, req)
		return rec.Code
	}
	login := func(body string) string {
		t.Helper()
		var m struct{ Token string }
		if err := json.Unmarshal(launcherLogin(s, body).Body.Bytes(), &m); err != nil || m.Token == "" {
			t.Fatalf("kiriş: %v", err)
		}
		return m.Token
	}
	open := login(`{"password":""}`)
	rec := httptest.NewRecorder()
	s.handleSetupAuth(rec, httptest.NewRequest("POST", "/api/auth/setup", strings.NewReader(`{"password":"secret-pass"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	if code := get(open); code != http.StatusUnauthorized {
		t.Errorf("parolsiz olingan sessiya: %d", code)
	}
	if code := get(login(`{"password":"secret-pass"}`)); code != http.StatusOK {
		t.Errorf("parol bilan olingan sessiya: %d", code)
	}
}
