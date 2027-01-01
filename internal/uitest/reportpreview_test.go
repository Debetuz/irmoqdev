package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hisobot konstruktorida «Köriş» (O120): saqlanmagan hisobot parametrlari bilan şu oynada çiqadi, ustun röyxatdan tanlanadi,
// yöqolgan ustun qizaradi, sörov xatosi qatori bilan aytiladi. Fayl özgarmaydi.
func TestUI_ReportPreview(t *testing.T) {
	a := errAppWith(t, nil)
	file := filepath.Join(a.schema, "reports", "pv.yaml")
	src := `kind: report
name: Pv
title: Narxlar
query: |
  SELECT i.title AS title, i.price AS price
  FROM Catalog.Items AS i
  WHERE i.price >= &Min
  ORDER BY title
  TOTALS SUM(price) AS price BY OVERALL
format:
  - {field: price, op: ge, value: "100", style: warn}
chart: {type: bar, label: title, value: price}
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	for i := range 120 {
		a.create("/catalogs/Items", map[string]any{"title": fmt.Sprintf("T%03d", i), "price": fmt.Sprintf("%d.00", i), "unit": unit})
	}
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.do(`openReportDesigner("Pv")`)

	const format = `document.querySelector('[data-rd="format"] select')`
	const doc = `document.querySelector(".rd-pv .pf-frame")?.contentDocument`
	p.until("ustunlar röyxati", format+`?.options.length === 2 && `+format+`.value === "price"`)
	p.until("parametr", `document.querySelector('[data-rd="filters"]').textContent.includes("Min")`)
	p.click("köriş", `document.querySelector("[data-rd-pv]")`)
	p.until("parametr söraladi", doc+`?.querySelectorAll(".report-filter input").length === 1 && `+doc+`.querySelectorAll(".form-actions .btn").length === 1`)
	frame := func(js string) string { return `((d) => ` + js + `)(` + doc + `)` }
	show := func() { p.do(frame(`d.querySelector(".form-actions .btn.primary").click()`)) }
	p.do(frame(`((i) => { i.value = "10"; i.dispatchEvent(new Event("input", { bubbles: true })); i.dispatchEvent(new Event("change", { bubbles: true })); })(d.querySelector(".report-filter input"))`))
	show()
	// 110 qator: jadvalda 100 tasi, jami hammasidan (10..119).
	p.until("100 qator", frame(`d && d.querySelectorAll("table.report tbody tr").length === 100 && d.querySelector("[data-cut]")?.dataset.cut === "110"`))
	p.until("jami hamma qatordan", frame(`d.querySelector("table.report tfoot").textContent.replace(/\D/g, "").startsWith("7095")`))
	p.until("diagramma", frame(`!!d.querySelector("svg.chart")`))
	p.screenshot("preview")

	// Şakl özgarsa natija darrov yangilanadi, parametr joyida qoladi.
	p.do(`((s) => { s.value = "pie"; s.dispatchEvent(new Event("change")); })(document.querySelector('[data-rd="chart"] .rd-row select'))`)
	p.until("diagramma turi", frame(`!!d?.querySelector("svg.chart-pie-svg") && d.querySelector(".report-filter input").value === "10"`))

	// Sörov özgardi: ustun yöqoldi - qoida qizaradi, öçib ketmaydi.
	p.do(`rdQueryEditor ? rdQueryEditor.setValue(rd.p.query.replaceAll("price AS price", "price AS narx").replace("SUM(price) AS price", "SUM(narx) AS narx")) : (() => { throw new Error("Monaco yöq"); })()`)
	p.until("qoida qizardi", format+`.classList.contains("rd-gone") && `+format+`.value === "price" && rd.p.format.length === 1`)
	p.until("sababi", `!document.querySelector(".rd-note").hidden && document.querySelector(".rd-note").textContent.includes("price")`)
	p.until("eski natija qolmadi", frame(`d && !d.querySelector("table.report")`))
	p.screenshot("gone")
	pick := func(sel, v string) {
		p.do(`((s) => { s.value = "` + v + `"; s.dispatchEvent(new Event("change")); })(` + sel + `)`)
	}
	pick(format, "narx")
	pick(`document.querySelectorAll('[data-rd="chart"] .rd-row select')[2]`, "narx")
	p.until("xato ketdi", `document.querySelector(".rd-note").hidden && !document.querySelector(".rd-gone")`)
	p.until("sörov özgargan: natija özi kelmaydi", frame(`!!d?.querySelector(".report-filter") && !d.querySelector("table.report") && d.querySelector(".report-filter input").value === "10"`))
	// Körsatiş bosilmaguncha şakl özgarişi ham yangi sörovni yubormaydi.
	p.do(`(rd.p.format[0].value = "50", rdDirty())`)
	p.until("qoida yetib keldi", frame(`d.defaultView.eval("state.reportPreview.report.format[0].value") === "50"`))
	p.until("hali kutadi", frame(`!!d.querySelector(".report-filter") && !d.querySelector("table.report")`))
	show()
	p.until("yangi natija", frame(`d.querySelectorAll("table.report tbody tr").length === 100`))

	// Xato sörov: qatori aytiladi va belgilanadi, ustunlar röyxati qoladi.
	p.do(`rdQueryEditor.setValue(rd.p.query.replace("i.price >=", "i.nomalum >="))`)
	p.until("qator", `document.querySelector(".rd-note").textContent.includes("3:") && monaco.editor.getModelMarkers({ owner: "irmoq" }).some((m) => m.startLineNumber === 3)`)
	if p.str(`String(!!document.querySelector(".rd-gone"))`) != "false" {
		t.Error("xato sörovda qoida qizarib ketdi")
	}
	if b, _ := os.ReadFile(file); string(b) != src {
		t.Errorf("köriş faylni özgartirdi:\n%s", b)
	}

	// Hali qöllanmagan maydon: avval ▶.
	units := filepath.Join(a.schema, "catalogs", "units.yaml")
	text, err := os.ReadFile(units)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(units, []byte(strings.Replace(string(text), "attributes:", "attributes:\n  - {name: yangi, type: string, length: 10}", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	p.do(`(rd.p.format = [], rd.p.chart = null, rdQueryEditor.setValue("SELECT u.yangi AS yangi FROM Catalog.Units AS u"))`)
	p.until("▶ kerak", `rd.notApplied && document.querySelector(".rd-note").textContent.includes("▶")`)
	p.until("körişda ham", frame(`d?.body.textContent.includes("▶")`))
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p.do(`loadTree()`)
	p.until("▶ dan keyin natija", `document.querySelector(".rd-note").hidden && !rd.notApplied && `+frame(`d?.querySelectorAll("table.report tbody tr").length === 1`))

	// Manbali hisobot obyekt oynasida: parametrsiz darrov çiqadi, töğri ustunlar qizarmaydi.
	p.do(`(rd.dirty = false, openObject("report", "StockByItem"))`)
	p.click("konstruktor", `[...document.querySelectorAll(".ow-pane button")].find((b) => b.textContent === t("cfg.open_report_designer"))`)
	p.until("manbali hisobot", `rd?.name === "StockByItem" && !!rd.def`)
	p.do(`(rd.p.format.push({ field: "movement_kind", op: "eq", value: "receipt", style: "ok" }), rdDirty())`)
	p.click("köriş", `document.querySelector("[data-rd-pv]")`)
	p.until("manbali natija", frame(`!!d?.querySelector(".report-filter") && !!d.querySelector("section.card.flush").textContent.trim()`)+` && !document.querySelector(".rd-gone") && document.querySelector(".rd-note").hidden`)
	p.screenshot("source")
}
