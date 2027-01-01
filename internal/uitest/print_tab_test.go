package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// "Bosma şakllar" (O106): daraxtdagi guruh va hujjat tuguni muharrirni öşa şakl bilan oçadi, şakl almaşganda saqlanmagan
// özgariş yöqolmaydi, şakli yöq hujjatda ham "+" bor.
func TestUI_PrintFormsTab(t *testing.T) {
	a := errAppWith(t, nil)
	file := filepath.Join(a.schema, "documents", "opened.yaml")
	src := openedDoc + "print_forms:\n  - {name: First, title: Birinçi, heading: \"A {note}\"}\n  - {name: Second, title: Ikkinçi, heading: \"B {date}\"}\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	node := func(label string) string {
		return `[...document.querySelectorAll("#tree .tn")].filter((e) => e.querySelector(".tl").textContent === ` + label + `).pop()`
	}
	p.do(`(treeUI.expanded.add("prints").add("p:document:Opened"), renderTree())`)
	p.click("şakl", node(`"Second"`))
	const cur = `document.querySelector(".ow-strip .ow-chip.active")?.dataset.pf`
	const heading = `[...document.querySelectorAll(".ow-pane .ow-row")].find((r) => r.firstChild.textContent === t("cfg.tpl_heading"))?.querySelector("input")`
	p.until("muharrir öşa şaklda", `ow.tab === "templates" && `+cur+` === "Second" && `+heading+`.value === "B {date}" && document.querySelectorAll(".rd-block").length === 1`)
	p.screenshot("print_tab")

	// Saqlanmagan özgariş: daraxtdan boşqa şaklga ötib qaytilsa joyida.
	p.fill("sarlavha", heading, "B2 {date}")
	p.click("boşqa şakl", node(`"First"`))
	p.until("birinçi", cur+` === "First" && `+heading+`.value === "A {note}"`)
	p.click("faol vkladka", `document.querySelector(".ow-tab.active")`)
	p.do(`openObject("document", "Opened", "templates")`) // daraxtdagi "Bosma şakllar" -> obyektning öz tuguni
	p.click("qaytiş", node(`"Second"`))
	p.until("özgariş joyida", cur+` === "Second" && `+heading+`.value === "B2 {date}" && ow.mainDirty`)

	// Yangi şakl daraxtdagi "+" dan; mavjud nom ikkinçi marta qöşilmaydi.
	p.do(`(window.prompt = () => "First")`)
	p.click("+ (bor nom)", node(`"+ " + t("cfg.tpl_add")`))
	p.until("menyu", `!$ctx.hidden && [...$ctx.children].some((e) => e.textContent.startsWith("Opened"))`)
	p.click("hujjat", `[...$ctx.children].find((e) => e.textContent.startsWith("Opened"))`)
	p.until("nom band", cur+` === "First" && ow.edit.print_forms.length === 2`)
	p.do(`(window.prompt = () => "Third", openObject("document", "Opened", "templates", "+"))`)
	p.until("yangi şakl", cur+` === "Third" && ow.edit.print_forms.length === 3`)
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.until("saqlandi va tanlov qoldi", `!ow.mainDirty && document.querySelector(".ow-save")?.disabled && `+cur+` === "Third"`)
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "B2 {date}") || !strings.Contains(string(b), "Third") {
		t.Errorf("fayl:\n%s", b)
	}
	if n := len(p.dialogs()); n != 0 {
		t.Errorf("savol çiqmasligi kerak: %d", n)
	}
	// Şakli yöq hujjat: tugunda faqat "+".
	if got := p.str(`JSON.stringify(objChildren("document", state.meta.documents.find((d) => !(d.print_forms || []).length).name).find((n) => n.key === "cfg.n_templates").items.map((i) => i.section))`); got != `["+"]` {
		t.Errorf("şaklsiz hujjat tuguni: %s", got)
	}
}

// «Köriş» (O107): saqlanmagan şakl haqiqiy hujjat bilan darrov körinadi, faylga yozilmaydi.
func TestUI_PrintPreview(t *testing.T) {
	a := errAppWith(t, nil)
	file := filepath.Join(a.schema, "documents", "opened.yaml")
	src := openedDoc + "print_forms:\n  - {name: First, title: Birinçi, heading: \"A {note}\"}\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	a.call("POST", "/documents/Opened", map[string]any{"header": map[string]any{"note": "Izoh bir", "amount": "1234.50"},
		"sections": map[string]any{"goods": []map[string]any{{"quantity": "2.000"}, {"quantity": "3.500"}}}}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.do(`openObject("document", "Opened", "templates", "First")`)
	p.click("köriş", `document.querySelector('[data-pv="toggle"]')`)
	const view = `(document.querySelector(".pf-frame")?.contentDocument?.querySelector(".print-preview")?.innerText || "")`
	p.until("oddiy şakl", view+`.includes("A Izoh bir") && `+view+`.includes("3,500")`)
	const heading = `[...document.querySelectorAll(".ow-pane .ow-row")].find((r) => r.firstChild.textContent === t("cfg.tpl_heading"))?.querySelector("input")`
	p.fill("sarlavha", heading, "Yangi {note}")
	p.until("yozgan zahoti", view+`.includes("Yangi Izoh bir")`)
	p.fill("xato örinbosar", heading, "Yangi {zzz}")
	p.until("xato matni", `document.querySelector(".pf-preview .err")?.textContent.includes("{zzz}")`)
	p.until("xato şaklda eski tasvir qolmaydi", "!"+view+`.includes("Izoh bir")`)
	p.expectError("400")
	p.fill("sarlavha", heading, "Yangi {note}")

	// Maketga ötkazildi: varaq va PDF tugmasi.
	p.do(`((s) => { s.value = "layout"; s.dispatchEvent(new Event("change")); })([...document.querySelectorAll(".ow-pane .rd-block select")][0])`)
	p.do(`(ow.edit.print_forms[0].layout.areas[0].rows[0].cells[0].text = "{note}: {amount}", ow.edit.print_forms[0].layout.areas.push({ name: "row", each: "goods", rows: [{ cells: [{ text: "{n}", border: "all" }, { text: "{quantity}", border: "all" }] }] }), ow.pickForm("First"))`)
	p.until("maket", view+`.includes("Izoh bir: 1 234,50") && `+view+`.includes("3,500") && !document.querySelector('[data-pv="pdf"]').hidden`)
	p.screenshot("preview")
	p.do(`(window.pdfName = "", HTMLAnchorElement.prototype.click = function () { window.pdfName = this.download; })`)
	p.click("PDF", `document.querySelector('[data-pv="pdf"]')`)
	p.until("PDF fayli", `window.pdfName === "First.pdf"`)
	if b, _ := os.ReadFile(file); string(b) != src {
		t.Errorf("köriş faylni özgartirdi:\n%s", b)
	}
}

