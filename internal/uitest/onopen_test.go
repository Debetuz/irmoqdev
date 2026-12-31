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

const onceDoc = `kind: document
name: Once
synonyms: {ru: "Один раз", uz-Cyrl: "Бир марта", uz-Latn: "Bir marta", en: "Once"}
section_synonyms:
  goods: {ru: "Товары", uz-Cyrl: "Товарлар", uz-Latn: "Tovarlar", en: "Goods"}
header:
  - {name: note, type: string, length: 60, optional: true, synonyms: {ru: "Комментарий", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
  - {name: amount, type: decimal, precision: 18, scale: 2, optional: true, synonyms: {ru: "Сумма", uz-Cyrl: "Сумма", uz-Latn: "Summa", en: "Amount"}}
  - {name: place, type: ref, ref: Catalog.MoneyPlaces, optional: true, synonyms: {ru: "Касса / счёт", uz-Cyrl: "Касса / ҳисоб", uz-Latn: "Kassa / hisob", en: "Cash / account"}}
  - {name: urgent, type: bool, synonyms: {ru: "Срочно", uz-Cyrl: "Шошилинч", uz-Latn: "Şoşilinç", en: "Urgent"}}
  - {name: reason, type: string, length: 60, optional: true, visible_when: [{field: urgent, equals: true}], synonyms: {ru: "Причина", uz-Cyrl: "Сабаб", uz-Latn: "Sabab", en: "Reason"}}
tabular_sections:
  goods:
    - {name: quantity, type: decimal, precision: 18, scale: 3, optional: true, synonyms: {ru: "Количество", uz-Cyrl: "Миқдор", uz-Latn: "Miqdor", en: "Quantity"}}
on_open: |
  if is_new {
      r := query.run("SELECT p.id AS id FROM Catalog.MoneyPlaces AS p", {})
      set_header({date: "2026-03-04T05:06:07Z", amount: "7", place: r[0].id, urgent: true})
      set_rows("goods", [{quantity: "3"}, {quantity: "4"}])
      user_message("yangi")
  } else {
      user_message("eski " + header.note)
  }
`

