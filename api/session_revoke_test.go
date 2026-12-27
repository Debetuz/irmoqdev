package api

import (
	"net/http"
	"path/filepath"
	"testing"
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