// Ierarxiyasiz maʼlumotnomaning öz `is_group` maydoni oddiy maydon: çop etiş menyusi ham, qiymati ham yöqolmaydi.
func TestUI_PrintOwnIsGroup(t *testing.T) {
	a := errAppWith(t, nil)
	if err := os.WriteFile(filepath.Join(a.schema, "catalogs", "boxes.yaml"), []byte("kind: catalog\nname: Boxes\nattributes:\n  - {name: title, type: string, length: 50}\n"+
		"  - {name: is_group, type: bool, synonyms: {ru: Набор}}\nprint_forms:\n  - {name: Tag, title: Yorliq}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	id := a.create("/catalogs/Boxes", map[string]any{"title": "Quti", "is_group": true})
	p := newPage(t, a.url)
	p.open("/#/catalog/Boxes/" + id)
	p.until("çop etiş menyusi", `!!document.querySelector('a[href^="#/print-catalog/Boxes/"]')`)
	p.open("/#/print-catalog/Boxes/" + id + "/Tag")
	p.until("maydon", `document.querySelector("main .print-heading")?.parentNode.textContent.includes("Набор")`)
}

// Maʼlumotnoma bosma şakli (O110): Konfiguratorda qöşiladi va köriladi, element formasida "Çop etiş" menyusi çiqadi.
func TestUI_PrintCatalog(t *testing.T) {
	a := errAppWith(t, nil)
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	id := a.create("/catalogs/Items", map[string]any{"title": "Qora non", "price": "3500.00", "unit": unit})
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.do(`(window.prompt = () => "Tag", openObject("catalog", "Items", "templates", "+"))`)
	p.until("yangi şakl", `document.querySelector(".ow-strip .ow-chip.active")?.dataset.pf === "Tag"`)
	const heading = `[...document.querySelectorAll(".ow-pane .ow-row")].find((r) => r.firstChild.textContent === t("cfg.tpl_heading"))?.querySelector("input")`
	p.fill("sarlavha", heading, "Narxnoma: {title}")
	p.click("köriş", `document.querySelector('[data-pv="toggle"]')`)
	const view = `(document.querySelector(".pf-frame")?.contentDocument?.querySelector(".print-preview")?.innerText || "")`
	p.until("köriş", view+`.includes("Narxnoma: Qora non")`)
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.until("saqlandi", `!ow.mainDirty && document.querySelector(".ow-save")?.disabled`)
	// Yangi maket va HTML namunasi maʼlumotnomaning öz maydoni bilan: raqam va sana unda yöq, saqlaş rad etilardi.
	for i, kind := range []string{"layout", "html"} {
		p.do(`(window.prompt = () => "K` + fmt.Sprint(i) + `", document.querySelector("[data-pf-add]").click())`)
		p.until("yangi "+kind, `((s) => s && ow.edit.print_forms.length === `+fmt.Sprint(i+2)+` && (s.value = "`+kind+`", s.dispatchEvent(new Event("change")), true))(document.querySelector("[data-pf-kind]"))`)
		p.click("saqlaş "+kind, `document.querySelector(".ow-save")`)
		p.until("saqlandi "+kind, `!ow.mainDirty && document.querySelector(".ow-save")?.disabled && ow.edit.print_forms.length === `+fmt.Sprint(i+2))
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p.open("/configurator")
	p.until("daraxt tuguni", `!!state.meta && objChildren("catalog", "Items").find((n) => n.key === "cfg.n_templates")?.items.some((i) => i.section === "Tag")`)
	if n := len(p.dialogs()); n != 0 {
		t.Errorf("savol çiqmasligi kerak: %d", n)
	}

	p.open("/#/catalog/Items/" + id)
	const link = `document.querySelector('a[href^="#/print-catalog/Items/"]')`
	p.until("çop etiş menyusi", `!!`+link)
	p.do(link + `.click()`)
	p.until("varaq", `document.querySelector(".print-heading")?.textContent === "Narxnoma: Qora non"`)
	p.screenshot("catalog")
	p.click("orqaga", `document.querySelector('.print-toolbar a[href^="#/catalog/Items/"]')`)
	p.until("forma", `!!`+link)
}
