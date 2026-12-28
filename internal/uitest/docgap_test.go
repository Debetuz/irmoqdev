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

// Tor ekran va ixçam körinişda (Codex 7-qism, 8-topilma) oraliq tanlovi öng panelga (u tepaga ötadi) va vkladka içidagi
// kartalarga ham tegişli: ixçam kartaning öz 8 px'i ustun kelmaydi.
func TestUI_DocumentFormGapsNarrow(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		path := filepath.Join(dir, "documents", "receipt.yaml")
		b, err := os.ReadFile(path)
		if err == nil {
			form := "\nform:\n  gap: 24\n  layout:\n    - pages: main\n      items:\n        - page: p1\n          title: Bir\n          items:\n            - {field: supplier}\n            - {section: rows}\n        - page: p2\n          title: Ikki\n          items:\n            - {label: Izoh}\n"
			err = os.WriteFile(path, append(b, []byte(form)...), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	id := a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "5", "price": "6000.00"}}}})
	a.call("PUT", "/settings/shared/ui/density", map[string]any{"density": "compact"}, nil)
	p := newPage(t, a.url)
	p.size(360, 800)
	for _, gap := range []string{"24", "0"} {
		if gap == "0" {
			a.call("PUT", "/configurator/documents/Receipt/form", map[string]any{"gap": 0}, nil)
			a.call("POST", "/configurator/reload", map[string]any{}, nil)
			p.open("/configurator") // sahifa qayta yuklansin
		}
		p.open("/#/document/Receipt/" + id)
		p.until("ixçam körinişda panel tepada", `document.documentElement.dataset.density === "compact" && !!document.querySelector(".doc-aside") &&
		  document.querySelector(".doc-aside").getBoundingClientRect().bottom <= document.querySelector(".doc-main").getBoundingClientRect().top + 1`)
		got := p.str(`JSON.stringify([document.querySelector(".doc-main").getBoundingClientRect().top - document.querySelector(".doc-aside").getBoundingClientRect().bottom,
		  parseFloat(getComputedStyle(document.querySelector(".doc-main .form-page .card")).marginBottom)].map(Math.round))`)
		if want := "[" + gap + "," + gap + "]"; got != want {
			t.Errorf("oraliq %s px: panel bilan forma orasi va vkladkadagi karta = %s, kutilgan %s", gap, got, want)
		}
		p.screenshot("narrow" + gap)
	}
}
