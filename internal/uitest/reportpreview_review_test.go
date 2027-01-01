package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// «Köriş» (O120, Codex topilmalari): çala yozilgan parametr yangi taʼrifni töxtatmaydi, davr tugmasi «Körsatiş» ni kutadi,
// rasm parametri köriş paytida fayl yuklamaydi.
func TestUI_ReportPreviewWaitsAndReadsOnly(t *testing.T) {
	a := errAppWith(t, nil)
	write := func(rel, text string) {
		if err := os.WriteFile(filepath.Join(a.schema, filepath.FromSlash(rel)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("catalogs/pics.yaml", "kind: catalog\nname: Pics\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: photo, type: string, length: 50, format: image}\n")
	write("reports/pic.yaml", "kind: report\nname: Pic\nsource: Catalog.Pics\n")
	write("reports/wt.yaml", "kind: report\nname: Wt\nquery: SELECT i.title AS title FROM Catalog.Items AS i WHERE i.price >= &Min\n")
	write("reports/per.yaml", "kind: report\nname: Per\nquery: SELECT s.number AS n FROM Document.Sale AS s WHERE s.date >= &From AND s.date < &To\n")
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	const doc = `document.querySelector(".rd-pv .pf-frame")?.contentDocument`
	frame := func(js string) string { return `((d) => ` + js + `)(` + doc + `)` }
	preview := func(name, ready string) {
		p.do(`openReportDesigner("` + name + `")`)
		p.until(name+" taʼrifi", `rd?.name === "`+name+`" && !!rd.def`)
		p.click("köriş", `document.querySelector("[data-rd-pv]")`)
		p.until(name+" körişi", frame(ready))
	}

	preview("Wt", `!!d?.querySelector(".report-filter input")`)
	p.do(frame(`((i) => { i.value = "1.234"; i.dispatchEvent(new Event("input", { bubbles: true })); })(d.querySelector(".report-filter input"))`))
	p.do(`(rd.p.column_synonyms = { title: { ru: "Yangi nom" } }, rd.p.filter_form = { columns: 2, order: [], hidden: [] }, rdDirty())`)
	p.until("yangi taʼrif yetdi, yozilgani qoldi", frame(`d.defaultView.eval("state.reportPreview.report.filter_form?.columns") === 2 && d.querySelector(".report-filter input")?.value.replace(",", ".") === "1.234"`))
	p.do(`closeReportDesigner()`)

	preview("Per", `!!d?.querySelector(".presets button")`)
	p.do(`rdQueryEditor.setValue(rd.p.query.replace("AS n ", "AS raqam "))`)
	p.until("kutiş holati", frame(`d.defaultView.eval("state.reportPreview.wait") === true && !!d.querySelector(".presets button")`))
	p.do(frame(`d.querySelectorAll(".presets button")[1].click()`))
	if got := p.str(frame(`String(d.defaultView.eval("state.reportPreview.wait")) + " " + (d.querySelector(".report-filter input").value !== "")`)); got != "true true" {
		t.Errorf("davr tugmasi sanani qöyib, kutişi kerak edi: %q", got)
	}
	p.do(`closeReportDesigner()`)

	preview("Pic", `!!d?.querySelector(".report-filter .img-input")`)
	if got := p.str(frame(`String([...d.querySelectorAll(".img-input button")].every((b) => b.disabled))`)); got != "true" {
		t.Error("körişda rasm yuklaş tugmasi ochiq")
	}
}
