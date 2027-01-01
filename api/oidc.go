package api

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
)

// OIDC bilan kirish (Single Sign-On, 2026-10-02) — "authorization code" oqimi + PKCE, faqat standart kutubxona.
// Sozlama fayli `oidc.json` (auth.json yonida; yo'q bo'lsa — SSO o'chiq):
//
//	{"name": "Company SSO", "issuer": "https://idp.example", "client_id": "...", "client_secret": "...",
//	 "redirect_url": "http://127.0.0.1:8080/api/v1/auth/oidc/callback",
//	 "username_claim": "email", "allowed_email_domains": ["example.com"],
//	 "auto_create": true, "default_roles": ["Storekeeper"]}
//
// Oqim: GET /auth/oidc/login -> IdP -> GET /auth/oidc/callback (kod almashinuvi, ID token imzosi RS256 + JWKS,
// iss/aud/exp/nonce tekshiruvi) -> mavjud foydalanuvchi (nomi = username_claim) YOKI auto_create bo'lsa default_roles
// bilan yangi (parolsiz: Hash bo'sh — parol bilan kirib bo'lmaydi) -> sessiya tokeni
// UI'ga POST /auth/oidc/session javobida. Oqim uni boşlagan brauzerga cookie bilan bog'langan (O165): aks holda begona havola odamni
// boşqa hisobga sezdirmay kiritib qöyardi. Token manzilda uzatilmaydi.
// Ruxsatlar baribir IRMOQ rollari bilan (RBAC/RLS); SSO faqat "kim ekanini" tasdiqlaydi.
// Bloklangan (disabled) foydalanuvchi SSO bilan ham kira olmaydi. Autentifikatsiya yoqilmagan (foydalanuvchilar
// yo'q) bo'lsa SSO rad etiladi — birinchi foydalanuvchi (admin) parol bilan yaratiladi.
// Qamrovdan tashqari: ES256/PS256 imzolar, refresh token, IdP tomonidan chiqish (single logout), guruh claim'lari -> rol.

type oidcConfig struct {
	Name                string   `json:"name"`
	Issuer              string   `json:"issuer"`
	ClientID            string   `json:"client_id"`
	ClientSecret        string   `json:"client_secret"`
	RedirectURL         string   `json:"redirect_url"`
	UsernameClaim       string   `json:"username_claim"`
	AllowedEmailDomains []string `json:"allowed_email_domains"`
	AutoCreate          bool     `json:"auto_create"`
	DefaultRoles        []string `json:"default_roles"`
	// GroupsClaim + RoleMap (2026-10-02): IdP guruhlari -> IRMOQ rollari. Har kirishda SSO-foydalanuvchi (parolsiz) rollari
	// guruhlarga qarab yangilanadi; mos guruh yo'q bo'lsa — default_roles. Parolli (administrator yaratgan) foydalanuvchi rollari
	// tegilmaydi. admin roliga xaritalash mumkin emas.
	GroupsClaim string            `json:"groups_claim"`
	RoleMap     map[string]string `json:"role_map"`
}

// oidcFile — auth fayli yonidagi oidc.json yo'li ("" — auth fayli yo'q).
func (s *Server) oidcFile() string {
	p := s.authFile()
	if p == "" {
		return ""
	}
	if strings.HasSuffix(p, "auth.json") {
		return strings.TrimSuffix(p, "auth.json") + "oidc.json"
	}
	return p + ".oidc.json"
}

func (s *Server) loadOIDC() (*oidcConfig, error) {
	path := s.oidcFile()
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var c oidcConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("oidc.json: %w", err)
	}
	if c.Issuer == "" || c.ClientID == "" || c.RedirectURL == "" {
		return nil, fmt.Errorf("oidc.json: issuer, client_id va redirect_url majburiy")
	}
	if c.UsernameClaim == "" {
		c.UsernameClaim = "email"
	}
	if c.Name == "" {
		c.Name = "SSO"
	}
	c.Issuer = strings.TrimRight(c.Issuer, "/")
	return &c, nil
}

// --- oqim holati (xotirada) ---

type oidcFlow struct {
	verifier, nonce string
	browser         string // oqimni boşlagan brauzer (oidcCookie)
	expires         time.Time
}

