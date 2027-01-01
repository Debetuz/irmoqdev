package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Keçikkan javoblar va taşlab ketilgan özgarişlar: dizayner oçiş, navbatdagi saqlaş, huquqlar, yordam, Excel blank, matn tabi
// (Codex, O114).
func TestUI_ConfigLateReplies(t *testing.T) {
	a := errAppWith(t, map[string]string{})
	path := func(rel string) string { return filepath.Join(a.schema, filepath.FromSlash(rel)) }
	write := func(rel, text string) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(path(rel)), 0o755)
		if err := os.WriteFile(path(rel), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(rel string) string { b, _ := os.ReadFile(path(rel)); return string(b) }
	const doc, role, mod = "documents/opened.yaml", "roles/uiseller.yaml", "modules/uilate.tengo"
	write(doc, openedDoc+"list_form:\n  columns: [note, amount]\n  hidden: [amount]\nprint_forms:\n  - {name: Blank, title: Blank, fields: [note]}\n")
	write(role, "kind: role\nname: UiSeller\npermissions:\n  documents:\n    Opened: [read]\n")
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	// late(part) - şu manzilga birinçi sörov javobi go() gaça uşlab turiladi.
	p.do(`window.realFetch = window.fetch`)
	late := func(part string) {
		p.do(`(() => { window.go = null; let held = false; window.fetch = async (u, o) => { const r = await realFetch(u, o);
		  if (held || !String(u).includes(` + js(part) + `)) return r; held = true; await new Promise((next) => { window.go = next; }); return r; }; })()`)
	}

	// Birinçi dizayner javobi ikkinçisi oçilgandan keyin keldi.
	late("fields/document/Opened")
	p.do(`resetDesigners(), void openFieldsEditor("document", "Opened")`)
	p.until("uşlandi", `!!go`)
	p.do(`openRoleDesigner("UiSeller").then(() => { roled.system = ["query"]; roled.dirty = true; })`)
	p.do(`go()`)
	p.settle()
	if p.str(`String(fe)`) != "null" || p.str(`roled?.dirty`) != "true" {
		t.Error("keçikkan dizayner yangisining örniga çiqdi")
	}

	// Ikkinçi saqlaş navbatda turganda dizayner taşlab ketildi: u yuborilmaydi.
	p.do(`window.fetch = realFetch, resetDesigners(), openFormDesigner("document", "Opened")`)
	late("documents/Opened/form")
	p.do(`ft.layout.push({kind: "label", text: "Birinçi"}), ft.dirty = true, void ftSave()`)
	p.do(`ft.layout.push({kind: "label", text: "Taşlangan"}), ft.dirty = true, void ftSave()`)
	p.until("uşlandi", `!!go`)
	p.do(`resetDesigners(), go()`)
	p.settle()
	if got := read(doc); !strings.Contains(got, "Birinçi") || strings.Contains(got, "Taşlangan") {
		t.Errorf("taşlangan özgariş:\n%s", got)
	}

	// Jonli röyxatda yöq ustunning sozlamasi saqlaşda qoladi.
	p.do(`window.fetch = realFetch, openListFormDesigner("document", "Opened")`)
	p.until("ustunlar", `lf?.cols.length > 1`)
	p.do(`lf.cols = lf.cols.filter((c) => c.key !== "amount"), lf.hidden.add("note"), lf.dirty = true, lfSave()`)
	p.do(`api("GET", "/api/v1/configurator/object/document/Opened").then((o) => { window.hid = o.props.list_form.hidden.slice().sort().join(); })`)
	if got := p.str("hid"); got != "amount,note" {
		t.Errorf("yaşirin ustunlar: %s", got)
	}

	// Huquqlar: taşlab ketilgan belgi qaytib kelmaydi, vkladka fayldan öqiladi.
	p.do(`resetDesigners(), openObject("document", "Opened", "rights")`)
	box := `[...document.querySelectorAll(".ow-grid.rights tr")].find((r) => r.textContent.includes("UiSeller")).querySelectorAll("input")[1]`
	p.until("huquqlar", `!!document.querySelector(".ow-grid.rights input")`)
	p.click("belgi", box)
	p.do(`owShowTab("main"), owShowTab("rights")`)
	p.until("huquqlar", `!!document.querySelector(".ow-grid.rights input")`)
	if p.str(box+`.checked`) != "false" {
		t.Error("taşlab ketilgan huquq belgisi qaytdi")
	}

	// Yordam fayli faqat böşliqdan iborat: özgarişsiz saqlanganda sörov ketmaydi.
	p.do(`api("GET", "/api/v1/configurator/help?key=documents/Opened").then((r) => { window.helpLang = (r.langs || ["ru"]).includes(i18n.lang) ? i18n.lang : r.langs[0]; })`)
	write("help/documents/Opened."+p.str("helpLang")+".md", "  \n")
	p.do(`(() => { window.puts = []; window.fetch = (u, o) => { if (o && o.method === "PUT") puts.push(String(u)); return realFetch(u, o); }; })()`)
	p.do(`owShowTab("help")`)
	area, save := `document.querySelector(".help-text")`, `document.querySelector(".help-edit .ow-save")`
	p.until("yordam", `!!`+area)
	p.fill("matn", area, "   ")
	p.click("saqlaş", save)
	p.until("saqlaydigan narsa yöq", save+`.disabled && !ow.mainDirty`)
	if got := p.str(`puts.join()`); got != "" {
		t.Errorf("özgarmagan yordam yuborildi: %s", got)
	}

	// Ikki Excel fayli ketma-ket tanlandi, birinçisining javobi keyin keldi.
	p.do(`window.fetch = realFetch, owShowTab("templates")`)
	p.until("şakl", `!!document.querySelector("[data-pf='Blank']")`)
	p.do(`(() => { window.ups = []; window.fetch = (u, o) => (String(u).includes("/configurator/assets") ? new Promise((ok) => ups.push((path) => ok(new Response(JSON.stringify({ path }), { status: 200 })))) : realFetch(u, o)); })()`)
	p.do(`void ow.loadXlsx(new File(["a"], "a.xlsx")), void ow.loadXlsx(new File(["b"], "b.xlsx"))`)
	p.until("ikki yuklaş", `ups.length === 2`)
	p.do(`ups[1]("templates/b.xlsx"), new Promise((r) => setTimeout(r, 100)).then(() => ups[0]("templates/a.xlsx"))`)
	p.settle()
	if got := p.str(`ow.edit.print_forms[0].template`); got != "templates/b.xlsx" {
		t.Errorf("blank: %s", got)
	}

	// Blank yuklanayotganda «Maket yasaş» bosildi: bosilgan paytdagi blankning maketi qöşiladi. Aksinça, maket kelgunça blank
	// almaştirilsa, eskisining maketi qöşilmaydi.
	p.do(`(() => { const ups = window.fetch; window.lays = []; window.fetch = (u, o) => (String(u).includes("/print-layout/") ? new Promise((ok) => lays.push(() => ok(new Response(JSON.stringify({ layout: {}, notes: [] }), { status: 200 })))) : ups(u, o)); })()`)
	lay, forms := `document.querySelector('[data-pf-xlsx="layout"]')`, `String(ow.edit.print_forms.length)`
	p.do(`void ow.loadXlsx(new File(["c"], "c.xlsx"))`)
	p.click("maket", lay)
	p.until("ikkalasi yölda", `ups.length === 3 && lays.length === 1`)
	p.do(`ups[2]("templates/c.xlsx")`)
	p.until("blank almaşdi", `ow.edit.print_forms[0].template === "templates/c.xlsx"`)
	p.do(`lays[0]()`)
	p.settle()
	if got := p.str(forms); got != "2" {
		t.Errorf("maket jim yöqoldi: %s ta şakl", got)
	}
	p.do(`document.querySelector("[data-pf='Blank']").click()`)
	p.click("maket", lay)
	p.do(`void ow.loadXlsx(new File(["d"], "d.xlsx"))`)
	p.until("ikkalasi yölda", `ups.length === 4 && lays.length === 2`)
	p.do(`ups[3]("templates/d.xlsx")`)
	p.until("blank almaşdi", `ow.edit.print_forms[0].template === "templates/d.xlsx"`)
	p.do(`lays[1]()`)
	p.settle()
	if got := p.str(forms); got != "2" {
		t.Errorf("eski blankning maketi qöşildi: %s ta şakl", got)
	}
	p.do(`window.fetch = realFetch, ow.mainDirty = false`)

	// Matn tabi serverdan yangilanayotganda yozilgan matn öçmaydi.
	write(mod, "a := 1\n")
	p.do(`openText(` + js(mod) + `)`)
	p.until("matn", `state.tabs.has(`+js(mod)+`)`)
	late("configurator/file")
	p.do(`void reloadTextTab(` + js(mod) + `, state.tabs.get(` + js(mod) + `))`)
	p.until("uşlandi", `!!go`)
	p.do(`state.tabs.get(` + js(mod) + `).model.setValue("meniki := 2"), go()`)
	p.settle()
	if got := p.str(`(({ model, dirty }) => model.getValue() + "|" + dirty)(state.tabs.get(` + js(mod) + `))`); got != "meniki := 2|true" {
		t.Errorf("matn tabi: %s", got)
	}
}
