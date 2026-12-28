package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gapSelect = `document.querySelector("select[data-ft=gap]")`

// openFormDesigner - Konfiguratorda hujjat formasi dizayneri, jonli köriniş yuklangunça.
func (p *page) openFormDesigner(doc string) {
	p.t.Helper()
	p.open("/configurator")
	p.until("daraxt", `document.querySelectorAll("#tree .tl").length > 5`)
	p.until("forma dizayneri", `(openObject("document", `+js(doc)+`, "forms"), true)`)
	p.until("jonli köriniş", `!!(ft && ft.frame && ft.frame.contentDocument?.querySelector("[data-fpath]")) && !!`+gapSelect)
}

// fileHas - sxema faylida şu matn bormi.
func (a *app) fileHas(name, want string) {
	a.t.Helper()
	b, err := os.ReadFile(filepath.Join(a.schema, filepath.FromSlash(name)))
	if err != nil || !strings.Contains(string(b), want) {
		a.t.Errorf("%s da %q yöq (%v):\n%s", name, want, err, b)
	}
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

// Keç kelgan saqlaş javobi (Codex 7-qism, 6-topilma): javobgaça tanlangan yangi qiymat saqlangan deb körsatilmaydi.
func TestUI_FormSaveLateReply(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	p.openFormDesigner("Receipt")
	p.until("saqlaş javobi uşlab turiladi", `(() => { const f = window.fetch; window.fetch = async (u, o) => {
	  const r = await f(u, o); if (o?.method === "PUT") await new Promise((ok) => { window.release = ok; }); return r; }; return true; })()`)
	p.setGap("12")
	p.until("saqlaş", `(ftSave(), true)`)
	p.until("server yozdi", `!!window.release`)
	p.setGap("24")
	p.until("javob keldi", `(window.release(), true)`)
	p.until("saqlandi xabari", `document.body.textContent.includes(t("cfg.ft.saved"))`)
	p.until("24 px saqlanmagan", gapSelect+`.value === "24" && ft.dirty && document.querySelector(".ft-bar").textContent.includes(t("cfg.ft.unsaved"))`)
	a.fileHas("documents/receipt.yaml", "gap: 12")
	p.until("Ctrl+Z", `(ftUndo(), true)`)
	p.until("saqlangan holatga qaytdi", gapSelect+`.value === "12" && !ft.dirty`)
}