// oidcDone - tugagan kiriş: shu brauzerning sahifasi sessiyani bir marta olib ketadi.
type oidcDone struct {
	token   string
	expires time.Time
}

// oidcCookie - brauzer belgisi; faqat SSO yöllariga yuboriladi va skriptga körinmaydi.
const oidcCookie = "irmoq_sso"

func oidcBrowser(r *http.Request) string {
	c, err := r.Cookie(oidcCookie)
	if err != nil || len(c.Value) < 20 {
		return ""
	}
	return c.Value
}

type oidcState struct {
	mu    sync.Mutex
	flows map[string]oidcFlow
	done  map[string]oidcDone // kalit - brauzer belgisi

	discMu sync.Mutex
	disc   *oidcDiscovery
	jwks   map[string]*rsa.PublicKey
	jwksAt time.Time
}

type oidcDiscovery struct {
	Authorization string `json:"authorization_endpoint"`
	Token         string `json:"token_endpoint"`
	JWKSURI       string `json:"jwks_uri"`
	Issuer        string `json:"issuer"`
}

func randToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *Server) oidcClient() *http.Client {
	if s.OIDCHTTP != nil {
		return s.OIDCHTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (s *Server) oidcGetJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := s.oidcClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", u, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v)
}

func (s *Server) oidcDiscover(ctx context.Context, c *oidcConfig) (*oidcDiscovery, error) {
	s.oidc.discMu.Lock()
	defer s.oidc.discMu.Unlock()
	if s.oidc.disc != nil {
		return s.oidc.disc, nil
	}
	var d oidcDiscovery
	if err := s.oidcGetJSON(ctx, c.Issuer+"/.well-known/openid-configuration", &d); err != nil {
		return nil, fmt.Errorf("OIDC discovery: %w", err)
	}
	if d.Authorization == "" || d.Token == "" || d.JWKSURI == "" {
		return nil, fmt.Errorf("OIDC discovery to'liq emas")
	}
	if strings.TrimRight(d.Issuer, "/") != c.Issuer {
		return nil, fmt.Errorf("OIDC discovery: issuer mos emas (%q)", d.Issuer)
	}
	s.oidc.disc = &d
	return &d, nil
}

// oidcKey — kid bo'yicha RSA ochiq kalit (JWKS 10 daqiqa keshlanadi; noma'lum kid — bir marta qayta yuklanadi).
func (s *Server) oidcKey(ctx context.Context, d *oidcDiscovery, kid string) (*rsa.PublicKey, error) {
	s.oidc.discMu.Lock()
	defer s.oidc.discMu.Unlock()
	if s.oidc.jwks != nil && time.Since(s.oidc.jwksAt) < 10*time.Minute {
		if k, ok := s.oidc.jwks[kid]; ok {
			return k, nil
		}
	}
	var set struct {
		Keys []struct {
			Kty, Kid, N, E string
		} `json:"keys"`
	}
	if err := s.oidcGetJSON(ctx, d.JWKSURI, &set); err != nil {
		return nil, fmt.Errorf("JWKS: %w", err)
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		if k.Kty != "RSA" {
			continue
		}
		nb, err1 := base64.RawURLEncoding.DecodeString(k.N)
		eb, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(eb) == 0 || len(eb) > 4 {
			continue
		}
		e := 0
		for _, b := range eb {
			e = e<<8 | int(b)
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}
	}
	s.oidc.jwks, s.oidc.jwksAt = keys, time.Now()
	if k, ok := keys[kid]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("JWKS'da %q kalit yo'q", kid)
}

// verifyIDToken — RS256 imzo va iss/aud/exp/nonce tekshiruvi; claim'lar qaytadi.
func (s *Server) verifyIDToken(ctx context.Context, c *oidcConfig, d *oidcDiscovery, token, nonce string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("ID token shakli noto'g'ri")
	}
	var hdr struct{ Alg, Kid string }
	hb, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(hb, &hdr) != nil {
		return nil, fmt.Errorf("ID token sarlavhasi o'qilmadi")
	}
	if hdr.Alg != "RS256" { // "none" va simmetrik algoritmlar ATAYLAB rad etiladi
		return nil, fmt.Errorf("ID token algoritmi %q qo'llab-quvvatlanmaydi (faqat RS256)", hdr.Alg)
	}
	key, err := s.oidcKey(ctx, d, hdr.Kid)
	if err != nil {
		return nil, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, fmt.Errorf("ID token imzosi o'qilmadi")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig); err != nil {
		return nil, fmt.Errorf("ID token imzosi noto'g'ri")
	}
	pb, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("ID token tanasi o'qilmadi")
	}
	var claims map[string]any
	if err := json.Unmarshal(pb, &claims); err != nil {
		return nil, fmt.Errorf("ID token tanasi o'qilmadi")
	}
	if iss, _ := claims["iss"].(string); strings.TrimRight(iss, "/") != c.Issuer {
		return nil, fmt.Errorf("ID token issuer'i mos emas")
	}
	okAud := false
	switch a := claims["aud"].(type) {
	case string:
		okAud = a == c.ClientID
	case []any:
		for _, x := range a {
			okAud = okAud || x == c.ClientID
		}
	}
	if !okAud {
		return nil, fmt.Errorf("ID token auditoriyasi (aud) mos emas")
	}
	exp, _ := claims["exp"].(float64)
	if exp == 0 || s.loginNow().Unix() >= int64(exp) {
		return nil, fmt.Errorf("ID token muddati tugagan")
	}
	if n, _ := claims["nonce"].(string); n != nonce {
		return nil, fmt.Errorf("ID token nonce'si mos emas")
	}
	return claims, nil
}

