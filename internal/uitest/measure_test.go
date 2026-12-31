package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Tezlik ölçovi: «Ölçaş» skriptni töxtamay bajaradi va modul qatorlari bilan birga jadval körsatadi; baza özgarmaydi.
func TestUI_Measure(t *testing.T) {
	a := errAppWith(t, nil)
	for name, text := range map[string]string{"catalogs/checked.yaml": debuggedCatalog, "modules/names.tengo": debuggedModule} {
		file := filepath.Join(a.schema, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	a.create("/catalogs/Checked", map[string]any{"title": "Birinçi"})

	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.do(`openDebugger("catalog", "Checked", metaObj("catalog", "Checked"))`)
	const (
		measure = `document.querySelector("[data-dbg=measure]")`
		input   = `document.querySelector("textarea.dbg-input")`
		rows    = `[...document.querySelectorAll(".dbg-prof tbody tr")].map((r) => r.children[0].textContent + "x" + r.children[1].textContent).sort().join(";")`
	)
	p.until("maʼlumot", input+`?.value.includes("Birinçi") && !`+measure+`.disabled`)
	p.click("ölçaş", measure)
	p.until("jadval", `document.querySelectorAll(".dbg-prof tbody tr").length > 3 && !`+measure+`.disabled`)
	if got := p.str(rows); got != "1x1;3x1;4x1;7x1;Модуль names : 1x1;Модуль names : 2x1;Модуль names : 4x1;Модуль names : 5x1" {
		t.Errorf("ölçov qatorlari: %s", got)
	}
	p.screenshot("measure")
	p.click("modul qatori", byText(".dbg-prof td.k", `"Модуль names : 4"`))
	p.until("manbada körsatildi", `document.querySelector(".dbg-files .on")?.dataset.file === "module:names" && document.querySelector(".dbg-src tr.dbg-caller .dbg-ln")?.textContent === "4"`)
	p.click("yopiş", `document.querySelector(".dbg-modal .cfg-modal-head button")`)
}
