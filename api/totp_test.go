package api

import (
	"encoding/base32"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

// RFC 6238 ilovasidagi sinov vektori (SHA-1, maxfiy kalit "12345678901234567890"): T=59 -> 94287082 (8 raqam),
// 6 raqamli kod — oxirgi 6 raqam.
func TestTOTP_RFC6238Vector(t *testing.T) {
	secret := []byte("12345678901234567890")
	if got := totpCode(secret, 59/30); got != "287082" {
		t.Errorf("T=59: %s (287082 kutilgan)", got)
	}
	if got := totpCode(secret, 1111111109/30); got != "081804" {
		t.Errorf("T=1111111109: %s (081804 kutilgan)", got)
	}
}

func currentTOTP(t *testing.T, secretB32 string) string {
	t.Helper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secretB32)
	if err != nil {
		t.Fatal(err)
	}
	return totpCode(raw, uint64(time.Now().Unix()/totpPeriod))
}

func TestTOTP_LoginFlow(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	tok := rbacLogin(t, base, "boss", pw)

	code, setup := rbacCall(t, "POST", base+"/api/v1/auth/totp/setup", tok, nil)
	if code != http.StatusOK || setup["secret"] == nil {
		t.Fatalf("setup: %d %v", code, setup)
	}
	secret := setup["secret"].(string)
	// Yoqilishdan oldin login kodsiz ishlaydi; noto'g'ri kod bilan yoqib bo'lmaydi.
	if code, _ := rbacCall(t, "POST", base+"/api/v1/auth/totp/enable", tok, map[string]any{"code": "000000"}); code != http.StatusUnauthorized {
		t.Errorf("noto'g'ri kod: %d", code)
	}
	good := currentTOTP(t, secret)
	if code, b := rbacCall(t, "POST", base+"/api/v1/auth/totp/enable", tok, map[string]any{"code": good}); code != http.StatusOK {
		t.Fatalf("enable: %d %v", code, b)
	}

	// Endi login kod talab qiladi.
	login := func(c string) (int, map[string]any) {
		body := map[string]string{"username": "boss", "password": pw}
		if c != "" {
			body["code"] = c
		}
		return rbacCall(t, "POST", base+"/api/v1/auth/login", "", body)
	}
	if code, b := login(""); code != http.StatusUnauthorized || b["code"] != "totp_required" {
		t.Errorf("kodsiz: %d %v", code, b)
	}
	if code, b := login("123456"); code != http.StatusUnauthorized || b["code"] != "login_failed" {
		t.Errorf("noto'g'ri kod: %d %v", code, b)
	}
	// Bir xil kod qayta ishlatilmaydi (enable'da ishlatilgan edi).
	if code, _ := login(good); code != http.StatusUnauthorized {
		t.Errorf("replay: %d (401 kutilgan)", code)
	}
	// Keyingi qadam kodi (±1 oynada) o'tadi.
	raw, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	next := totpCode(raw, uint64(time.Now().Unix()/totpPeriod)+1)
	if code, b := login(next); code != http.StatusOK || b["token"] == nil {
		t.Errorf("to'g'ri kod: %d %v", code, b)
	}
	if _, me := rbacCall(t, "GET", base+"/api/v1/auth/me", tok, nil); me["totp"] != true {
		t.Errorf("me.totp: %v", me)
	}

	// Admin tiklash: qurilma yo'qolgan.
	if code, _ := rbacCall(t, "PUT", base+"/api/v1/users/boss", tok, map[string]any{"reset_totp": true}); code != http.StatusOK {
		t.Fatalf("reset: %d", code)
	}
	if code, _ := login(""); code != http.StatusOK {
		t.Errorf("reset'dan keyin kodsiz login: %d", code)
	}
}

// Özi öçiriş: töğri parol va işlatilmagan kod bilan 2FA öçadi.
func TestTOTP_SelfDisable(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	tok := rbacLogin(t, base, "boss", pw)
	_, setup := rbacCall(t, "POST", base+"/api/v1/auth/totp/setup", tok, nil)
	secret, _ := setup["secret"].(string)
	if code, b := rbacCall(t, "POST", base+"/api/v1/auth/totp/enable", tok, map[string]any{"code": currentTOTP(t, secret)}); code != http.StatusOK {
		t.Fatalf("enable: %d %v", code, b)
	}
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	// Enable işlatgan kod qayta ötmaydi, şuning uçun keyingi qadam kodi.
	enabled := currentTOTP(t, secret)
	next := totpCode(raw, uint64(time.Now().Unix()/totpPeriod)+1)
	off := func(pass, code string) int {
		c, _ := rbacCall(t, "POST", base+"/api/v1/auth/totp/disable", tok, map[string]any{"password": pass, "code": code})
		return c
	}
	if c := off("notogri-parol", next); c != http.StatusUnauthorized {
		t.Errorf("notöğri parol: %d", c)
	}
	if c := off(pw, enabled); c != http.StatusUnauthorized {
		t.Errorf("işlatilgan kod: %d", c)
	}
	if code, b := rbacCall(t, "POST", base+"/api/v1/auth/totp/disable", tok, map[string]any{"password": pw, "code": next}); code != http.StatusOK {
		t.Fatalf("disable: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", base+"/api/v1/auth/login", "", map[string]string{"username": "boss", "password": pw}); code != http.StatusOK {
		t.Errorf("öçirilgandan keyin kodsiz login: %d %v", code, b)
	}
}
