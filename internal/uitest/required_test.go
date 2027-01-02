package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// reqApp - ikki majburiy, bitta ixtiyoriy va bitta bayroqça maydonli maʼlumotnoma hamda unga havolali hujjat.
func reqApp(t *testing.T) *app {
	return startAppWith(t, func(dir string) {
		for name, text := range map[string]string{
			"catalogs/reqcat.yaml": `kind: catalog
name: ReqCat
attributes:
  - {name: title, type: string, length: 50, synonyms: {ru: "R-title"}}
  - {name: unit, type: string, length: 10, synonyms: {ru: "R-unit"}}
  - {name: vip, type: bool, synonyms: {ru: "R-active"}}
  - {name: note, type: string, length: 50, optional: true, synonyms: {ru: "R-note"}}
  - {name: why, type: string, length: 50, optional: true, required_when: [{field: note, equals: x}], synonyms: {ru: "R-why"}}
  - {name: base, type: ref, ref: Catalog.ReqCat, optional: true, synonyms: {ru: "R-base"}}
`,
			"documents/reqdoc.yaml": `kind: document
name: ReqDoc
header:
  - {name: cat, type: ref, ref: Catalog.ReqCat, synonyms: {ru: "D-cat"}}
  - {name: memo, type: string, length: 50, optional: true, synonyms: {ru: "D-memo"}}
  - {name: twice, type: decimal, precision: 18, scale: 2, formula: "2 * 2", synonyms: {ru: "D-twice"}}
`,
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// quickCreate - hujjatdagi havola maydonining röyxatidan "+" ni bosadi.
func (p *page) quickCreate() {
	p.t.Helper()
	p.do(`document.activeElement.blur()`) // röyxat fokus kelganda oçiladi
	p.click("havola maydoni", field("documents", "ReqDoc", "cat"))
	p.click("tez yaratiş", `document.querySelector("main .ref-list:not([hidden]) .ref-create")`)
	p.until("tez yaratiş oynasi", `document.querySelector(".quick-create")`)
}

// Majburiy maydon formada belgilanadi va böşlarining hammasi birdan aytiladi (O191). Avval maʼlumotnomada belgi yöq edi, xato esa
// bittalab çiqardi: birini töldirsang, keyingisi aytilardi.
func TestUI_RequiredFields(t *testing.T) {
	a := reqApp(t)
	p := newPage(t, a.url)
	stars := func(what, root, want string) {
		t.Helper()
		p.until(what+" formasi", `document.querySelector("`+root+` label")`)
		got := p.str(`[...document.querySelectorAll("` + root + ` label.req")].map((l) => l.textContent.trim()).join(" ")`)
		if got != want {
			t.Errorf("%s: yulduzçali maydonlar %q, kutilgan %q", what, got, want)
		}
	}
	both := func(what, root string) {
		t.Helper()
		p.until(what+": ikkala böş maydon aytildi", `((x) => x && x.includes("R-title") && x.includes("R-unit"))(document.querySelector("`+root+` .alert.err")?.textContent)`)
		p.until(what+": ikkalasi belgilandi", `document.querySelectorAll("`+root+` .field-err").length === 2`)
	}
	p.open("/#/catalog/ReqCat/new")
	stars("maʼlumotnoma", "main form", "R-title R-unit")
	p.click("saqlaş", cmd("save"))
	both("maʼlumotnoma", "main form")
	p.fill("nomi", field("catalogs", "ReqCat", "title"), "A")
	p.fill("birlik", field("catalogs", "ReqCat", "unit"), "dona")
	p.fill("şart", field("catalogs", "ReqCat", "note"), "x")
	p.until("şartli majburiy maydon belgilandi", `document.querySelectorAll("main form label.req").length === 3`)
	p.click("saqlaş", cmd("save"))
	p.until("şartli majburiy maydon aytildi", `document.querySelector("main form .alert.err")?.textContent.includes("R-why")`)
	p.fill("sabab", field("catalogs", "ReqCat", "why"), "bor")
	p.click("saqlaş", cmd("save"))
	p.toast("common.saved")

	// Şart maydoni roldan yaşirilgan: qiymatini faqat server biladi, forma uni böş deb hisoblab saqlaşni tösmaydi.
	p.open("/#/catalog/ReqCat/new")
	p.until("sxema", "state.meta")
	p.do(`(() => { const c = metaOf("catalogs", "ReqCat"); c.fields = c.fields.filter((f) => f.name !== "note"); c.fields.find((f) => f.name === "why").required_when = [{ field: "note", op: "empty", values: ["true"] }]; render(); })()`)
	p.until("maydon yaşirildi", `document.querySelector("main form label") && !document.querySelector("main form").textContent.includes("R-note")`)
	stars("yaşirin şart", "main form", "R-title R-unit")
	p.fill("nomi", field("catalogs", "ReqCat", "title"), "B")
	p.fill("birlik", field("catalogs", "ReqCat", "unit"), "dona")
	p.click("saqlaş", cmd("save"))
	p.toast("common.saved")

	p.open("/#/document/ReqDoc/new")
	stars("hujjat", "main", "D-cat")
	p.quickCreate()
	stars("tez yaratiş", ".quick-create", "R-title R-unit")
	p.click("saqlaş", `document.querySelector(".quick-create [type=submit]")`)
	both("tez yaratiş", ".quick-create")
}
