package uitest

import (
	"strings"
	"testing"
)

// «Рассылки» sahifasida (O228) botning har oçiq tili uçun alohida matn maydoni: böş qoldirilgani yuborilmaydi, bot almaşsa yozilgani yöqolmaydi.
func TestUI_BroadcastLanguages(t *testing.T) {
	p := newPage(t, startApp(t).url)
	p.open("/#/")
	p.until("boş sahifa", `!!document.querySelector("main h1")`)
	p.confirms(true)
	// Javob - xato: muvaffaqiyatda sahifa qayta çiziladi, bu yerda esa yozilgan matn kerak.
	p.do(`(() => { const real = window.fetch; window.fetch = (u, o) => {
	  if (!String(u).includes("/telegram/broadcasts") || !o || o.method !== "POST") return real(u, o);
	  window.sentBody = JSON.parse(o.body); return Promise.resolve(new Response('{"error":"sinov"}', { status: 400, headers: { "Content-Type": "application/json" } })); }; })()`)
	p.do(`broadcastsCard([
	  { name: "Shop", main_lang: "ru", languages: [{ tag: "uz-Cyrl", name: "Ўзбекча", open: true }, { tag: "ru", name: "Русский", open: true }, { tag: "en", name: "English", open: false }] },
	  { name: "Plain", main_lang: "ru", languages: [] },
	  { name: "One", main_lang: "ru", languages: [{ tag: "uz-Cyrl", name: "Ўзбекча", open: false }, { tag: "ru", name: "Русский", open: true }] }]).then((c) => $main.replaceChildren(c))`)
	labels := `[...document.querySelectorAll("main textarea")].map((x) => x.labels[0] ? x.labels[0].innerText.trim() : x.getAttribute("aria-label")).join("|")`
	p.until("maydonlar", `document.querySelectorAll("main textarea").length === 2`)
	// Yopilgan til yöq, asosiy til birinçi: boşqa til böş qolsa, mijoz şu matnni oladi.
	if got := p.str(labels); !strings.HasPrefix(got, "Русский") || !strings.Contains(got, "|Ўзбекча") || strings.Contains(got, "English") {
		t.Fatalf("til maydonlari: %q", got)
	}
	send := byText("main button", `t("tg.bc_send")`)
	sent := func(what, want string) {
		t.Helper()
		p.do(`window.sentBody = null`)
		p.click(what, send)
		p.until(what, `!!window.sentBody`)
		if got := p.str(`JSON.stringify(sentBody.text)`); got != want {
			t.Errorf("%s: ketgan matn %s, kutilgan %s", what, got, want)
		}
	}
	area := func(n string) string { return `document.querySelectorAll("main textarea")[` + n + `]` }
	p.do(`window.sentBody = null`)
	p.click("böş matn", send)
	p.until("böş matn xatosi", `document.querySelector("main .alert.err")?.innerText.includes(t("tg.bc_text_empty"))`)
	p.fill("özbekça", area("1"), "Янги нархлар")
	p.screenshot()
	sent("bitta til töldirilgan", `{"uz-Cyrl":"Янги нархлар"}`)
	p.fill("rusça", area("0"), "Новые цены")
	sent("ikki til", `{"ru":"Новые цены","uz-Cyrl":"Янги нархлар"}`)

	pick := func(bot string) {
		t.Helper()
		p.do(`(() => { const s = document.querySelector("main select"); s.value = ` + js(bot) + `; s.dispatchEvent(new Event("change", { bubbles: true })); })()`)
		p.until(bot+": bitta maydon", `document.querySelectorAll("main textarea").length === `+map[bool]string{true: "2", false: "1"}[bot == "Shop"])
	}
	// Tilsiz yoki bitta tili oçiq botda avvalgidek bitta maydon va oddiy matn; yozilgani köçadi.
	pick("Plain")
	sent("tilsiz bot", `"Новые цены"`)
	pick("One")
	sent("bitta til oçiq", `"Новые цены"`)
	pick("Shop")
	sent("botga qaytiş", `{"ru":"Новые цены","uz-Cyrl":"Янги нархлар"}`)
}
