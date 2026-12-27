package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// B68: ochiq rejimda tarmoqdan kirish rad etiladi; foydalanuvchi yaratilgach - login bilan; /healthz har doim.
func TestLANGuardAndHealthz(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) {
		s.AuthPath = filepath.Join(testutil.TempDir(t), "auth.json")
		srv = s
	})
	h := srv.Routes()
	call := func(remote, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = remote
		req.Host = "127.0.0.1:8080" // manzil satri - shu kompyuter; tarmoqdan kelgani RemoteAddr bilan bilinadi
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := call("192.168.1.20:5000", "GET", "/api/v1/metadata"); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "lan_auth_required") {
		t.Fatalf("ochiq rejimda tarmoqdan: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call("192.168.1.20:5000", "GET", "/"); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "127.0.0.1") {
		t.Fatalf("UI sahifasi tarmoqdan: %d", rec.Code)
	}
	if rec := call("127.0.0.1:5000", "GET", "/api/v1/metadata"); rec.Code != http.StatusOK {
		t.Fatalf("loopback: %d", rec.Code)
	}
	if rec := call("[::1]:5000", "GET", "/api/v1/metadata"); rec.Code != http.StatusOK {
		t.Fatalf("IPv6 loopback: %d", rec.Code)
	}
	rec := call("192.168.1.20:5000", "GET", "/healthz")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("healthz: %d %s", rec.Code, rec.Body.String())
	}
	// Administrator yaratildi - tarmoqdan login talab qilinadi (403 emas, 401), keyin ishlaydi.
	const pw = "correct-horse-1"
	rbacCall(t, "POST", ts.URL+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw, "roles": []string{"admin"}})
	if rec := call("192.168.1.20:5000", "GET", "/api/v1/metadata"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("foydalanuvchi bor - tarmoqdan login so'ralishi kerak: %d", rec.Code)
	}
	tok := rbacLogin(t, ts.URL, "boss", pw)
	req := httptest.NewRequest("GET", "/api/v1/metadata", nil)
	req.RemoteAddr = "192.168.1.20:5000"
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login bilan tarmoqdan: %d", rec.Code)
	}
}

// localReq — httptest.NewRequest shu kompyuterdan (127.0.0.1): standart manzil 192.0.2.1 tarmoqdan kelgan deb
// hisoblanadi va ochiq rejimda LAN himoyasi uni rad etadi.
func localReq(method, target string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, target, body)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Host = "127.0.0.1:8080"
	return r
}

// B83: tunnel (Cloudflare, ngrok) va proksi so'rovni 127.0.0.1 dan uzatadi - ochiq rejimda bu ham rad etiladi.
func TestLANGuard_ProxyFromLoopback(t *testing.T) {
	var srv *Server
	testServerSQLiteDemoWith(t, nil, func(s *Server) {
		s.AuthPath = filepath.Join(testutil.TempDir(t), "auth.json")
		srv = s
	})
	h := srv.Routes()
	for _, hdr := range []string{"Cf-Connecting-Ip", "X-Forwarded-For", "X-Real-Ip", "Forwarded",
		// 2026-12-27 sinovi: boşqa proksi va CDN'lar qöyadigan sarlavhalar ham.
		"Via", "X-Forwarded-Proto", "X-Forwarded-Port", "True-Client-Ip", "X-Client-Ip", "X-Original-Forwarded-For", "Cf-Ray", "Fly-Client-Ip"} {
		req := localReq("GET", "/api/v1/metadata", nil)
		req.Header.Set(hdr, "203.0.113.5")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "lan_auth_required") {
			t.Fatalf("%s: %d %s", hdr, rec.Code, rec.Body.String())
		}
	}
	// Sarlavhasiz tunnel: sörov 127.0.0.1 dan keladi, lekin manzil satrida taşqi nom turadi.
	for _, host := range []string{"shop.example.com", "abc.trycloudflare.com:443", "192.168.1.20:8080"} {
		req := localReq("GET", "/api/v1/metadata", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("Host %s: %d", host, rec.Code)
		}
	}
	for _, host := range []string{"127.0.0.1:8080", "localhost:8080", "LOCALHOST", "[::1]:8080", "127.0.0.1"} {
		req := localReq("GET", "/api/v1/metadata", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("shu kompyuterdan (Host %s): %d", host, rec.Code)
		}
	}
}
