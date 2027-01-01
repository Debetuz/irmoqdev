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

// Kiriş oynasining çetki hollari: bekor qilingan urinişning keçikkan javobi, qayta yuborilgan sörov tanasi, administrator bölmagan
// hisob, hisob almaşganda kod maydoni, tarmoq xatosi va fokus (Codex, O112).
func TestUI_ConfigLoginEdges(t *testing.T) {
	a := startApp(t)
	const pass = "uitest-parol-1"
	a.call("POST", "/users", map[string]any{"name": "boss", "password": pass, "roles": []string{"admin"}}, nil)
	var login struct {
		Token string `json:"token"`
	}
	a.call("POST", "/auth/login", map[string]any{"username": "boss", "password": pass}, &login)
	a.token = login.Token
	a.call("POST", "/users", map[string]any{"name": "kassir", "password": pass, "roles": []string{}}, nil)

	p := newPage(t, a.url)
	p.expectError("401", "403", "sinov")
	p.open("/configurator")
	user, pw, code := `document.getElementById("login-user")`, `document.getElementById("login-pass")`, `document.getElementById("login-code")`
	submit, alert, dialogs := `document.querySelector(".cfg-login button[type=submit]")`, `document.querySelector(".cfg-login .err")`, `document.querySelectorAll(".cfg-login").length`
	p.until("oyna", dialogs+` === 1`)
	enter := func(name string) {
		p.fill("login", user, name)
		p.fill("parol", pw, pass)
		p.click("kiriş", submit)
	}

	// Oddiy foydalanuvçi: sababi aytiladi, token saqlanmaydi, oyna boşqa hisob uçun oçiq.
	enter("kassir")
	p.until("administrator emas", alert+`.textContent === t("cfg.auth_not_admin", { name: "kassir" })`)
	p.screenshot("not-admin")
	if p.str(`localStorage.getItem("irmoq_token")`) != "null" || p.str(dialogs) != "1" {
		t.Error("oddiy foydalanuvçi tokeni saqlandi yoki oyna yopildi")
	}
	enter("boss")
	p.until("kirdi", dialogs+` === 0 && !!state.meta && document.querySelectorAll("#tree .tl").length > 5`)
	if p.str(`[...document.body.children].some((n) => n.inert)`) != "false" {
		t.Error("sahifa qulflangan qoldi")
	}

	// Sessiya tugagan: yuborilgan tana kirişdan keyin ham öşa, oradagi özgariş kirmaydi.
	p.do(`(() => { window.real = window.fetch; window.sent = []; window.outs = []; window.held = null;
	  window.fetch = async (u, o) => {
	    if (String(u).includes("/configurator/format")) sent.push(o.body);
	    if (String(u).includes("/auth/logout")) outs.push(o.headers.Authorization);
	    const r = await real(u, o);
	    if (String(u).includes("/auth/login") && window.holdLogin) { await new Promise((go) => { window.held = go; }); }
	    return r; }; })()`)
	p.do(`localStorage.removeItem("irmoq_token"), window.body = { text: "a := 1" }, void api("POST", "/api/v1/configurator/format", body).then(() => { window.res = "ok"; }, (e) => { window.res = e.message; }), body.text = "a := 2"`)
	p.until("yana söraldi", dialogs+` === 1`)
	p.until("fokus oynada", `document.activeElement === `+user+` && document.getElementById("tree").closest("[inert]") !== null`)
	enter("boss")
	p.until("qayta ketdi", `sent.length === 2 && !!window.res`)
	if p.str(`sent[0] === sent[1]`) != "true" {
		t.Errorf("qayta yuborilgan tana boşqa: %s", p.str(`sent.join(" | ")`))
	}

	// Bekor qilingan uriniş keçikib muvaffaqiyatli tugadi: token yozilmaydi, yangi oyna bitta.
	p.do(`localStorage.removeItem("irmoq_token"), window.holdLogin = true, void api("GET", "/api/v1/configurator/tree").catch(() => { window.first = "rad"; })`)
	p.until("oyna", dialogs+` === 1`)
	enter("boss")
	p.until("javob uşlandi", `!!held`)
	if p.str(user+`.readOnly && `+pw+`.readOnly`) != "true" {
		t.Error("uriniş ketayotganda login va parol özgaradi")
	}
	p.do(`(() => { for (const [code, shiftKey] of [["KeyP", false], ["KeyF", true]]) ` + user + `.dispatchEvent(new KeyboardEvent("keydown", { code, shiftKey, ctrlKey: true, bubbles: true, cancelable: true })); })()`)
	if got := p.str(`document.querySelectorAll(".cfg-overlay").length + " " + !!document.querySelector("#search-box:not([hidden])")`); got != "1 false" {
		t.Errorf("kiriş oynasi orqasida boşqa oyna oçildi: %s", got)
	}
	p.key("Escape", 27)
	p.until("bekor", dialogs+` === 0 && window.first === "rad"`)
	p.do(`void api("GET", "/api/v1/configurator/tree").catch(() => {})`)
	p.until("yangi oyna", dialogs+` === 1`)
	p.do(`window.holdLogin = false, held()`)
	p.settle()
	p.do(`void api("GET", "/api/v1/configurator/tree").catch(() => {})`)
	p.settle()
	if got := p.str(`localStorage.getItem("irmoq_token")`); got != "null" || p.str(dialogs) != "1" {
		t.Errorf("bekor qilingan kiriş: token %v, oynalar %s", got != "null", p.str(dialogs))
	}
	if got := p.str(`outs.length`); got != "1" {
		t.Errorf("qabul qilinmagan sessiya yopilmadi: %s", got)
	}

	// Kod söralgandan keyin parol almaşsa kod bosqiçi yopiladi; tarmoq xatosi tuşunarli aytiladi.
	p.do(`window.fetch = async (u, o) => (String(u).includes("/auth/login") ? new Response(JSON.stringify({ error: "sinov", code: "totp_required" }), { status: 401 }) : real(u, o))`)
	enter("boss")
	p.until("kod söraldi", `!!`+code+`.offsetParent`)
	p.fill("parol", pw, "boşqa")
	p.until("kod yopildi", `!`+code+`.offsetParent && !`+code+`.required`)
	p.do(`window.fetch = async (u, o) => { if (String(u).includes("/auth/login")) throw new TypeError("Failed to fetch"); return real(u, o); }`)
	p.click("kiriş", submit)
	p.until("aloqa yöq", alert+`.textContent === t("errors.no_connection") && !`+submit+`.disabled`)
	// JSON bölmagan 401 ham kiriş oynasini oçadi.
	p.click("yopiş", `document.querySelector(".cfg-login .cfg-modal-head button")`)
	p.do(`window.fetch = async (u, o) => (String(u).includes("/configurator/tree") ? new Response("<html>", { status: 401 }) : real(u, o)), void api("GET", "/api/v1/configurator/tree").catch(() => {})`)
	p.until("HTML 401", dialogs+` === 1`)

	// Kirilgandan keyin ham 401: oyna qayta-qayta söralmaydi, xato qaytadi.
	p.click("yopiş", `document.querySelector(".cfg-login .cfg-modal-head button")`)
	p.do(`window.res = null, void api("GET", "/api/v1/configurator/tree").catch((e) => { window.res = e.status; })`)
	p.until("oyna", dialogs+` === 1`)
	enter("boss")
	p.until("bir marta söraldi", `window.res === 401 && `+dialogs+` === 0`)

	// Brauzerda oddiy foydalanuvçi tokeni: administrator kirişi taklif qilinadi, bekor qilinsa sababi aytiladi va qayta söralmaydi.
	a.call("POST", "/auth/login", map[string]any{"username": "kassir", "password": pass}, &login)
	p.do(`window.fetch = real, localStorage.setItem("irmoq_token", ` + js(login.Token) + `), window.res = null, void api("GET", "/api/v1/configurator/tree").catch((e) => { window.res = e.status; })`)
	p.until("oyna", dialogs+` === 1`)
	p.key("Escape", 27)
	p.until("rad", `window.res === 403 && `+dialogs+` === 0`)
	p.do(`window.res = null, api("GET", "/api/v1/configurator/tree").catch((e) => { window.res = e.status; })`)
	if got := p.str(`window.res`); got != "403" {
		t.Errorf("bekor qilingandan keyin: %s", got)
	}
	p.open("/configurator")
	p.until("oyna", dialogs+` === 1`)
	enter("boss")
	p.until("kirdi", dialogs+` === 0 && !!state.meta && document.querySelectorAll("#tree .tl").length > 5`)
}
