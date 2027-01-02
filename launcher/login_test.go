package launcher

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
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

func authFile(t *testing.T) string {
	t.Helper()
	p, err := authConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func launcherLogin(s *Server, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(body))
	req.RemoteAddr = "10.0.0.2:1"
	rec := httptest.NewRecorder()
	s.handleLogin(rec, req)
	return rec
}

// ownRequest - şu kompyuterdan kelgan sörov (httptest standart manzili 192.0.2.1 - tarmoq): parol qöyilmagan Launcher faqat şuni qabul qiladi.
func ownRequest(method, path string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, "http://127.0.0.1:9000"+path, body)
	req.RemoteAddr = "127.0.0.1:50000"
	return req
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
	if err := os.Remove(authFile(t)); err != nil { // parol hali qöyilmagan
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
	var free struct{ Token string }
	first := httptest.NewRecorder()
	s.handleLogin(first, ownRequest("POST", "/api/auth/login", strings.NewReader(`{"password":""}`)))
	if err := json.Unmarshal(first.Body.Bytes(), &free); err != nil || free.Token == "" {
		t.Fatalf("parolsiz kiriş: %d %s", first.Code, first.Body)
	}
	open := free.Token
	rec := httptest.NewRecorder()
	s.handleSetupAuth(rec, ownRequest("POST", "/api/auth/setup", strings.NewReader(`{"password":"secret-pass"}`)))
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

// Parol fayli bor, lekin öqib bölmaydi yoki buzilgan: launcher parolsiz oçilib ketmaydi, yangi parol ham qöydirmaydi (Codex
// topilmasi, 2026-12-27). Avval har qanday öqiş xatosi "parol yöq" deb qabul qilinardi.
func TestLauncherBrokenAuthFileStaysClosed(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret-pass"), bcrypt.MinCost)
	good, _ := json.Marshal(AuthConfig{PasswordHash: string(hash)})
	for name, brake := range map[string]func(path string) error{
		"yarim yozilgan": func(p string) error { return os.WriteFile(p, good[:len(good)/2], 0o600) },
		"böş":            func(p string) error { return os.WriteFile(p, nil, 0o600) },
		"parolsiz JSON":  func(p string) error { return os.WriteFile(p, []byte(`{}`), 0o600) },
		"hash buzilgan":  func(p string) error { return os.WriteFile(p, []byte(`{"password_hash":"abc"}`), 0o600) },
		"öqib bölmaydi": func(p string) error { // papka: os.ReadFile xato beradi, "yöq" emas
			if err := os.Remove(p); err != nil {
				return err
			}
			return os.Mkdir(p, 0o755)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := loginTestServer(t)
			var tok struct{ Token string }
			if err := json.Unmarshal(launcherLogin(s, `{"password":"secret-pass"}`).Body.Bytes(), &tok); err != nil || tok.Token == "" {
				t.Fatalf("kiriş: %v", err)
			}
			if err := brake(authFile(t)); err != nil {
				t.Fatal(err)
			}
			closed := func(what string, rec *httptest.ResponseRecorder) {
				t.Helper()
				if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "launcher_auth.json") || strings.Contains(rec.Body.String(), "token") {
					t.Errorf("%s: yopiq qolişi kerak edi: %d %s", what, rec.Code, rec.Body)
				}
				if home := os.Getenv("USERPROFILE"); strings.Contains(rec.Body.String(), filepath.Base(filepath.Dir(home))) {
					t.Errorf("%s: javobda papka yöli: %s", what, rec.Body)
				}
			}
			for _, token := range []string{"", tok.Token} {
				req := httptest.NewRequest("GET", "/api/bases", nil)
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				rec := httptest.NewRecorder()
				s.withAuth(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })(rec, req)
				closed("himoyalangan yöl", rec)
			}
			closed("kiriş", launcherLogin(s, `{"password":"secret-pass"}`))
			closed("parolsiz kiriş", launcherLogin(s, `{"password":""}`))
			before, _ := os.ReadFile(authFile(t))
			rec := httptest.NewRecorder()
			s.handleSetupAuth(rec, httptest.NewRequest("POST", "/api/auth/setup", strings.NewReader(`{"password":"another-pass"}`)))
			closed("parol qöyiş", rec)
			if after, _ := os.ReadFile(authFile(t)); string(after) != string(before) {
				t.Errorf("parol qöyiş faylni almaştirdi: %s", after)
			}
		})
	}
}

// Parol fayli bir harakatda paydo böladi: yoziş yarmida uzilsa buzuq fayl qolmaydi. Bor parol ustidan yozilmaydi, vaqtinçalik fayl qolmaydi.
func TestLauncherAuthFileWrittenAtomically(t *testing.T) {
	loginTestServer(t)
	dir := filepath.Dir(authFile(t))
	if err := os.RemoveAll(dir); err != nil { // hali birorta baza yöq - papka ham yöq
		t.Fatal(err)
	}
	first, _ := bcrypt.GenerateFromPassword([]byte("first-pass"), bcrypt.MinCost)
	if err := saveAuthConfig(&AuthConfig{PasswordHash: string(first)}); err != nil {
		t.Fatal(err)
	}
	second, _ := bcrypt.GenerateFromPassword([]byte("another-pass"), bcrypt.MinCost)
	if err := saveAuthConfig(&AuthConfig{PasswordHash: string(second)}); !errors.Is(err, fs.ErrExist) {
		t.Errorf("ikkinçi parol: %v", err)
	}
	if cfg, err := loadAuthConfig(); err != nil || cfg == nil || cfg.PasswordHash != string(first) {
		t.Errorf("birinçi parol: %v %v", cfg, err)
	}
	list, _ := os.ReadDir(dir)
	if len(list) != 1 {
		t.Errorf("ortiqça fayl qoldi: %v", list)
	}
}
