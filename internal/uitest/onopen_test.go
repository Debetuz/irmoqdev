package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

const openedDoc = `kind: document
name: Opened
synonyms: {ru: "Открытие", uz-Cyrl: "Очилиш", uz-Latn: "Oçiliş", en: "Opening"}
section_synonyms:
  goods: {ru: "Товары", uz-Cyrl: "Товарлар", uz-Latn: "Tovarlar", en: "Goods"}
header:
  - {name: note, type: string, length: 60, optional: true, synonyms: {ru: "Комментарий", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
  - {name: place, type: ref, ref: Catalog.MoneyPlaces, optional: true, synonyms: {ru: "Касса / счёт", uz-Cyrl: "Касса / ҳисоб", uz-Latn: "Kassa / hisob", en: "Cash / account"}}
  - {name: amount, type: decimal, precision: 18, scale: 2, optional: true, synonyms: {ru: "Сумма", uz-Cyrl: "Сумма", uz-Latn: "Summa", en: "Amount"}}
tabular_sections:
  goods:
    - {name: quantity, type: decimal, precision: 18, scale: 3, optional: true, synonyms: {ru: "Количество", uz-Cyrl: "Миқдор", uz-Latn: "Miqdor", en: "Quantity"}}
on_open: |
  if is_new {
      r := query.run("SELECT p.id AS id FROM Catalog.MoneyPlaces AS p", {})
      set_header({place: r[0].id, amount: "7"})
      add_row("goods", {quantity: "3"})
      user_message("yangi")
  } else {
      user_message("eski " + header.note)
  }
before_delete: |
  if object.note == "qoldir" { reject("Öçirib bölmaydi") }
`