// on_open bir marta işlaydi va foydalanuvçi işini bosmaydi: javobgaça yozilgan qator qoladi, qolgani töldiriladi; hujjat sanasi
// va şartli maydon ham yangilanadi; javobdan keyin darhol yozilgani saqlanmagan bölib sanaladi; saqlaş uni kutadi.
func TestUI_OnOpenOnce(t *testing.T) {
	a := errAppWith(t, nil)
	if err := os.WriteFile(filepath.Join(a.schema, "documents", "once.yaml"), []byte(onceDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	a.call("POST", "/documents/Once/on-open", map[string]any{"id": ""}, nil)

	p := newPage(t, a.url)
	const msgs = `[...document.querySelectorAll("#user-msgs .user-msg > span")].map((e) => e.textContent.trim()).join("|")`
	const list = `!document.querySelector("main .doc-date-field, main .doc-date-bar")`
	const date = `document.querySelector("main input[type=datetime-local]")`
	note, amount, reason := field("documents", "Once", "note"), field("documents", "Once", "amount"), field("documents", "Once", "reason")
	pause := func(ms string) { p.do(`new Promise((r) => setTimeout(r, ` + ms + `))`) }
	leave := func() {
		t.Helper()
		p.do(`(dirtyGuard = null, location.hash = "#/document/Once")`)
		p.until("röyxat", list)
	}
	p.open("/#/document/Once")
	p.do(`(() => { window.confirm = () => true; const real = window.fetch; window.opens = 0; window.openMs = 0; window.listMs = 0;
	  window.fetch = async (u, o) => { u = String(u);
	    if (u.includes("/on-open")) { opens++; const res = await real(u, o); await new Promise((r) => setTimeout(r, openMs)); return res; }
	    if (listMs && /documents\/Once\?/.test(u)) await new Promise((r) => setTimeout(r, listMs));
	    return real(u, o); }; })()`)

	// Javobgaça qator yozildi: qator foydalanuvçiniki, sarlavha töldirildi, sörov va xabar bitta.
	p.do(`(openMs = 1500, location.hash = "#/document/Once/new")`)
	p.until("surat javobdan oldin olindi", `dirtyGuard && dirtyGuard.snap !== null && `+num(amount)+` === "" && `+cell(0, 0))
	if got := p.str(`String(!!` + reason + `.offsetParent)`); got != "false" {
		t.Error("şartli maydon boşidanoq körinib turibdi")
	}
	p.fill("miqdor", cell(0, 0), "9")
	p.until("sarlavha töldi", num(amount)+` === "7" && `+field("documents", "Once", "place")+`?.value === "Asosiy bank hisobi"`)
	pause("1800") // takroriy sörov bölsa, javobi ham keladi
	if got := p.str(`[opens, ` + msgs + `, ` + num(cell(0, 0)) + `, !!` + cell(1, 0) + `, isDirty()].join(" ")`); got != "1 yangi 9 false true" {
		t.Errorf("sörov, xabar, qator, ikkinçi qator, özgariş: %q, kutilgan \"1 yangi 9 false true\"", got)
	}
	if got := p.str(`[` + date + `.value.slice(0, 16) === toLocalInput("2026-03-04T05:06:07Z").slice(0, 16), !!` + reason + `.offsetParent].join(" ")`); got != "true true" {
		t.Errorf("sana va şartli maydon: %q; sana %s", got, p.str(date+`.value`))
	}
	p.screenshot("filled")
	leave()

	// Javobdan keyin darhol yozilgan matn: skript qiymatlari özgariş emas, matn - özgariş.
	p.do(`(openMs = 1200, location.hash = "#/document/Once/new")`)
	p.until("töldi", num(amount)+` === "7" && !isDirty()`)
	p.fill("izoh", note, "x")
	pause("1100")
	if got := p.str(`String(isDirty())`); got != "true" {
		t.Error("javobdan keyin yozilgani saqlanmagan özgariş emas")
	}
	leave()

	// Suratgaça (forma oçilişi bilan) yozilgan matn ham.
	p.do(`(openMs = 0, location.hash = "#/document/Once/new")`)
	p.until("forma", note)
	p.fill("izoh", note, "x")
	p.until("surat", `dirtyGuard && dirtyGuard.snap !== null`)
	if got := p.str(`String(isDirty())`); got != "true" {
		t.Error("oçiliş bilan yozilgani saqlanmagan özgariş emas")
	}
	leave()

	// Forma çiqqan zahoti saqlaş: on_open natijasi bilan yoziladi.
	p.do(`(() => { openMs = 300; opens = 0; new MutationObserver((_, o) => { const b = ` + cmd("save") + `; if (b) { o.disconnect(); b.click(); } }).observe(document.querySelector("main"), { childList: true, subtree: true });
	  location.hash = "#/document/Once/new"; })()`)
	p.until("saqlandi", `/Once\/[0-9a-f-]{36}$/.test(location.hash) && dirtyGuard && dirtyGuard.snap !== null`)
	id := p.str(`location.hash.split("/").pop()`)
	var saved struct{ Header map[string]any }
	a.call("GET", "/documents/Once/"+id, nil, &saved)
	if saved.Header["amount"] != "7.00" || saved.Header["date"] != "2026-03-04T05:06:07Z" {
		t.Errorf("tez saqlangan hujjat: %v", saved.Header)
	}
	leave()

	// Sahifadan çiqilgaç kelgan javob: röyxat hali yuklanyapti, eski forma ekranda, xabar esa endi kerak emas.
	p.do(`(openMs = 500, opens = 0, listMs = 1200, location.hash = "#/document/Once/` + id + `")`)
	p.until("sörov ketdi", `opens === 1`)
	p.do(`location.hash = "#/document/Once"`)
	p.until("röyxat", list)
	if got := p.str(msgs); got != "" {
		t.Errorf("çiqib ketilgan formaning xabari: %q", got)
	}

	// Javobgaça qayta çizilgan forma: xabar yöqolmaydi va bitta.
	p.do(`(listMs = 0, opens = 0, location.hash = "#/document/Once/` + id + `")`)
	p.until("sörov ketdi", `opens === 1`)
	p.do(`(render(), true)`)
	p.until("xabar", msgs+` === "eski"`)
	pause("700")
	if got := p.str(msgs); got != "eski" {
		t.Errorf("qayta çizilgan forma xabari: %q", got)
	}
}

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
	if got.Header["deleted"] != false {
		t.Errorf("rad etilgan hujjat belgilandi: %v", got.Header["deleted"])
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
