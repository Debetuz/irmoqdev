package uitest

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
	"testing"
	"time"
)

// startIdP - SSO serveri: söralgan zahoti email egasini tasdiqlaydi.
func startIdP(t *testing.T, email string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	nonce, base := "", ""
	b64 := base64.RawURLEncoding.EncodeToString
	part := func(v any) string { raw, _ := json.Marshal(v); return b64(raw) }
	mux := http.NewServeMux()
	reply := func(path string, f func(r *http.Request) any) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(f(r)) })
	}
	reply("/.well-known/openid-configuration", func(*http.Request) any {
		return map[string]string{"issuer": base, "authorization_endpoint": base + "/authorize", "token_endpoint": base + "/token", "jwks_uri": base + "/jwks"}
	})
	reply("/jwks", func(*http.Request) any {
		return map[string]any{"keys": []map[string]string{{"kty": "RSA", "kid": "k", "n": b64(key.N.Bytes()), "e": b64([]byte{1, 0, 1})}}}
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		nonce = q.Get("nonce")
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=c&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	reply("/token", func(*http.Request) any {
		body := part(map[string]string{"alg": "RS256", "kid": "k"}) + "." + part(map[string]any{"iss": base, "aud": "irmoq", "nonce": nonce,
			"exp": time.Now().Add(time.Hour).Unix(), "email": email, "email_verified": true})
		sum := sha256.Sum256([]byte(body))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
		return map[string]string{"id_token": body + "." + b64(sig)}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base = srv.URL
	return base
}

// SSO bilan kiriş işlaydi, begona havola esa odamni boşqa hisobga kiritib qöymaydi (O165).
func TestUI_SSO(t *testing.T) {
	a := startApp(t)
	const pass = "uitest-parol-1"
	a.call("POST", "/users", map[string]any{"name": "boss", "password": pass, "roles": []string{"admin"}}, nil)
	var login struct {
		Token string `json:"token"`
	}
	a.call("POST", "/auth/login", map[string]any{"username": "boss", "password": pass}, &login)
	a.token = login.Token
	a.call("POST", "/users", map[string]any{"name": "ali@example.com", "password": pass, "roles": []string{"admin"}}, nil)
	raw, _ := json.Marshal(map[string]any{"name": "Kompaniya", "issuer": startIdP(t, "ali@example.com"), "client_id": "irmoq", "redirect_url": a.url + "/api/v1/auth/oidc/callback"})
	if err := os.WriteFile(filepath.Join(filepath.Dir(a.srv.AuthPath), "oidc.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	p := newPage(t, a.url)
	p.expectError("401")
	p.open("/")
	p.click("SSO", `document.querySelector('a[href="/api/v1/auth/oidc/login"]')`)
	p.until("kirdi", `location.hash === "#/" && !!localStorage.getItem("irmoq_token") && document.querySelectorAll("#nav a").length > 3`)
	who := func() string {
		p.do(`fetch("/api/v1/auth/me", { headers: { Authorization: "Bearer " + localStorage.getItem("irmoq_token") } }).then((r) => r.json()).then((m) => { window.who = m.name; })`)
		return p.str(`window.who`)
	}
	if got := who(); got != "ali@example.com" {
		t.Errorf("SSO hisobi: %q", got)
	}
	for _, link := range []string{"/#oidc_token=" + url.QueryEscape(login.Token), "/#sso"} {
		p.open("/healthz")
		p.open(link)
		p.until("sahifa oçildi", `document.querySelectorAll("#nav a").length > 3`)
		if got := who(); got != "ali@example.com" {
			t.Errorf("%s hisobni almaştirdi: %q", link, got)
		}
	}
}
