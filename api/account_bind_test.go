package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// Foydalanuvçiga tegişli narsa hisobga bog'lanadi, login matniga emas (2026-12-27): nomi faqat katta-kiçik harf bilan
// farq qiladigan odam ham, öçirilgandan keyin şu nom bilan yaratilgan yangi odam ham begona.

type bindEnv struct {
	t     *testing.T
	ts    *httptest.Server
	srv   *Server
	path  string
	admin string
}

const bindPass = "correct-horse-1"

func newBindEnv(t *testing.T, server func(func(*Server)) *httptest.Server) *bindEnv {
	t.Helper()
	e := &bindEnv{t: t, path: filepath.Join(testutil.TempDir(t), "auth.json")}
	e.ts = server(func(s *Server) { s.AuthPath = e.path; e.srv = s })
	e.call("POST", "users", "", map[string]any{"name": "bindboss", "password": bindPass}, http.StatusCreated)
	e.admin = rbacLogin(t, e.ts.URL, "bindboss", bindPass)
	return e
}

func (e *bindEnv) call(method, p, token string, body any, want int) map[string]any {
	e.t.Helper()
	code, m := rbacCall(e.t, method, e.ts.URL+"/api/v1/"+p, token, body)
	if code != want {
		e.t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
	}
	return m
}

func (e *bindEnv) user(name string, roles ...string) string {
	e.t.Helper()
	e.call("POST", "users", e.admin, map[string]any{"name": name, "password": bindPass, "roles": roles}, http.StatusCreated)
	return rbacLogin(e.t, e.ts.URL, name, bindPass)
}

// again - foydalanuvçi öçirilib, şu nom bilan boşqasi yaratildi.
func (e *bindEnv) again(name string, roles ...string) string {
	e.t.Helper()
	e.call("DELETE", "users/"+name, e.admin, nil, http.StatusNoContent)
	return e.user(name, roles...)
}

// legacy - eski versiyada yaratilgan hisob: auth.json da `id` yöq.
func (e *bindEnv) legacy(name string, roles ...string) string {
	e.t.Helper()
	e.user(name, roles...)
	cfg, err := loadAuthConfig(e.path)
	if err != nil {
		e.t.Fatal(err)
	}
	u := cfg.Users[name]
	u.ID = ""
	cfg.Users[name] = u
	if err := saveAuthConfig(e.path, cfg); err != nil {
		e.t.Fatal(err)
	}
	return rbacLogin(e.t, e.ts.URL, name, bindPass)
}
