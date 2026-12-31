package uitest

import (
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
