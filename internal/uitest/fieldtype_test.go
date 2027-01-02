package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Maydon turi almaşganda eski turning yaşirin xossasi (length, precision, ref, values) saqlaşga yuborilmaydi:
// server uni «length faqat type: string uçun» deb rad etardi.
func TestUI_ConfiguratorFieldTypeChange(t *testing.T) {
	path := ""
	a := startAppWith(t, func(dir string) {
		path = filepath.Join(dir, "catalogs", "ZzField.yaml")
		if err := os.WriteFile(path, []byte("kind: catalog\nname: ZzField\nattributes:\n  - name: title\n    type: string\n    length: 50\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("til", `(i18n.lang === "en" || (localStorage.setItem("irmoq_lang", "en"), location.reload(), false))`)
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5`)
	p.do(`(() => {
		window.alert = (s) => { window.shown = s; };
		window.setLast = (sel, v, ev) => { const e = [...document.querySelectorAll("#form-designer .fe-row " + sel)].filter((x) => x.offsetParent).pop(); e.value = v; e.dispatchEvent(new Event(ev)); };
		return openFieldsEditor("catalog", "ZzField", null, true);
	})()`)
	save := func(what string, want ...string) {
		t.Helper()
		p.do(`window.shown = "", saveFieldsEditor()`)
		if s := p.str(`window.shown`); s != "" {
			t.Fatalf("%s: %s", what, s)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		_, got, _ := strings.Cut(strings.ReplaceAll(string(b), "\r\n", "\n"), "- name: price\n")
		if g := strings.Join(strings.Fields(got), " "); g != strings.Join(want, " ") {
			t.Errorf("%s: %q, kutilgan %q", what, g, strings.Join(want, " "))
		}
	}
	p.click("+ Add field", `[...document.querySelectorAll("#form-designer button")].find((e) => e.offsetParent && e.textContent === "+ Add field")`)
	p.do(`setLast("input[placeholder=name]", "price", "input"), setLast("select", "decimal", "change")`)
	p.do(`setLast("[data-k=precision]", "15", "input"), setLast("[data-k=scale]", "2", "input")`)
	save("string -> decimal", "type: decimal", "precision: 15", "scale: 2", "optional: true")

	p.do(`setLast("select", "enum", "change"), setLast("input[placeholder='a, b, c']", "a1, b1", "input")`)
	save("decimal -> enum", "type: enum", "optional: true", "values: - a1 - b1")

	p.do(`setLast("select", "bool", "change")`)
	save("enum -> bool", "type: bool")

	// Saqlangunça adaşib almaştirib qaytarilgan tur oldingi uzunligini yöqotmaydi.
	p.do(`setLast("select", "string", "change")`)
	if v := p.str(`[...document.querySelectorAll("#form-designer [data-k=length]")].pop().value`); v != "100" {
		t.Errorf("qaytarilgan string uzunligi %q, kutilgan 100", v)
	}
	save("bool -> string", "type: string", "length: 100", "optional: true")
}
