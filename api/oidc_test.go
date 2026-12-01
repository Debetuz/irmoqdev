package api

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Soxta IdP (discovery, JWKS, token) — OIDC oqimini haqiqiy tarmoq/provayder siz sinash.
type fakeIdP struct {
	srv   *httptest.Server
	key   *rsa.PrivateKey
	nonce string // oxirgi login'dan
	claim map[string]any
	alg   string
}

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIdP{key: key, alg: "RS256"}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer": f.srv.URL, "authorization_endpoint": f.srv.URL + "/authorize",
			"token_endpoint": f.srv.URL + "/token", "jwks_uri": f.srv.URL + "/jwks",
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString([]byte{1, 0, 1}),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("code") != "good-code" || r.Form.Get("code_verifier") == "" {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		claims := map[string]any{"iss": f.srv.URL, "aud": "irmoq", "exp": time.Now().Add(time.Hour).Unix(), "nonce": f.nonce}
		for k, v := range f.claim {
			claims[k] = v
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": f.sign(claims)})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIdP) sign(claims map[string]any) string {
	b64 := func(v any) string { raw, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(raw) }
	head := b64(map[string]string{"alg": f.alg, "kid": "k1"})
	body := b64(claims)
	sum := sha256.Sum256([]byte(head + "." + body))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	return head + "." + body + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestOIDC_Flow(t *testing.T) {
	dir := t.TempDir()
	authPath := filepath.Join(dir, "auth.json")
	idp := newFakeIdP(t)
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	cfg := map[string]any{
		"name": "Test SSO", "issuer": idp.srv.URL, "client_id": "irmoq", "client_secret": "s",
		"redirect_url": base + "/api/v1/auth/oidc/callback", "auto_create": true, "default_roles": []string{"Storekeeper"},
		"allowed_email_domains": []string{"example.com"},
	}
	raw, _ := json.Marshal(cfg)
	if err := os.WriteFile(filepath.Join(dir, "oidc.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	// Status: yoqilgan.
	if _, st := rbacCall(t, "GET", base+"/api/v1/auth/oidc/status", "", nil); st["enabled"] != true || st["name"] != "Test SSO" {
		t.Fatalf("status: %v", st)
	}

	// Autentifikatsiya yoqilmagan (foydalanuvchilar yo'q) — SSO rad etiladi.
	start := func() (state string) {
		t.Helper()
		resp, err := noRedirect.Get(base + "/api/v1/auth/oidc/login")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		loc, _ := url.Parse(resp.Header.Get("Location"))
		if resp.StatusCode != http.StatusFound || !strings.HasPrefix(resp.Header.Get("Location"), idp.srv.URL+"/authorize") {
			t.Fatalf("login redirect: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		q := loc.Query()
		if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("client_id") != "irmoq" {
			t.Fatalf("PKCE/params: %v", q)
		}
		idp.nonce = q.Get("nonce")
		return q.Get("state")
	}
	callback := func(state, code string) *http.Response {
		t.Helper()
		resp, err := noRedirect.Get(base + "/api/v1/auth/oidc/callback?code=" + code + "&state=" + url.QueryEscape(state))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	idp.claim = map[string]any{"email": "ali@example.com", "email_verified": true}
	if r := callback(start(), "good-code"); r.StatusCode != http.StatusForbidden {
		t.Fatalf("auth yoqilmagan: %d", r.StatusCode)
	}

	// Admin yaratiladi (parol bilan) — endi SSO ishlaydi.
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": "correct-horse-1"})
	admin := rbacLogin(t, base, "boss", "correct-horse-1")

	// 1) To'g'ri oqim: auto_create -> Storekeeper roli, token fragment'da.
	r := callback(start(), "good-code")
	if r.StatusCode != http.StatusFound || !strings.HasPrefix(r.Header.Get("Location"), "/#oidc_token=") {
		t.Fatalf("callback: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	tok, _ := url.QueryUnescape(strings.TrimPrefix(r.Header.Get("Location"), "/#oidc_token="))
	if _, me := rbacCall(t, "GET", base+"/api/v1/auth/me", tok, nil); me["name"] != "ali@example.com" || me["admin"] != false {
		t.Errorf("me: %v", me)
	}
	// Parol bilan SSO-foydalanuvchi kira olmaydi.
	if code, _ := rbacCall(t, "POST", base+"/api/v1/auth/login", "", map[string]string{"username": "ali@example.com", "password": ""}); code != http.StatusUnauthorized {
		t.Errorf("parolsiz kirish: %d", code)
	}

	// 2) Rad etiladigan holatlar.
	st := start()
	if r := callback(st, "bad-code"); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("noto'g'ri kod: %d", r.StatusCode)
	}
	if r := callback(st, "good-code"); r.StatusCode != http.StatusBadRequest { // state bir martalik
		t.Errorf("state qayta ishlatildi: %d", r.StatusCode)
	}
	if r := callback("nomalum", "good-code"); r.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum state: %d", r.StatusCode)
	}
	cases := map[string]func(){
		"begona domen":   func() { idp.claim = map[string]any{"email": "x@evil.com", "email_verified": true} },
		"tasdiqlanmagan": func() { idp.claim = map[string]any{"email": "y@example.com", "email_verified": false} },
		"begona aud":     func() { idp.claim = map[string]any{"email": "z@example.com", "aud": "boshqa"} },
		"muddati o'tgan": func() { idp.claim = map[string]any{"email": "z@example.com", "exp": time.Now().Add(-time.Hour).Unix()} },
		"noto'g'ri nonce": func() {
			idp.claim = map[string]any{"email": "z@example.com", "nonce": "boshqa"}
		},
	}
	for name, set := range cases {
		set()
		if r := callback(start(), "good-code"); r.StatusCode < 400 {
			t.Errorf("%s: rad etilishi kerak edi, %d", name, r.StatusCode)
		}
	}
	idp.claim = map[string]any{"email": "q@example.com", "email_verified": true}
	idp.alg = "none"
	if r := callback(start(), "good-code"); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("alg=none: %d", r.StatusCode)
	}
	idp.alg = "RS256"

	// 3) Bloklangan foydalanuvchi SSO bilan ham kira olmaydi.
	rbacCall(t, "PUT", base+"/api/v1/users/ali@example.com", admin, map[string]any{"disabled": true})
	idp.claim = map[string]any{"email": "ali@example.com", "email_verified": true}
	if r := callback(start(), "good-code"); r.StatusCode != http.StatusForbidden {
		t.Errorf("bloklangan: %d", r.StatusCode)
	}
}

func TestOIDC_Disabled(t *testing.T) {
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = filepath.Join(t.TempDir(), "auth.json") })
	if _, st := rbacCall(t, "GET", ts.URL+"/api/v1/auth/oidc/status", "", nil); st["enabled"] != false {
		t.Errorf("status: %v", st)
	}
	resp, _ := http.Get(ts.URL + "/api/v1/auth/oidc/login")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("login sozlamasiz: %d", resp.StatusCode)
	}
}