// GET /api/v1/auth/oidc/status — UI "SSO bilan kirish" tugmasini ko'rsatadimi (autentifikatsiyasiz).
func (s *Server) handleOIDCStatus(w http.ResponseWriter, r *http.Request) {
	c, err := s.loadOIDC()
	if err != nil || c == nil {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "name": c.Name})
}

// GET /api/v1/auth/oidc/login — IdP'ga yo'naltiradi.
func (s *Server) handleOIDCLogin(w http.ResponseWriter, r *http.Request) {
	c, err := s.loadOIDC()
	if err != nil || c == nil {
		http.Error(w, "SSO sozlanmagan", http.StatusNotFound)
		return
	}
	back, err := url.Parse(c.RedirectURL)
	if err != nil {
		http.Error(w, "redirect_url: "+err.Error(), http.StatusInternalServerError)
		return
	}
	// Sahifa boşqa nom bilan oçilgan (localhost, IdP esa domenga qaytaradi): cookie qaytiş manzilida qolişi uçun avval öşa yerga.
	// Proksi Host'ni almaştirgan bölişi mumkin, şuning uçun faqat bir marta.
	if !strings.EqualFold(back.Host, r.Host) && !r.URL.Query().Has("here") {
		http.Redirect(w, r, back.Scheme+"://"+back.Host+"/api/v1/auth/oidc/login?here=1", http.StatusFound)
		return
	}
	d, err := s.oidcDiscover(r.Context(), c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	browser := oidcBrowser(r)
	if browser == "" {
		if browser, err = randToken(24); err != nil {
			http.Error(w, "tasodifiy qiymat olinmadi", http.StatusInternalServerError)
			return
		}
		// Lax: IdP'dan qaytiş boşqa saytdan keladi, Strict cookie u yerda yuborilmaydi.
		http.SetCookie(w, &http.Cookie{Name: oidcCookie, Value: browser, Path: "/api/v1/auth/oidc", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: back.Scheme == "https"})
	}
	state, err1 := randToken(24)
	nonce, err2 := randToken(24)
	verifier, err3 := randToken(48)
	if err1 != nil || err2 != nil || err3 != nil {
		http.Error(w, "tasodifiy qiymat olinmadi", http.StatusInternalServerError)
		return
	}
	s.oidc.mu.Lock()
	if s.oidc.flows == nil {
		s.oidc.flows = map[string]oidcFlow{}
	}
	now := s.loginNow()
	for k, f := range s.oidc.flows { // eskirganlarni tozalash
		if now.After(f.expires) {
			delete(s.oidc.flows, k)
		}
	}
	s.oidc.flows[state] = oidcFlow{verifier: verifier, nonce: nonce, browser: browser, expires: now.Add(10 * time.Minute)}
	s.oidc.mu.Unlock()

	ch := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {c.ClientID}, "redirect_uri": {c.RedirectURL},
		"scope": {"openid email profile"}, "state": {state}, "nonce": {nonce},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(ch[:])}, "code_challenge_method": {"S256"},
	}
	sep := "?"
	if strings.Contains(d.Authorization, "?") {
		sep = "&"
	}
	http.Redirect(w, r, d.Authorization+sep+q.Encode(), http.StatusFound)
}

