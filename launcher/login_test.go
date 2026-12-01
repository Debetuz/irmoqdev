package launcher

import (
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
