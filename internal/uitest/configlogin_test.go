package uitest

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"testing"
	"time"
)

// totpAt - authenticator dasturidagidek 6 raqamli kod (RFC 6238), shift - 30 soniyalik qadam farqi.
func totpAt(t *testing.T, secret string, shift int64) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	m := hmac.New(sha1.New, key)
	_ = binary.Write(m, binary.BigEndian, uint64(time.Now().Unix()/30+shift))
	h := m.Sum(nil)
	o := h[len(h)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(h[o:])&0x7fffffff)%1000000)
}

// Ikki bosqiçli kodi yoqilgan administrator Konfiguratorga töğridan-töğri kiradi: parol, keyin kod (O112).
func TestUI_ConfigLogin(t *testing.T) {
	a := startApp(t)
	const pass = "uitest-parol-1"
	a.call("POST", "/users", map[string]any{"name": "boss", "password": pass, "roles": []string{"admin"}}, nil)
	var login struct {
		Token string `json:"token"`
	}
	a.call("POST", "/auth/login", map[string]any{"username": "boss", "password": pass}, &login)
	a.token = login.Token
	var setup struct {
		Secret string `json:"secret"`
	}
	a.call("POST", "/auth/totp/setup", nil, &setup)
	a.call("POST", "/auth/totp/enable", map[string]any{"code": totpAt(t, setup.Secret, 0)}, nil)

	p := newPage(t, a.url)
	p.expectError("401")
	p.open("/configurator")
	user, pw, code := `document.getElementById("login-user")`, `document.getElementById("login-pass")`, `document.getElementById("login-code")`
	submit, alert := `document.querySelector(".cfg-login button[type=submit]")`, `document.querySelector(".cfg-login .err")`
	p.until("bitta kiriş oynasi", `document.querySelectorAll(".cfg-login").length === 1 && !`+code+`.offsetParent`)
	p.screenshot("login")
	if p.str(pw+`.type`) != "password" {
		t.Error("parol oçiq körinadi")
	}
	p.fill("login", user, "boss")
	p.fill("parol", pw, "notögri-parol")
	p.click("kiriş", submit)
	p.until("parol rad etildi", alert+`.offsetParent && !`+code+`.offsetParent`)
	p.fill("parol", pw, pass)
	p.click("kiriş", submit)
	p.until("kod söraldi", `!!`+code+`.offsetParent && document.activeElement === `+code)
	p.screenshot("code")
	p.fill("kod", code, "000000")
	p.click("kiriş", submit)
	p.until("kod rad etildi", `!`+submit+`.disabled && `+alert+`.offsetParent`)
	p.fill("kod", code, totpAt(t, setup.Secret, 1)) // joriy qadam kodi yoqişda işlatilgan
	p.click("kiriş", submit)
	p.until("kirdi", `!document.querySelector(".cfg-login") && document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	if d := p.dialogs(); len(d) != 0 {
		t.Errorf("brauzer savollari: %v", d)
	}

	// Sessiya tugadi: bekor qilinsa xato, keyingi amal oynani yana oçadi.
	p.do(`localStorage.removeItem("irmoq_token")`)
	p.do(`void api("GET", "/api/v1/configurator/tree").then(() => { window.res = "ok"; }, (e) => { window.res = e.status; })`)
	p.until("yana söraldi", `!!document.querySelector(".cfg-login")`)
	p.click("bekor", `document.querySelector(".cfg-login .cfg-modal-head button")`)
	p.until("rad etildi", `window.res === 401 && !document.querySelector(".cfg-login")`)
}
