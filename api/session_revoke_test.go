package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Parol almaşsa eski sessiyalar öçadi (2026-12-27 sinovi): parolni almaştiriş - parol birovga maʼlum bölib qolgandagi
// asosiy çora, şuning uçun boşqa qurilmalardagi kirişlar amal qilmasligi kerak. Öz parolini almaştirgan foydalanuvçining
// joriy sessiyasi qoladi; administrator parolni yoki ikki bosqiçli kirişni tiklasa - hammasi öçadi.
// Yöl-yölakay `auth/setup` (birinçi foydalanuvçi, takror - 409) va `auth/logout` ham tekşiriladi.
func TestSQLite_PasswordChangeRevokesSessions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteReg(t, errInfoReg(t), nil, func(s *Server) { s.AuthPath = path })
	base := ts.URL + "/api/v1/"
	const pw, pw2, pw3 = "correct-horse-1", "correct-horse-2", "correct-horse-3"
	call := func(method, path, token string, body any) int {
		t.Helper()
		code, _ := rbacCall(t, method, base+path, token, body)
		return code
	}
	want := func(what string, got, exp int) {
		t.Helper()
		if got != exp {
			t.Errorf("%s: %d, kutilgan %d", what, got, exp)
		}
	}

	want("birinçi foydalanuvçi", call("POST", "auth/setup", "", map[string]string{"username": "revboss", "password": pw}), http.StatusOK)
	want("takror setup", call("POST", "auth/setup", "", map[string]string{"username": "revboss2", "password": pw}), http.StatusConflict)
	a, b := rbacLogin(t, ts.URL, "revboss", pw), rbacLogin(t, ts.URL, "revboss", pw)
	want("ikkinçi sessiya işlaydi", call("GET", "auth/me", b, nil), http.StatusOK)

	// Öz parolini almaştiriş: joriy sessiya qoladi, boşqasi öçadi.
	want("parol almaştiriş", call("POST", "auth/password", a, map[string]string{"old_password": pw, "new_password": pw2}), http.StatusOK)
	want("joriy sessiya qoladi", call("GET", "auth/me", a, nil), http.StatusOK)
	want("boşqa sessiya öçadi", call("GET", "auth/me", b, nil), http.StatusUnauthorized)

	// Administrator boşqa foydalanuvçi parolini tiklaydi: uning hamma sessiyasi öçadi.
	want("foydalanuvçi", call("POST", "users", a, map[string]any{"name": "revuser", "password": pw, "roles": []string{"Half"}}), http.StatusCreated)
	u := rbacLogin(t, ts.URL, "revuser", pw)
	want("foydalanuvçi sessiyasi", call("GET", "auth/me", u, nil), http.StatusOK)
	want("rolni özgartiriş sessiyani öçirmaydi", call("PUT", "users/revuser", a, map[string]any{"roles": []string{"Blind"}}), http.StatusOK)
	want("rol özgargandan keyin", call("GET", "auth/me", u, nil), http.StatusOK)
	want("parolni tiklaş", call("PUT", "users/revuser", a, map[string]any{"password": pw3}), http.StatusOK)
	want("tiklangandan keyin eski sessiya", call("GET", "auth/me", u, nil), http.StatusUnauthorized)
	want("administrator sessiyasi qoladi", call("GET", "auth/me", a, nil), http.StatusOK)
	u = rbacLogin(t, ts.URL, "revuser", pw3)
	want("ikki bosqiçli kirişni tiklaş", call("PUT", "users/revuser", a, map[string]any{"reset_totp": true}), http.StatusOK)
	want("TOTP tiklangandan keyin eski sessiya", call("GET", "auth/me", u, nil), http.StatusUnauthorized)

	// Çiqiş.
	want("çiqiş", call("POST", "auth/logout", a, nil), http.StatusOK)
	want("çiqişdan keyin", call("GET", "auth/me", a, nil), http.StatusUnauthorized)
}

// Bir vaqtda kelgan bir neçta "birinçi foydalanuvçi" sörovi: bittasi ötadi, qolgani 409 - 500 (fayl band) emas.
func TestSQLite_SetupAuthParallel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteReg(t, errInfoReg(t), nil, func(s *Server) { s.AuthPath = path })
	const n = 24
	codes := make(chan int, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		go func() {
			<-start
			code, _ := rbacCall(t, "POST", ts.URL+"/api/v1/auth/setup", "", map[string]string{"username": "paruser", "password": "correct-horse-1"})
			codes <- code
		}()
	}
	close(start)
	got := map[int]int{}
	for i := 0; i < n; i++ {
		got[<-codes]++
	}
	if got[http.StatusOK] != 1 || got[http.StatusConflict] != n-1 {
		t.Errorf("javoblar: %v, kutilgan: 200 - 1 ta, 409 - %d ta", got, n-1)
	}
}

