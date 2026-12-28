package uitest

import "testing"

const gapSelect = `document.querySelector("select[data-ft=gap]")`

// openFormDesigner - Konfiguratorda hujjat formasi dizayneri, jonli köriniş yuklangunça.
func (p *page) openFormDesigner(doc string) {
	p.t.Helper()
	p.open("/configurator")
	p.until("daraxt", `document.querySelectorAll("#tree .tl").length > 5`)
	p.until("forma dizayneri", `(openObject("document", `+js(doc)+`, "forms"), true)`)
	p.until("jonli köriniş", `!!(ft && ft.frame && ft.frame.contentDocument?.querySelector("[data-fpath]")) && !!`+gapSelect)
}

func (p *page) setGap(v string) {
	p.t.Helper()
	p.until("oraliq "+v, `(() => { const s = `+gapSelect+`; s.value = `+js(v)+`; s.dispatchEvent(new Event("change")); return s.isConnected || true; })()`)
}

// Bekor qiliş (Codex 7-qism, 5-topilma): Ctrl+Z va Ctrl+Y bloklar oralig'ini ham qaytaradi, tuzilma özgarişi bilan bir navbatda.
func TestUI_FormGapUndo(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	p.openFormDesigner("Receipt")
	key := func(k string) string {
		return `(document.activeElement?.blur(), document.dispatchEvent(new KeyboardEvent("keydown", { key: ` + js(k) + `, ctrlKey: true, bubbles: true, cancelable: true })), true)`
	}
	state := func(gap, groups string, dirty bool) string {
		return gapSelect + `.value === ` + js(gap) + ` && ft.layout.length === ` + groups + ` && ft.dirty === ` + js(dirty)
	}
	n := p.str(`String(ft.layout.length)`)
	more := p.str(`String(ft.layout.length + 1)`)
	p.setGap("12")
	p.until("12 px", state("12", n, true))
	p.until("guruh qöşildi", `(ft.sel = null, ftAdd("group"), true)`)
	p.until("tuzilma özgardi", state("12", more, true))
	p.setGap("24")
	p.until("24 px", state("24", more, true))

	p.until("Ctrl+Z", key("z"))
	p.until("oraliq 12 ga qaytdi, guruh joyida", state("12", more, true))
	p.until("Ctrl+Z", key("z"))
	p.until("guruh bekor böldi, oraliq 12", state("12", n, true))
	p.until("Ctrl+Z", key("z"))
	p.until("boşlang'iç holat, saqlanmagan özgariş yöq", state("", n, false))
	p.until("jonli körinişda ham", `ft.frame.contentDocument.querySelector(".doc-form")?.style.getPropertyValue("--form-gap") !== "12px"`)
	for _, want := range []string{state("12", n, true), state("12", more, true), state("24", more, true)} {
		p.until("Ctrl+Y", key("y"))
		p.until("qaytarildi", want)
	}
}
