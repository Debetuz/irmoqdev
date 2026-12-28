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

	// Ikkinçi saqlaş birinçisining javobini kutadi: tuzilma özgarişi bekor qilinib yana saqlansa, faylda ham bekor böladi.
	p.until("guruh qöşib saqlaş", `(window.release = null, ft.sel = null, ftAdd("group"), ftSave(), true)`)
	p.until("birinçisi yozildi", `!!window.release`)
	a.fileHas("documents/receipt.yaml", "group: group1")
	p.until("bekor qilib yana saqlaş", `(() => { ftUndo(); window.second = false; ftSave().then(() => { window.second = true; }); const r = window.release; window.release = null; r(); return true; })()`)
	p.until("ikkinçisi yozildi", `!!window.release`)
	p.until("ikkinçisi tugadi", `(window.release(), window.second && !ft.dirty)`)
	if b, err := os.ReadFile(filepath.Join(a.schema, "documents", "receipt.yaml")); err != nil || strings.Contains(string(b), "group: group1") {
		t.Errorf("bekor qilingan guruh faylda qoldi (%v):\n%s", err, b)
	}
}

// Eski körinişdagi forma (Codex 7-qism, 7-topilma): faqat oraliq saqlansa `form.groups` tegilmaydi; tuzilma özgarib yangi
// körinişga ötsa ham vkladkalar soni va tartibi özgarmaydi (avval sahifasiz har guruh yangi «Asosiy» vkladka bölardi).
func TestUI_FormGapKeepsOldTabs(t *testing.T) {
	old := "form:\n  groups:\n    - {title: Qöşimça, page: Qöşimça, fields: [note]}\n    - {title: Kimdan, fields: [supplier]}\n    - {title: Şartnoma, fields: [contract]} # izoh joyida\n"
	a := startAppWith(t, func(dir string) {
		path := filepath.Join(dir, "documents", "receipt.yaml")
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.Replace(strings.ReplaceAll(string(b), "\r\n", "\n"), "tabular_sections:\n", "  - {name: contract, type: string, optional: true}\n  - {name: note, type: string, optional: true}\ntabular_sections:\n", 1) + "\n" + old
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	tabs := func(when string) string {
		t.Helper()
		p.open("/configurator") // metadata yangilansin
		p.open("/#/document/Receipt/new")
		p.until(when, `document.querySelectorAll("main .doc-form .form-tab").length > 1`)
		return p.str(`[...document.querySelectorAll("main .doc-form .form-tab")].map((b) => b.textContent).join("|")`)
	}
	before := tabs("boşida")
	if n := strings.Count(before, "|") + 1; n != 2 {
		t.Fatalf("boşida %d vkladka: %s", n, before)
	}

	p.openFormDesigner("Receipt")
	p.setGap("12")
	p.until("saqlaş va qöllaş", `(ftSaveApply(), true)`)
	p.until("saqlandi", `!ft.dirty && document.body.textContent.includes(t("cfg.ft.applied"))`)
	a.fileHas("documents/receipt.yaml", "gap: 12")
	a.fileHas("documents/receipt.yaml", "{title: Şartnoma, fields: [contract]} # izoh joyida")
	if got := tabs("oraliqdan keyin"); got != before {
		t.Errorf("faqat oraliq saqlandi, vkladkalar %q -> %q", before, got)
	}

	p.openFormDesigner("Receipt")
	p.setGap("")
	p.until("standartga qaytariş", `(ftSaveApply(), true)`)
	p.until("saqlandi", `!ft.dirty && document.body.textContent.includes(t("cfg.ft.applied"))`)
	b, err := os.ReadFile(filepath.Join(a.schema, "documents", "receipt.yaml"))
	if err != nil || strings.Contains(string(b), "gap:") || !strings.Contains(string(b), "groups:") {
		t.Errorf("oraliq olib taşlanmadi yoki guruhlar yöqoldi (%v):\n%s", err, b)
	}

	p.openFormDesigner("Receipt")
	p.until("tuzilma özgardi", `(ftAdd("label"), ft.dirty)`)
	p.until("saqlaş va qöllaş", `(ftSaveApply(), true)`)
	p.until("saqlandi", `!ft.dirty && document.body.textContent.includes(t("cfg.ft.applied"))`)
	a.fileHas("documents/receipt.yaml", "layout:")
	if got := tabs("yangi körinişda"); got != before {
		t.Errorf("tuzilma özgardi, vkladkalar %q -> %q", before, got)
	}
}
