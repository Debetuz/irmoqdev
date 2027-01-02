package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hisobot konstruktorida «Bosganda oçilsin» va köp qatorli diagramma (O123): nişon va ustunlar röyxatdan tanlanadi, nomi bir
// xillari özi boğlanadi, qatorlarning turi va öqi, ustma-ust holati va öq yozuvi «Köriş» da darrov körinadi va faylga yoziladi.
func TestUI_ReportDrillChart(t *testing.T) {
	a := errAppWith(t, nil)
	file := filepath.Join(a.schema, "reports", "dr.yaml")
	for name, src := range map[string]string{
		"dq.yaml": `kind: report
name: Dq
synonyms: {uz-Latn: Tafsilot}
query: |
  SELECT i.title AS title FROM Catalog.Items AS i WHERE i.title = &title
`,
		"dr.yaml": `kind: report
name: Dr
query: |
  SELECT i.title AS title, i.price AS price, i.price AS price2 FROM Catalog.Items AS i ORDER BY title
chart: {type: bar, label: title, value: price} # diagramma izohi
`,
	} {
		if err := os.WriteFile(filepath.Join(a.schema, "reports", name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	for i := range 3 {
		a.create("/catalogs/Items", map[string]any{"title": fmt.Sprintf("T%d", i), "price": fmt.Sprintf("%d.00", i+1), "unit": unit})
	}
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.do(`openReportDesigner("Dr")`)

	const doc = `document.querySelector(".rd-pv .pf-frame")?.contentDocument`
	frame := func(js string) string { return `((d) => ` + js + `)(` + doc + `)` }
	pick := func(sel, v string) {
		p.do(`((s) => { s.value = "` + v + `"; s.dispatchEvent(new Event("change")); })(` + sel + `)`)
	}
	const rule = `document.querySelectorAll('[data-drill="0"] > .rd-row:first-child select')`
	const pair = `document.querySelectorAll('[data-drill="0"] [data-pair="0"] select')`

	p.until("ustunlar", `rd?.columns?.length === 3`)
	p.click("oçiliş qöşiş", `document.querySelector("[data-drill-add]")`)
	p.until("birinçi ustun", rule+`.length === 2 && `+rule+`[0].value === "title" && `+rule+`[1].value === ""`)
	pick(rule+`[1]`, "Report.Dq")
	p.until("bir xil nom özi boğlandi", pair+`.length === 2 && `+pair+`[0].value === "title" && `+pair+`[1].value === "title"`)

	p.click("qator qöşiş", `document.querySelector("[data-series-add]")`)
	p.until("ikki qator", `document.querySelectorAll("[data-series]").length === 2 && rd.p.chart.series[1].value === "price2" && !("value" in rd.p.chart)`)
	p.do(`document.querySelector("[data-stacked]").click()`)
	p.do(`((i) => { i.value = "Somda"; i.dispatchEvent(new Event("input")); })(document.querySelector("[data-y-label]"))`)

	p.click("köriş", `document.querySelector("[data-rd-pv]")`)
	p.until("ikki qatorli diagramma", frame(`((s) => !!s && s.textContent.includes("Somda") && s.querySelectorAll("rect").length >= 3 && !!s.querySelector("path, polyline"))(d?.querySelector("svg.chart"))`))
	p.do(frame(`d.querySelectorAll("table.report tbody tr")[1].click()`))
	p.until("qayerga oçilişi yozildi", frame(`((n) => !!n && n.textContent.includes("Report.Dq") && n.textContent.includes("title = T1"))(d.querySelector("[data-drill-note]")) && d.defaultView.location.hash === "#/formpreview/report/Dr"`))
	p.screenshot("drill")

	p.do(`saveReportDesigner()`)
	p.until("saqlandi", `!rd.dirty && document.querySelector(".rd-note").hidden`)
	saved, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"column: title", "open: Report.Dq", "title: title", "value: price2", "type: line", "axis: right", "stacked: true", "y_label: Somda", "# diagramma izohi"} {
		if !strings.Contains(string(saved), want) {
			t.Errorf("faylda %q yöq:\n%s", want, saved)
		}
	}

	// Qayta oçilganda hammasi joyida; qatorlar olib taşlansa bitta qiymatga qaytadi, qoida öçsa drill yozilmaydi.
	p.do(`openReportDesigner("Dr")`)
	p.until("qayta oçildi", `rd?.columns?.length === 3 && !rd.dirty && document.querySelectorAll("[data-series]").length === 2 && `+pair+`[0].value === "title" && document.querySelector("[data-stacked]").checked`)
	p.do(`document.querySelector('[data-rd="drill"]').scrollIntoView({ block: "center" })`)
	p.screenshot("designer")
	p.click("köriş", `document.querySelector("[data-rd-pv]")`)
	p.until("yonida köriş", frame(`!!d?.querySelector("svg.chart")`))
	p.do(`document.querySelector('[data-rd="drill"]').scrollIntoView({ block: "center" })`)
	p.screenshot("split")
	p.do(`document.querySelector('[data-series="1"] .danger').click()`)
	p.do(`document.querySelector('[data-series="0"] .danger').click()`)
	p.until("bitta qiymat", `rd.p.chart.value === "price" && !rd.p.chart.series && !rd.p.chart.stacked && !document.querySelector("[data-series]")`)
	p.do(`document.querySelector('[data-drill="0"] > .rd-row:first-child .danger').click()`)
	p.until("qoida yöq", `!document.querySelector("[data-drill]") && !("drill" in rdBody())`)
	p.do(`saveReportDesigner()`)
	p.until("yana saqlandi", `!rd.dirty && document.querySelector(".rd-note").hidden`)
	saved, err = os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(saved); strings.Contains(s, "drill") || strings.Contains(s, "series") || !strings.Contains(s, "value: price") {
		t.Errorf("fayl:\n%s", s)
	}
}
