package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func loginFrom(s *Server, remote, xff, user, password string) int {
	req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(fmt.Sprintf(`{"username":%q,"password":%q}`, user, password)))
	req.RemoteAddr = remote
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	rec := httptest.NewRecorder()
	s.handleLogin(rec, req)
	return rec.Code
}

// usersServer - u0..u9 foydalanuvçilari, hammasining paroli "secret-pass".
func usersServer(t *testing.T) *Server {
	t.Helper()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	s := loginServer(t, &now)
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret-pass"), bcrypt.MinCost)
	users := map[string]UserEntry{}
	for i := range 10 {
		users[fmt.Sprintf("u%d", i)] = UserEntry{Hash: string(hash)}
	}
	data, _ := json.Marshal(AuthConfig{Users: users})
	if err := os.WriteFile(filepath.Join(s.SchemaDir, "auth.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return s
}

// O163: tunnel ortida hamma 127.0.0.1 dan keladi. Bitta hisobga xato parollar faqat şu hisobni töxtatadi.
func TestLogin_BehindTunnel(t *testing.T) {
	s := usersServer(t)
	const tunnel = "127.0.0.1:5000"
	for i := range loginMaxFailures {
		if code := loginFrom(s, tunnel, "203.0.113.9", "u0", "xato-parol"); code != http.StatusUnauthorized {
			t.Fatalf("uriniş %d: %d", i, code)
		}
	}
	if code := loginFrom(s, tunnel, "198.51.100.7", "u0", "secret-pass"); code != http.StatusTooManyRequests {
		t.Errorf("parol taxmin qilinayotgan hisob toxtatilişi kerak: %d", code)
	}
	entered := 0
	for i := 1; i < 10; i++ {
		u := fmt.Sprintf("u%d", i)
		if loginKey("127.0.0.1", u) == loginKey("127.0.0.1", "u0") {
			continue // 1024 guruhdan bittasiga tuşdi
		}
		if code := loginFrom(s, tunnel, "198.51.100.7", u, "secret-pass"); code != http.StatusOK {
			t.Errorf("boşqa foydalanuvçi %s kira olmadi: %d", u, code)
		}
		entered++
	}
	if entered < 5 {
		t.Errorf("hisoblar ajratilmagan: %d", entered)
	}
	// Soxta nomlar hisobni çeksiz köpaytirmaydi.
	for i := range 3000 {
		loginKeyed := loginKey("127.0.0.1", fmt.Sprint("soxta", i))
		if slot, _ := s.login.begin(t.Context(), loginKeyed, "", s.loginNow); slot != nil {
			slot.fail(s.loginNow())
		}
	}
	if n := len(s.login.byIP); n > 1100 {
		t.Errorf("hisob yozuvlari: %d", n)
	}
}

// Işonçli proksi berilsa çeklov mijozning öz manzili böyiça: soxta yozuv bilan çetlab bölmaydi, boşqalar bloklanmaydi.
func TestLogin_TrustedProxy(t *testing.T) {
	s := usersServer(t)
	var err error
	if s.TrustedProxies, err = ParseTrustedProxies("10.0.0.5, 127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	const proxy = "10.0.0.5:5000"
	for i := range loginMaxFailures {
		if code := loginFrom(s, proxy, fmt.Sprintf("1.1.1.%d, 203.0.113.9", i), fmt.Sprintf("u%d", i), "xato-parol"); code != http.StatusUnauthorized {
			t.Fatalf("uriniş %d: %d", i, code)
		}
	}
	if code := loginFrom(s, proxy, "9.9.9.9, 203.0.113.9", "u9", "secret-pass"); code != http.StatusTooManyRequests {
		t.Errorf("manzil bloklanişi kerak: %d", code)
	}
	if code := loginFrom(s, proxy, "198.51.100.7", "u0", "secret-pass"); code != http.StatusOK {
		t.Errorf("boşqa manzil: %d", code)
	}
}

func TestClientIP(t *testing.T) {
	trusted, err := ParseTrustedProxies("127.0.0.1,::1, 10.1.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{TrustedProxies: trusted}
	for _, c := range []struct{ remote, xff, want string }{
		{"192.168.1.7:1", "5.5.5.5", "192.168.1.7"}, // işonçsiz manzil sarlavhasi öqilmaydi
		{"127.0.0.1:1", "", "127.0.0.1"},
		{"127.0.0.1:1", "5.5.5.5", "5.5.5.5"},
		{"[::1]:1", "1.1.1.1, 5.5.5.5, 10.1.2.3", "5.5.5.5"},
		{"[::ffff:10.1.9.9]:1", "5.5.5.5:443", "5.5.5.5"},
		{"127.0.0.1:1", "[2001:db8::7]:80", "2001:db8::7"},
		{"127.0.0.1:1", "5.5.5.5, buzuq", "127.0.0.1"},
		{"127.0.0.1:1", "10.1.0.1, 127.0.0.1", "127.0.0.1"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := s.clientIP(r); got != c.want {
			t.Errorf("%s %q: %s, kerak %s", c.remote, c.xff, got, c.want)
		}
	}
	for _, bad := range []string{"nginx", "10.0.0.0/99", "0.0.0.0/0", "::/0"} {
		if _, err := ParseTrustedProxies(bad); err == nil {
			t.Errorf("%s qabul qilindi", bad)
		}
	}
}
