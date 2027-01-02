package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ikki baza faqat ekran orqali, bitta kod bilan ulanadi: serverda kod olinadi, ikkinçi kompyuterda qöyiladi.
func TestUI_ExchangeLink(t *testing.T) {
	start := func() *app {
		a := startAppWith(t, func(schema string) {
			if err := os.WriteFile(filepath.Join(schema, "zz_exchange.yaml"), []byte("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Units]\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		})
		a.srv.SecretFile = filepath.Join(t.TempDir(), "secret.key")
		return a
	}
	hq, br := start(), start()
	unit := hq.create("/catalogs/Units", map[string]any{"title": "Quti"})

	p := newPage(t, hq.url)
	p.open("/#/exchange")
	p.click("kompyuter ulaş", `document.querySelector('[data-cmd="link-invite"]')`)
	if got := p.str(`document.querySelector(".link-box [name=url]").value`); got != "" {
		t.Errorf("faqat şu kompyuterda oçiladigan manzil taklif qilindi: %q", got)
	}
	p.fill("nomi", `document.querySelector(".link-box [name=title]")`, "Noutbuk")
	warned := func(addr string) bool {
		p.fill("manzil", `document.querySelector(".link-box [name=url]")`, addr)
		return p.str(`String(!document.querySelector(".link-box .badge.warn").hidden)`) == "true"
	}
	for addr, want := range map[string]bool{"http://example.com": true, "https://example.com": false, "http://192.168.1.5:8080": false, "http://172.32.0.1": true,
		"http://100.100.1.1:80": false, "http://server:8080": false, "http://8.8.8.8": true, "192.168": false} {
		if warned(addr) != want {
			t.Errorf("%s: ogohlantiriş %v, kutilgan %v", addr, !want, want)
		}
	}
	warned(hq.url)
	p.click("kod oliş", byText(".link-box button", `t("exchange.invite_get")`))
	p.until("kod körindi", `document.querySelector(".link-box [name=code]")?.value.startsWith("IRMOQ1-")`)
	code := p.str(`document.querySelector(".link-box [name=code]").value`)
	if !strings.Contains(p.str(`document.querySelector(".link-box").textContent`), p.str(`t("exchange.invite_no_users")`)) {
		t.Error("foydalanuvçisi yöq baza haqida ogohlantirilmadi")
	}
	p.screenshot("kod")
	p.click("yopiş", byText(".link-box button", `t("common.close")`))
	p.until("kutayotgan kod", `document.querySelector("[data-invite]")?.textContent.includes("Noutbuk")`)

	q := newPage(t, br.url)
	q.expectError("403 (Forbidden)") // notöğri kod
	q.open("/#/exchange")
	join := func(text, way string) {
		t.Helper()
		q.fill("kod", `document.querySelector(".link-box [name=code]")`, text)
		q.click("usul", `document.querySelector('.link-box [value="`+way+`"]')`)
		q.click("ulaş", byText(".link-box button", `t("exchange.join_go")`))
	}
	q.click("boş bazaga ulaş", `document.querySelector('[data-cmd="link-join"]')`)
	join("salom", "fresh")
	q.toast("err.exchange_code")
	q.screenshot("ulaş")
	join(code, "fresh")
	q.toast("exchange.join_done")
	q.until("ulangan", `document.querySelector("main .sync-when")?.textContent.startsWith(t("exchange.auto_every_min", { n: 15 })) && !document.querySelector("[data-cmd^=link-]")`)
	q.screenshot("ulangan")
	var got struct {
		Title string `json:"title"`
	}
	br.call("GET", "/catalogs/Units/"+unit, nil, &got)
	if got.Title != "Quti" {
		t.Errorf("serverdagi yozuv kelmadi: %+v", got)
	}
	// Ulangan tugunda login va parol söralmaydi, faqat jadval va nomi.
	q.click("tahrirlaş", byText("main td button", `t("users.edit")`))
	q.until("jadval", `document.querySelector(".sync-auto")`)
	if q.str(`String(document.querySelectorAll(".card .card input[type=password]").length)`) != "0" {
		t.Error("kod bilan ulangan tugunda parol söraldi")
	}
	p.open("/#/")
	p.open("/#/exchange")
	p.until("serverda tugun paydo böldi", `document.querySelector("main td .muted")?.textContent === "Noutbuk" && !document.querySelector("[data-invite]")`)
}