// Öçirilgan foydalanuvçining kirişlari u bilan birga öçadi (0.60.2 töliq sinovi, 3.1 № 1). Avval sessiya, API token va
// Telegram bog'lanişi faqat NOM böyiça qolardi: şu nom bilan yangi foydalanuvçi yaratilsa, eski odam uning huquqi
// bilan yana kirardi. Eski versiyada öçirilgan foydalanuvçidan qolganlari yangisi yaratilayotganda tozalanadi.
func TestSQLite_DeletedUserAccessNotRevived(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	var srv *Server
	ts := testServerSQLiteReg(t, errInfoReg(t), nil, func(s *Server) { s.AuthPath = path; srv = s })
	base := ts.URL + "/api/v1/"
	const pw = "correct-horse-1"
	ctx := context.Background()
	call := func(method, path, token string, body any) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, method, base+path, token, body)
	}
	want := func(what string, got, exp int) {
		t.Helper()
		if got != exp {
			t.Errorf("%s: %d, kutilgan %d", what, got, exp)
		}
	}
	apiToken := func(admin, user string) string {
		t.Helper()
		code, m := call("POST", "tokens", admin, map[string]string{"name": "bot", "user": user})
		want("token "+user, code, http.StatusCreated)
		tok, _ := m["token"].(string)
		return tok
	}
	link := func(chat, target string) {
		t.Helper()
		if err := srv.tgLinkPut(ctx, &tgLink{Bot: "helper", Chat: chat, Target: target, LinkedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	linked := func(chat string) bool {
		t.Helper()
		l, err := srv.tgLinkGet(ctx, "helper", chat)
		if err != nil {
			t.Fatal(err)
		}
		return l != nil
	}

	code, _ := call("POST", "auth/setup", "", map[string]string{"username": "delboss", "password": pw})
	want("birinçi foydalanuvçi", code, http.StatusOK)
	a := rbacLogin(t, ts.URL, "delboss", pw)
	newUser := func(name string) {
		t.Helper()
		code, _ := call("POST", "users", a, map[string]any{"name": name, "password": pw, "roles": []string{"Half"}})
		want("foydalanuvçi "+name, code, http.StatusCreated)
	}
	me := func(what, token string, exp int) {
		t.Helper()
		code, _ := call("GET", "auth/me", token, nil)
		want(what, code, exp)
	}
	newUser("deluser")
	newUser("stays")
	sess, tok := rbacLogin(t, ts.URL, "deluser", pw), apiToken(a, "deluser")
	sess2, tok2 := rbacLogin(t, ts.URL, "stays", pw), apiToken(a, "stays")
	link("1", "deluser")
	link("2", "stays")
	raw, _ := json.Marshal(tgCode{Bot: "helper", Target: "deluser", Expires: time.Now().Add(time.Hour)})
	ss := srv.Store.(storage.SettingsStore)
	if err := ss.SetSetting(ctx, settingTGCodePrefix+"DELCODE", string(raw)); err != nil {
		t.Fatal(err)
	}
	me("sessiya", sess, http.StatusOK)
	me("token", tok, http.StatusOK)

	code, _ = call("DELETE", "users/deluser", a, nil)
	want("öçiriş", code, http.StatusNoContent)
	me("öçirilgandan keyin sessiya", sess, http.StatusUnauthorized)
	me("öçirilgandan keyin token", tok, http.StatusUnauthorized)
	newUser("deluser")
	me("yangi foydalanuvçi bilan eski sessiya", sess, http.StatusUnauthorized)
	me("yangi foydalanuvçi bilan eski token", tok, http.StatusUnauthorized)
	if linked("1") {
		t.Error("öçirilgan foydalanuvçining Telegram bog'lanişi qoldi")
	}
	if v, _, err := ss.Setting(ctx, settingTGCodePrefix+"DELCODE"); err != nil || v != "" {
		t.Errorf("öçirilgan foydalanuvçining Telegram kodi qoldi: %q, %v", v, err)
	}

	// Boşqa foydalanuvçining kirişlariga tegilmaydi.
	me("boşqa foydalanuvçi sessiyasi", sess2, http.StatusOK)
	me("boşqa foydalanuvçi tokeni", tok2, http.StatusOK)
	if !linked("2") {
		t.Error("boşqa foydalanuvçining Telegram bog'lanişi öçib ketdi")
	}

	// Eski versiyada öçirilgan foydalanuvçi: auth.json da faqat token qolgan.
	tok = apiToken(a, "deluser")
	sess = rbacLogin(t, ts.URL, "deluser", pw)
	link("3", "deluser")
	cfg, err := loadAuthConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	delete(cfg.Users, "deluser")
	if err := saveAuthConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	newUser("deluser")
	me("eski versiyadan qolgan sessiya", sess, http.StatusUnauthorized)
	me("eski versiyadan qolgan token", tok, http.StatusUnauthorized)
	if linked("3") {
		t.Error("eski versiyadan qolgan Telegram bog'lanişi")
	}
}
