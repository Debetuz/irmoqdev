package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hujjat formasi bloklari orasi (2026-12-28): standart 6 px; Konfiguratordan butun dastur (`ui.form_gap`) yoki bitta forma
// (`form.gap`, undan ustun) uçun özgaradi.
func TestUI_DocumentFormGaps(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	id := a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "5", "price": "6000.00"}}}})
	a.call("POST", "/documents/Receipt/"+id+"/post", map[string]any{}, nil)
	p := newPage(t, a.url)
	gaps := func(what, px string) {
		t.Helper()
		p.open("/#/document/Receipt/" + id)
		p.until(what, `(() => { const g = [".doc-form > .card, .doc-form > .alert", ".doc-main > .card"].flatMap((q) => {
		  const b = [...document.querySelectorAll(q)].filter((e) => e.offsetHeight).map((e) => e.getBoundingClientRect());
		  return b.slice(1).map((x, i) => Math.round(x.top - b[i].bottom)); });
		  return g.length >= 2 && g.every((x) => x === `+px+`); })()`)
	}
	gaps("standart 6 px", "6")

	a.call("PUT", "/configurator/app-ui", map[string]any{"form_gap": "12"}, nil)
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p.open("/configurator") // sahifa qayta yuklansin: metadata yangilanadi
	gaps("butun dastur uçun 12 px", "12")

	p.open("/configurator")
	p.until("daraxt", `document.querySelectorAll("#tree .tl").length > 5`)
	p.until("umumiy sozlama", `(openCommonSettings(), true)`)
	p.until("tanlangan qiymat körinadi", `[...document.querySelectorAll("#form-designer select")].some((s) => s.value === "12")`)
	p.until("forma dizayneri", `(openObject("document", "Receipt", "forms"), true)`)
	sel := `document.querySelector("select[data-ft=gap]")`
	p.until("oraliq tanlovi", `!!(ft && ft.frame && ft.frame.contentDocument?.querySelector("[data-fpath]")) && `+sel+`.value === ""`)
	p.until("20 px", `(() => { const s = `+sel+`; s.value = "20"; s.dispatchEvent(new Event("change")); return ft.dirty; })()`)
	p.until("jonli köriniş", `ft.frame.contentDocument.querySelector(".doc-form")?.style.getPropertyValue("--form-gap") === "20px"`)
	p.screenshot("designer")
	p.until("saqlaş", `(ftSaveApply(), true)`)
	p.until("saqlandi", `ft && !ft.dirty`)
	b, err := os.ReadFile(filepath.Join(a.schema, "documents", "receipt.yaml"))
	if err != nil || !strings.Contains(string(b), "gap: 20") {
		t.Fatalf("fayl: %v\n%s", err, b)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	gaps("forma dastur sozlamasidan ustun", "20")
}