// on_open: yangi forma töldiriladi, xabar formaning oçilişida bir marta çiqadi, skript qöygan qiymat saqlanmagan özgariş
// hisoblanmaydi, sekin javob foydalanuvçi yozganini bosmaydi; before_delete rad etsa sababi formada turadi.
func TestUI_OnOpen(t *testing.T) {
	a := errAppWith(t, nil)
	if err := os.WriteFile(filepath.Join(a.schema, "documents", "opened.yaml"), []byte(openedDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	a.call("POST", "/documents/Opened/on-open", map[string]any{"id": ""}, nil) // skript xatosi bölsa sababi şu yerda çiqadi

	p := newPage(t, a.url)
	const msgs = `[...document.querySelectorAll("#user-msgs .user-msg > span")].map((e) => e.textContent.trim()).join("|")`
	const clean = `dirtyGuard && dirtyGuard.snap !== null && !isDirty()`
	note, amount := field("documents", "Opened", "note"), field("documents", "Opened", "amount")
	filled := func(what string) {
		t.Helper()
		p.until(what, num(amount)+` === "7" && `+field("documents", "Opened", "place")+`?.value === "Asosiy bank hisobi" && `+num(cell(0, 0))+` === "3"`)
	}

	// Özgartirilmagan forma savolsiz yopiladi, xabari ham u bilan ketadi.
	p.open("/#/document/Opened")
	p.do(`(() => { window.asked = 0; window.confirm = () => { asked++; return true; }; const real = window.fetch; window.opens = 0; window.openMs = 0;
	  window.fetch = async (u, o) => { if (String(u).includes("/on-open")) { opens++; await new Promise((r) => setTimeout(r, openMs)); } return real(u, o); }; })()`)
	p.do(`location.hash = "#/document/Opened/new"`)
	filled("yangi forma töldi")
	p.until("xabar", msgs+` === "yangi" && `+clean)
	p.screenshot("new")
	p.do(`location.hash = "#/document/Opened"`)
	p.until("röyxat, xabar yopildi", `!document.querySelector("main .doc-date-field") && `+msgs+` === "" && opens === 1`)
	if n := p.str(`String(asked)`); n != "0" {
		t.Errorf("özgartirilmagan formadan çiqişda %s marta söraldi", n)
	}

	// Sekin javob: snapşotdan keyin kelgan qiymatlar ham özgariş emas.
	p.do(`(openMs = 1500, location.hash = "#/document/Opened/new")`)
	p.until("surat javobdan oldin olindi", `dirtyGuard && dirtyGuard.snap !== null && `+num(amount)+` === ""`)
	filled("keçikib töldi")
	p.until("toza", clean)
	p.do(`location.hash = "#/document/Opened"`)
	p.until("röyxat", `!document.querySelector("main .doc-date-field")`)

	// Javobgaça yozilgan matn qoladi va saqlanmagan özgariş bölib sanaladi.
	p.do(`location.hash = "#/document/Opened/new"`)
	p.until("forma", `dirtyGuard && dirtyGuard.snap !== null && `+amount)
	p.fill("summa", amount, "55")
	p.until("javob keldi", msgs+` === "yangi"`)
	p.until("qator keldi", num(cell(0, 0))+` === "3"`)
	if got := p.str(num(amount)); got != "55" {
		t.Errorf("foydalanuvçi yozgan summa bosildi: %s", got)
	}
	if got := p.str(`String(isDirty())`); got != "true" {
		t.Errorf("yozilgan qiymat saqlanmagan özgariş emas: %s", got)
	}

	// Saqlaş - oçiş emas: skript qayta bajarilmaydi, xabar turadi. Qayta oçilsa bir marta bajariladi.
	p.do(`(openMs = 0, opens = 0, true)`)
	p.fill("izoh", note, "qoldir")
	p.click("saqlaş", cmd("save"))
	p.until("saqlandi", `/Opened\/[0-9a-f-]{36}$/.test(location.hash) && `+clean)
	if got := p.str(`opens + " " + ` + msgs); got != "0 yangi" {
		t.Errorf("saqlaşdan keyin %q, kutilgan \"0 yangi\"", got)
	}
	id := p.str(`location.hash.split("/").pop()`)
	p.do(`location.hash = "#/document/Opened"`)
	p.until("röyxat", `!document.querySelector("main .doc-date-field")`)
	p.do(`location.hash = "#/document/Opened/` + id + `"`)
	p.until("saqlangani oçildi", msgs+` === "eski qoldir" && `+clean+` && `+cmd("mark"))
	p.fill("izoh", note, "qoldir")
	p.click("saqlaş", cmd("save"))
	p.until("qayta çizildi", `!`+cmd("save")+`.disabled && `+clean)
	if got := p.str(`opens + " " + ` + msgs); got != "1 eski qoldir" {
		t.Errorf("qayta saqlaşdan keyin %q, kutilgan \"1 eski qoldir\"", got)
	}

	// before_delete rad etdi: sabab formada, hujjat belgilanmagan.
	p.expectError("422")
	p.click("öçirişga belgilaş", cmd("mark"))
	p.until("sabab", `document.querySelector("main .alert.err")?.textContent.includes("Öçirib bölmaydi")`)
	p.screenshot("refused")
	var got struct{ Header map[string]any }
	a.call("GET", "/documents/Opened/"+id, nil, &got)
	if got.Header["deletion_mark"] == true {
		t.Error("rad etilgan hujjat belgilandi")
	}

	// Konfiguratordagi jonli körinişda skript işlamaydi.
	p.do(`opens = 0`)
	p.do(`location.hash = "#/formpreview/document/Opened"`)
	p.until("jonli köriniş", `document.body.classList.contains("form-preview") && !!document.querySelector("main input")`)
	p.until("kutildi", `new Promise((r) => setTimeout(() => r(true), 400))`)
	if n := p.str(`String(opens)`); n != "0" {
		t.Errorf("jonli körinişda on_open %s marta yuborildi", n)
	}

	// Konfigurator: hodisa muharrirlari bor va matnni körsatadi.
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && (state.files || []).length > 5`)
	p.until("boşqa xossalar", `(ow.open || openObject("document", "Opened", "other"), ow.editors.length > 3)`)
	p.until("on_open va before_delete matni", `(() => { const v = ow.editors.map((e) => e.getValue()); return v.some((s) => s.includes('add_row("goods"')) && v.some((s) => s.includes("Öçirib bölmaydi")); })()`)
	p.screenshot("configurator")
}
