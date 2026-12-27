package api

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

// sseClosed - oqim yopilişi kerak va yopilguniça birorta hodisa kelmasligi kerak.
func sseClosed(t *testing.T, what string, ch <-chan sseEvent) {
	t.Helper()
	select {
	case ev, ok := <-ch:
		if ok {
			t.Errorf("%s: kiriş bekor qilingandan keyin hodisa keldi: %v", what, ev)
		}
	case <-time.After(3 * time.Second):
		t.Errorf("%s: oqim oçiq qoldi", what)
	}
}

// Kiriş yoki huquq bekor qilinsa, oldindan oçiq turgan jonli oqim ham maʼlumot bermaydi (Codex topilmasi, 2026-12-27).
// Avval oqim oçilgan paytdagi huquq bilan soatlab işlayverardi: öçirilgan foydalanuvçi ham hodisalarni olardi.
func TestSQLite_LiveStreamRevoked(t *testing.T) {
	path := filepath.Join(testutil.TempDir(t), "auth.json")
	ts := testServerSQLiteReg(t, liveSchema(t), nil, func(s *Server) { s.AuthPath = path })
	base := ts.URL
	const pw, pw2 = "correct-horse-1", "correct-horse-2"
	call := func(method, p, token string, body any, want int) map[string]any {
		t.Helper()
		code, m := rbacCall(t, method, base+"/api/v1/"+p, token, body)
		if code != want {
			t.Fatalf("%s %s: %d %v, kutilgan %d", method, p, code, m, want)
		}
		return m
	}

	// Oçiq rejimda oçilgan oqim: birinçi foydalanuvçi yaratilib, kiriş yoqilsa - yopiladi.
	open, closeOpen := sseOpen(t, base, "")
	defer closeOpen()
	call("POST", "users", "", map[string]any{"name": "lvboss", "password": pw}, http.StatusCreated)
	admin := rbacLogin(t, base, "lvboss", pw)
	good := func() {
		t.Helper()
		call("POST", "catalogs/Goods", admin, map[string]any{"title": "Daftar"}, http.StatusCreated)
	}
	sseClosed(t, "kiriş yoqildi", open)

	user := func(name string) string {
		t.Helper()
		call("POST", "users", admin, map[string]any{"name": name, "password": pw, "roles": []string{"Keeper"}}, http.StatusCreated)
		return rbacLogin(t, base, name, pw)
	}
	for _, c := range []struct {
		what   string
		name   string
		quiet  bool                        // özgariş serverga bildirilmaydi: oqim navbatdagi hodisada yopiladi
		token  func(session string) string // nil - sessiyaning özi
		revoke func(name, session string)
	}{
		{"foydalanuvçi töxtatildi", "lvoff", false, nil, func(name, _ string) {
			call("PUT", "users/"+name, admin, map[string]any{"disabled": true}, http.StatusOK)
		}},
		{"foydalanuvçi öçirildi", "lvdel", false, nil, func(name, _ string) {
			call("DELETE", "users/"+name, admin, nil, http.StatusNoContent)
		}},
		{"parol tiklandi", "lvpass", false, nil, func(name, _ string) {
			call("PUT", "users/"+name, admin, map[string]any{"password": pw2}, http.StatusOK)
		}},
		{"çiqildi", "lvout", false, nil, func(_, session string) {
			call("POST", "auth/logout", session, nil, http.StatusOK)
		}},
		{"parol boşqa qurilmada almaştirildi", "lvother", false, nil, func(name, _ string) {
			call("POST", "auth/password", rbacLogin(t, base, name, pw), map[string]string{"old_password": pw, "new_password": pw2}, http.StatusOK)
		}},
		{"API token öçirildi", "lvbot", false, func(string) string {
			tok, _ := call("POST", "tokens", admin, map[string]string{"name": "bot", "user": "lvbot"}, http.StatusCreated)["token"].(string)
			return tok
		}, func(string, string) {
			_, list := rbacCallList(t, base+"/api/v1/tokens", admin)
			for _, x := range list {
				call("DELETE", "tokens/"+x["id"].(string), admin, nil, http.StatusNoContent)
			}
		}},
		{"auth.json taşqaridan özgardi", "lvfile", true, nil, func(name, _ string) {
			cfg, err := loadAuthConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			delete(cfg.Users, name)
			if err := saveAuthConfig(path, cfg); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		session := user(c.name)
		token := session
		if c.token != nil {
			token = c.token(session)
		}
		ch, closeFn := sseOpen(t, base, token)
		good()
		if ev := sseNext(t, ch); ev.Data["object"] != "Goods" {
			t.Fatalf("%s: huquq borida hodisa: %v", c.what, ev)
		}
		c.revoke(c.name, session)
		if c.quiet {
			good()
		}
		sseClosed(t, c.what, ch)
		closeFn()
	}

	// Rol özgarsa oqim yopiladi, qayta ulangani yangi huquq bilan işlaydi: torayganda yopiq obyekt hodisasi kelmaydi.
	role := user("lvrole")
	ch, closeFn := sseOpen(t, base, role)
	defer closeFn()
	call("PUT", "users/lvrole", admin, map[string]any{"roles": []string{}}, http.StatusOK)
	sseClosed(t, "rol olib taşlandi", ch)
	ch2, closeFn2 := sseOpen(t, base, role)
	defer closeFn2()
	good()
	sseNone(t, ch2)
	call("PUT", "users/lvrole", admin, map[string]any{"roles": []string{"Keeper"}}, http.StatusOK)
	sseClosed(t, "rol qaytarildi", ch2)

	// Huquqi özgarmagan foydalanuvçi oqimi boşqalarning özgarişidan uzilmaydi.
	ch3, closeFn3 := sseOpen(t, base, role)
	defer closeFn3()
	call("PUT", "users/lvoff", admin, map[string]any{"disabled": false}, http.StatusOK)
	call("PUT", "users/lvrole", admin, map[string]any{"roles": []string{"Keeper"}, "attrs": map[string]string{}}, http.StatusOK)
	good()
	if ev := sseNext(t, ch3); ev.Data["object"] != "Goods" {
		t.Errorf("huquq özgarmagan oqim: %v", ev)
	}
}
