package launcher

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Launcher tarmoqqa oçilgan (-addr 0.0.0.0:9000), parol hali qöyilmagan: boşqa kompyuter uni boşqara olmaydi va birinçi parolni ham
// qöya olmaydi (O218). Şu kompyuterdan avvalgidek. Namuna - api/lan.go (B68).
func TestLauncher_LANWithoutPassword(t *testing.T) {
	s := loginTestServer(t)
	s.Addr, s.Store, s.Manager = "0.0.0.0:9000", NewStore(filepath.Join(t.TempDir(), "launcher.json")), NewManager()
	h := s.Routes()
	send := func(remote, host, method, path, body string, headers ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		req.RemoteAddr = remote
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	const lan, lanHost, own, ownHost = "192.168.1.50:50000", "192.168.1.10:9000", "127.0.0.1:50000", "127.0.0.1:9000"
	requests := []struct{ method, path, body string }{
		{"GET", "/api/bases", ""},
		{"POST", "/api/bases", `{"name":"x"}`},
		{"POST", "/api/bases/x/start", ""},
		{"GET", "/api/platform-update", ""},
		{"POST", "/api/auth/login", `{"password":""}`},
		{"POST", "/api/auth/setup", `{"password":"begona-parol-1"}`}, // oxirida: ötib ketsa parol qöyiladi
	}
	refused := func(name, remote, host string, headers ...string) {
		t.Helper()
		if err := os.Remove(authFile(t)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		for _, c := range requests {
			rec := send(remote, host, c.method, c.path, c.body, headers...)
			var out struct{ Code, Token string }
			_ = json.Unmarshal(rec.Body.Bytes(), &out)
			if rec.Code != http.StatusForbidden || out.Code != codeLANAuth || out.Token != "" {
				t.Errorf("%s: %s %s = %d %s, kutilgan 403 %s", name, c.method, c.path, rec.Code, rec.Body, codeLANAuth)
			}
		}
		if _, err := os.Stat(authFile(t)); !os.IsNotExist(err) {
			t.Errorf("%s: begona parol qöyildi", name)
		}
	}
	refused("tarmoqdan", lan, lanHost)
	refused("tarmoqdan, Host soxta", lan, ownHost)
	refused("proksi orqali", own, ownHost, "X-Forwarded-For", "203.0.113.7")
	refused("tunnel, sarlavhasiz", own, lanHost)

	// Sahifaning özi oçiladi: nima qiliş kerakligini u aytadi.
	if rec := send(lan, lanHost, "GET", "/", ""); rec.Code != http.StatusOK {
		t.Errorf("sahifa: %d", rec.Code)
	}
	if rec := send(own, ownHost, "GET", "/api/bases", ""); rec.Code != http.StatusOK {
		t.Errorf("şu kompyuterdan: %d %s", rec.Code, rec.Body)
	}
	if rec := send("[::1]:50000", "localhost:9000", "GET", "/api/bases", ""); rec.Code != http.StatusOK {
		t.Errorf("şu kompyuterdan, IPv6: %d %s", rec.Code, rec.Body)
	}
	if rec := send(own, ownHost, "POST", "/api/auth/setup", `{"password":"egasi-parol-1"}`); rec.Code != http.StatusOK {
		t.Fatalf("şu kompyuterdan parol qöyiş: %d %s", rec.Code, rec.Body)
	}

	// Parol qöyilgaç tarmoqdan ham parol bilan kiriladi.
	if rec := send(lan, lanHost, "GET", "/api/bases", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("parolsiz: %d, kutilgan 401", rec.Code)
	}
	var in struct{ Token string }
	rec := send(lan, lanHost, "POST", "/api/auth/login", `{"password":"egasi-parol-1"}`)
	if _ = json.Unmarshal(rec.Body.Bytes(), &in); rec.Code != http.StatusOK || in.Token == "" {
		t.Fatalf("tarmoqdan kiriş: %d %s", rec.Code, rec.Body)
	}
	if rec := send(lan, lanHost, "GET", "/api/bases", "", "Authorization", "Bearer "+in.Token); rec.Code != http.StatusOK {
		t.Errorf("tarmoqdan, sessiya bilan: %d %s", rec.Code, rec.Body)
	}

	// Buzilgan parol fayli "parol yöq" degani emas: hamma uçun yopiq.
	if err := os.WriteFile(authFile(t), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, from := range [][2]string{{lan, lanHost}, {own, ownHost}} {
		if rec := send(from[0], from[1], "GET", "/api/bases", ""); rec.Code != http.StatusInternalServerError {
			t.Errorf("buzilgan fayl, %s: %d, kutilgan 500", from[0], rec.Code)
		}
	}
}
