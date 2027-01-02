package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

const msgDoc = `kind: document
name: Told
synonyms: {ru: "Сообщения", uz-Cyrl: "Хабарлар", uz-Latn: "Xabarlar", en: "Messages"}
section_synonyms:
  goods: {ru: "Товары", uz-Cyrl: "Товарлар", uz-Latn: "Tovarlar", en: "Goods"}
header:
  - {name: note, type: string, length: 60, optional: true, synonyms: {ru: "Комментарий", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
  - {name: amount, type: decimal, precision: 18, scale: 2, optional: true, synonyms: {ru: "Сумма", uz-Cyrl: "Сумма", uz-Latn: "Summa", en: "Amount"}}
tabular_sections:
  goods:
    - {name: quantity, type: decimal, precision: 18, scale: 3, optional: true, synonyms: {ru: "Количество", uz-Cyrl: "Миқдор", uz-Latn: "Miqdor", en: "Quantity"}}
on_change:
  note: |
    user_message("Soliq rejimi belgilanmagan: «Sozlamalar» bölimida hujjat kiriting, aks holda sotuv ötmaydi")
  amount: |
    user_message("Soliq rejimi belgilanmagan: «Sozlamalar» bölimida hujjat kiriting, aks holda sotuv ötmaydi")
before_write: |
  user_message("Saqlandi, lekin limit oşdi")
`

// O174: bir xil skript xabari bitta turadi; xabarlar sahifa pastida öz joyini oladi va yon paneldagi tugmalarni yopmaydi; saqlaşdan
// keyin ham öqiladi, boşqa formaga ötilganda esa yopiladi. Havolali bildirişnoma yopilguniça qoladi.
func TestUI_UserMessages(t *testing.T) {
	a := errAppWith(t, nil)
	if err := os.WriteFile(filepath.Join(a.schema, "documents", "told.yaml"), []byte(msgDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	other := a.create("/documents/Told", map[string]any{"header": map[string]any{"note": "boşqa"}})

	p := newPage(t, a.url)
	p.size(1366, 768)
	const count = `String(document.querySelectorAll("#user-msgs .user-msg").length)`
	const has = `((s) => [...document.querySelectorAll("#user-msgs .user-msg > span")].some((e) => e.textContent.includes(s)))`
	old := func() { p.do(`document.querySelectorAll("#user-msgs .user-msg").forEach((x) => { x.msgAt = 0; })`) }

	p.open("/#/document/Told/new")
	p.do(`(() => { window.changes = 0; const real = window.fetch; window.fetch = async (u, o) => { const r = await real(u, o); if (String(u).includes("/on-change")) setTimeout(() => changes++, 50); return r; }; })()`)
	p.fill("izoh", field("documents", "Told", "note"), "a")
	p.do(`document.activeElement.blur()`)
	p.until("birinçi xabar", `changes === 1 && `+has+`("Soliq rejimi")`)
	p.fill("summa", field("documents", "Told", "amount"), "5")
	p.do(`document.activeElement.blur()`)
	p.until("ikkinçi javob", `changes === 2`)
	if got := p.str(count); got != "1" {
		t.Errorf("bir xil xabar %s marta turibdi", got)
	}
	p.screenshot("dock")
	if got := p.str(`(() => { const r = (s) => document.querySelector(s).getBoundingClientRect(), b = r("#user-msgs"), m = r("main"), a = r(".doc-aside");
	  return [Math.abs(b.bottom - innerHeight) < 1, Math.abs(b.left - m.left) < 1, a.bottom <= b.top + 1].join(" "); })()`); got != "true true true" {
		t.Errorf("xabar joyi (pastda, mazmun ustuni boşidan, yon panelni yopmaydi): %s", got)
	}
	if got := p.str(`(() => { scrollTo(0, document.documentElement.scrollHeight); const b = document.querySelector("#user-msgs").getBoundingClientRect();
	  const last = Math.max(...[...document.querySelectorAll("main .card")].map((x) => x.getBoundingClientRect().bottom)); scrollTo(0, 0); return String(last <= b.top + 1); })()`); got != "true" {
		t.Error("sahifa oxiriga surilganda ham xabar mazmunni yopib turibdi")
	}

	// Saqlandi: forma öz manziliga ötadi, xabarlar qoladi.
	old()
	p.click("saqlaş", cmd("save"))
	p.until("saqlangan manzil", `/#\/document\/Told\/[0-9a-f-]{36}/.test(location.hash) && `+has+`("limit oşdi")`)
	p.until("forma çizildi", `!document.querySelector("main .alert.err") && `+field("documents", "Told", "amount")+`?.value.startsWith("5")`)
	if got := p.str(count); got != "2" {
		t.Errorf("saqlangandan keyin xabarlar: %s, kutilgan 2", got)
	}

	// Boşqa hujjat: uning emas, yopiladi. Havolali bildirişnoma qoladi.
	old()
	p.do(`showUserMessages([{ text: "Hisobot tayyor", href: "#/document/Told" }])`)
	p.do(`(location.hash = "#/document/Told/` + other + `")`)
	p.until("boşqa hujjat", field("documents", "Told", "note")+`?.value === "boşqa"`)
	if got := p.str(count + ` + " " + ` + has + `("Hisobot tayyor")`); got != "1 true" {
		t.Errorf("boşqa hujjatda: %s, kutilgan \"1 true\"", got)
	}
}