func oidcFail(w http.ResponseWriter, status int, msg string) {
	http.Error(w, msg, status)
}

// GET /api/v1/auth/oidc/callback — kodni almashtiradi, token'ni tekshiradi, sessiya beradi.
func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	c, err := s.loadOIDC()
	if err != nil || c == nil {
		oidcFail(w, http.StatusNotFound, "SSO sozlanmagan")
		return
	}
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		oidcFail(w, http.StatusUnauthorized, "IdP xatosi: "+e)
		return
	}
	s.oidc.mu.Lock()
	flow, ok := s.oidc.flows[q.Get("state")]
	delete(s.oidc.flows, q.Get("state")) // bir martalik
	s.oidc.mu.Unlock()
	if !ok || flow.browser != oidcBrowser(r) || s.loginNow().After(flow.expires) || q.Get("code") == "" {
		oidcFail(w, http.StatusBadRequest, "state yaroqsiz yoki muddati o'tgan")
		return
	}
	d, err := s.oidcDiscover(r.Context(), c)
	if err != nil {
		oidcFail(w, http.StatusBadGateway, err.Error())
		return
	}

	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {q.Get("code")}, "redirect_uri": {c.RedirectURL},
		"client_id": {c.ClientID}, "client_secret": {c.ClientSecret}, "code_verifier": {flow.verifier},
	}
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, d.Token, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.oidcClient().Do(req)
	if err != nil {
		oidcFail(w, http.StatusBadGateway, "token almashinuvi: "+err.Error())
		return
	}
	defer resp.Body.Close()
	var tok struct {
		IDToken string `json:"id_token"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tok) != nil || tok.IDToken == "" {
		oidcFail(w, http.StatusUnauthorized, "IdP token bermadi")
		return
	}
	claims, err := s.verifyIDToken(r.Context(), c, d, tok.IDToken, flow.nonce)
	if err != nil {
		oidcFail(w, http.StatusUnauthorized, err.Error())
		return
	}
	username, _ := claims[c.UsernameClaim].(string)
	if username == "" || !userNameRe.MatchString(username) {
		oidcFail(w, http.StatusUnauthorized, "foydalanuvchi nomi (claim "+c.UsernameClaim+") yo'q yoki yaroqsiz")
		return
	}
	if v, has := claims["email_verified"]; has && c.UsernameClaim == "email" && v != true {
		oidcFail(w, http.StatusUnauthorized, "email tasdiqlanmagan")
		return
	}
	if len(c.AllowedEmailDomains) > 0 {
		email, _ := claims["email"].(string)
		dom := email[strings.LastIndex(email, "@")+1:]
		allowed := false
		for _, a := range c.AllowedEmailDomains {
			allowed = allowed || strings.EqualFold(a, dom)
		}
		if !allowed {
			oidcFail(w, http.StatusForbidden, "bu email domeniga ruxsat yo'q")
			return
		}
	}

	authFileMu.Lock()
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil || !cfg.enabled() {
		authFileMu.Unlock()
		oidcFail(w, http.StatusForbidden, "avval parol bilan administrator yarating (autentifikatsiya yoqilmagan)")
		return
	}
	user, exists := cfg.Users[username]
	if !exists {
		if !c.AutoCreate {
			authFileMu.Unlock()
			oidcFail(w, http.StatusForbidden, "foydalanuvchi IRMOQ'da yo'q — administrator avval yaratsin")
			return
		}
		for _, rn := range c.DefaultRoles {
			if strings.EqualFold(rn, metadata.AdminRole) {
				authFileMu.Unlock()
				oidcFail(w, http.StatusInternalServerError, "default_roles ichida admin bo'lishi mumkin emas")
				return
			}
			if _, ok := s.reg().Roles[rn]; !ok {
				authFileMu.Unlock()
				oidcFail(w, http.StatusInternalServerError, "default_roles: noma'lum rol "+rn)
				return
			}
		}
		dropUserTokens(cfg, username) // şu nomli, öçirilgan foydalanuvçidan qolgan kirişlar (users.go)
		if err := s.dropUserAccess(r.Context(), username); err != nil {
			authFileMu.Unlock()
			oidcFail(w, http.StatusInternalServerError, err.Error())
			return
		}
		user = UserEntry{ID: uuid.NewString(), Roles: c.DefaultRoles} // Hash bo'sh — parol bilan kirib bo'lmaydi
		cfg.Users[username] = user
		if err := saveAuthConfig(s.authFile(), cfg); err != nil {
			authFileMu.Unlock()
			oidcFail(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if len(c.RoleMap) > 0 && user.Hash == "" {
		roles, rerr := s.mapGroupRoles(c, claims)
		if rerr != nil {
			authFileMu.Unlock()
			oidcFail(w, http.StatusInternalServerError, rerr.Error())
			return
		}
		if fmt.Sprint(roles) != fmt.Sprint(user.Roles) {
			user.Roles = roles
			cfg.Users[username] = user
			if err := saveAuthConfig(s.authFile(), cfg); err != nil {
				authFileMu.Unlock()
				oidcFail(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
	}
	if user.Disabled {
		authFileMu.Unlock()
		oidcFail(w, http.StatusForbidden, "foydalanuvchi bloklangan")
		return
	}
	token, err := sessionManager.CreateSession(username, user.stamp()) // qulf içida: newSession kabi
	authFileMu.Unlock()
	if err != nil {
		oidcFail(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.recheckLive() // guruhlardan kelgan rol özgargan bölişi mumkin
	s.oidc.mu.Lock()
	if s.oidc.done == nil {
		s.oidc.done = map[string]oidcDone{}
	}
	now := s.loginNow()
	for k, x := range s.oidc.done {
		if now.After(x.expires) {
			delete(s.oidc.done, k)
		}
	}
	s.oidc.done[flow.browser] = oidcDone{token: token, expires: now.Add(time.Minute)}
	s.oidc.mu.Unlock()
	http.Redirect(w, r, "/#sso", http.StatusFound)
}

// mapGroupRoles — ID token'dagi guruhlar (matn yoki matnlar massivi) -> IRMOQ rollari (takrorsiz, tartiblangan).
func (s *Server) mapGroupRoles(c *oidcConfig, claims map[string]any) ([]string, error) {
	var groups []string
	switch g := claims[c.GroupsClaim].(type) {
	case string:
		groups = []string{g}
	case []any:
		for _, x := range g {
			if str, ok := x.(string); ok {
				groups = append(groups, str)
			}
		}
	}
	set := map[string]bool{}
	for _, g := range groups {
		if role, ok := c.RoleMap[g]; ok {
			if strings.EqualFold(role, metadata.AdminRole) {
				return nil, fmt.Errorf("role_map: admin roliga xaritalash mumkin emas")
			}
			if _, ok := s.reg().Roles[role]; !ok {
				return nil, fmt.Errorf("role_map: noma'lum rol %q", role)
			}
			set[role] = true
		}
	}
	if len(set) == 0 {
		return c.DefaultRoles, nil
	}
	roles := make([]string, 0, len(set))
	for r := range set {
		roles = append(roles, r)
	}
	sort.Strings(roles)
	return roles, nil
}

// POST /api/v1/auth/oidc/session - tugagan SSO kirişining tokeni, faqat uni boşlagan brauzerga va bir marta.
func (s *Server) handleOIDCSession(w http.ResponseWriter, r *http.Request) {
	browser := oidcBrowser(r)
	s.oidc.mu.Lock()
	x, ok := s.oidc.done[browser]
	delete(s.oidc.done, browser)
	s.oidc.mu.Unlock()
	if !ok || s.loginNow().After(x.expires) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "tugallangan SSO kirişi yöq", "code": "auth_required"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"token": x.token})
}
