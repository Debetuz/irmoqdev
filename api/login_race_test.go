package api

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Parol tekşiruvi (bcrypt) qulfsiz va uzoq: şu orada parol almaşsa, hisob töxtatilsa, qayta yaratilsa yoki ikki bosqiçli
// kiriş tiklansa, eski maʼlumot bilan boşlangan kiriş sessiya olmaydi (Codex topilmasi, 2026-12-27). Avval olardi: eski
// sessiyalar öçirilgandan KEYIN yangisi berilib, u almaştirilgan parol bilan işlayverardi.
func TestSQLite_LoginDuringCredentialChange(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	now := time.Now()
	var srv *Server
	ts := testServerSQLiteReg(t, errInfoReg(t), func() time.Time { return now }, func(s *Server) { s.AuthPath = path; srv = s })
	base := ts.URL + "/api/v1/"
	const pw, pw2 = "correct-horse-1", "correct-horse-2"
	call := func(method, p, token string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, base+p, token, body)
		if code != want {
			t.Errorf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
		}
		return m
	}
	call("POST", "auth/setup", "", map[string]string{"username": "raceboss", "password": pw}, http.StatusOK)
	admin := rbacLogin(t, ts.URL, "raceboss", pw)
	create := func(name string) {
		t.Helper()
		call("POST", "users", admin, map[string]any{"name": name, "password": pw, "roles": []string{"Half"}}, http.StatusCreated)
	}

	// ikki bosqiçli kiriş yoqilgan foydalanuvçi
	create("race2fa")
	tok := rbacLogin(t, ts.URL, "race2fa", pw)
	secret, _ := call("POST", "auth/totp/setup", tok, map[string]any{}, http.StatusOK)["secret"].(string)
	raw, err := decodeTOTPSecret(secret)
	if err != nil {
		t.Fatal(err)
	}
	code := func() string { return totpCode(raw, uint64(now.Unix()/totpPeriod)) }
	call("POST", "auth/totp/enable", tok, map[string]string{"code": code()}, http.StatusOK)

	for _, c := range []struct {
		what, name string
		change     func(name string)
	}{
		{"administrator parolni almaştirdi", "racepw", func(name string) {
			call("PUT", "users/"+name, admin, map[string]any{"password": pw2}, http.StatusOK)
		}},
		{"foydalanuvçi parolini özi almaştirdi", "raceown", func(name string) {
			call("POST", "auth/password", rbacLogin(t, ts.URL, name, pw), map[string]string{"old_password": pw, "new_password": pw2}, http.StatusOK)
		}},
		{"hisob töxtatildi", "raceoff", func(name string) {
			call("PUT", "users/"+name, admin, map[string]any{"disabled": true}, http.StatusOK)
		}},
		{"hisob öçirilib, şu nom va parol bilan qayta yaratildi", "racenew", func(name string) {
			call("DELETE", "users/"+name, admin, nil, http.StatusNoContent)
			create(name)
		}},
		{"ikki bosqiçli kiriş tiklandi", "race2fa", func(name string) {
			call("PUT", "users/"+name, admin, map[string]any{"reset_totp": true}, http.StatusOK)
		}},
	} {
		body := map[string]string{"username": c.name, "password": pw}
		if c.name == "race2fa" {
			now = now.Add(2 * totpPeriod * time.Second) // kod bir martalik
			body["code"] = code()
		} else {
			create(c.name)
		}
		fired := false
		srv.loginPause = func() {
			if !fired {
				fired = true
				c.change(c.name)
			}
		}
		status, m := rbacCall(t, "POST", base+"auth/login", "", body)
		srv.loginPause = nil
		if !fired {
			t.Fatalf("%s: tekşiruv payti kelmadi: %d %v", c.what, status, m)
		}
		if status != http.StatusUnauthorized || m["code"] != "login_failed" {
			t.Errorf("%s: kiriş javobi %d %v", c.what, status, m)
		}
		if tok, _ := m["token"].(string); tok != "" {
			if st, _ := rbacCall(t, "GET", base+"auth/me", tok, nil); st != http.StatusUnauthorized {
				t.Errorf("%s: eski maʼlumot bilan olingan sessiya işlaydi: %d", c.what, st)
			}
		}
	}

	// Oddiy kiriş özgarmagan; öz parolini almaştirgan odamning joriy sessiyasi qoladi.
	create("raceok")
	own := rbacLogin(t, ts.URL, "raceok", pw)
	call("POST", "auth/password", own, map[string]string{"old_password": pw, "new_password": pw2}, http.StatusOK)
	call("GET", "auth/me", own, nil, http.StatusOK)
	call("GET", "auth/me", rbacLogin(t, ts.URL, "raceok", pw2), nil, http.StatusOK)

	// auth.json taşqarida özgartirilsa (parol qölda tiklandi) ham eski parol sessiyasi qolmaydi.
	cfg, err := loadAuthConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	u := cfg.Users["raceok"]
	u.Hash = cfg.Users["raceboss"].Hash
	cfg.Users["raceok"] = u
	if err := saveAuthConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	call("GET", "auth/me", own, nil, http.StatusUnauthorized)
}

// Oçiq rejimda parolsiz berilgan sessiya kiriş yoqilgandan keyin işlamaydi: u "admin" nomiga berilardi va birinçi
// foydalanuvçi ham "admin" deb nomlansa, parolsiz odam administrator bölib qolardi.
func TestSQLite_OpenModeSessionEnds(t *testing.T) {
	for _, first := range []struct{ path, field string }{{"auth/setup", "username"}, {"users", "name"}} {
		path := filepath.Join(testutil.TempDir(t), "auth.json")
		ts := testServerSQLiteReg(t, errInfoReg(t), nil, func(s *Server) { s.AuthPath = path })
		base := ts.URL + "/api/v1/"
		_, m := rbacCall(t, "POST", base+"auth/login", "", map[string]string{"username": "kimdir", "password": "x"})
		open, _ := m["token"].(string)
		if open == "" {
			t.Fatalf("oçiq rejimda kiriş: %v", m)
		}
		if code, m := rbacCall(t, "POST", base+first.path, "", map[string]string{first.field: "admin", "password": "correct-horse-1"}); code/100 != 2 {
			t.Fatalf("%s: %d %v", first.path, code, m)
		}
		if code, m := rbacCall(t, "GET", base+"users", open, nil); code != http.StatusUnauthorized {
			t.Errorf("%s: parolsiz olingan sessiya administrator huquqi bilan işladi: %d %v", first.path, code, m)
		}
	}
}
