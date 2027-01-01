package uitest

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hisobot otborining Codex tekşiruvidagi topilmalari (O127): havoladagi har şart formada körinadi yoki aynan öşa holda ketadi,
// hisoblanadigan maydonga şart taklif qilinmaydi.
func TestUI_ReportFilterLinkConditions(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		for f, s := range map[string]string{
			"catalogs/things.yaml": "kind: catalog\nname: Things\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: code, type: string, length: 10, optional: true, pattern: \"^[A-Z]{3}$\"}\n" +
				"  - {name: note, type: string, length: 200, multiline: true, optional: true}\n  - {name: ready, type: bool}\n  - {name: since, type: timestamp, optional: true}\n" +
				"  - {name: grade, type: string, length: 10, optional: true}\n  - {name: grade__ne, type: string, length: 10, optional: true}\n",
			"reports/thing_list.yaml": "kind: report\nname: ThingList\nsource: Catalog.Things\ncolumns: [title]\nfilter_form: {hidden: [grade__ne]}\n",
			"registers/pcs.yaml":      "kind: register\nname: Pcs\ntype: balance\ndimensions:\n  - {name: thing, type: ref, ref: Catalog.Things}\nlock_order: [thing]\nresources:\n  - {name: pcs, type: int}\n",
			"reports/pcs_turn.yaml":   "kind: report\nname: PcsTurn\nsource: RegisterTurnover.Pcs\nperiod: month\ncolumns: [thing, pcs_receipt]\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(f)), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	type m = map[string]any
	a.create("/catalogs/Things", m{"title": "A", "code": "ABC", "note": "bir\nikki", "ready": true, "since": "2026-01-01T00:00:00.25Z", "grade": "x", "grade__ne": "y"})
	a.create("/catalogs/Things", m{"title": "B", "code": "XBZ", "note": "uch", "ready": false, "since": "2026-03-01T00:00:00Z", "grade": "y", "grade__ne": "x"})
	a.create("/catalogs/Things", m{"title": "C", "ready": false})

	p := newPage(t, a.url)
	rows := `[...document.querySelectorAll("main section.flush table tbody tr")].map((r) => r.cells[0].textContent).sort().join()`
	cond := func(f string) string { return `document.querySelector('main [data-cond="` + f + `"]')` }
	open := func(qs, want string) {
		t.Helper()
		p.open("/#/report/SalesByCustomer")
		p.open("/#/report/ThingList?" + qs)
		p.until(qs+": "+want, rows+` === `+js(want))
	}
	show := func(want string) string {
		t.Helper()
		p.do(`(() => { window.sent = ""; if (window.hooked) return; window.hooked = true; const f = window.fetch; window.fetch = (u, o) => { if (String(u).includes("/reports/ThingList")) window.sent = decodeURIComponent(String(u)); return f(u, o); }; })()`)
		p.click("körsatiş", byText("main button", `t("common.show")`))
		p.until("sörov", `window.sent !== ""`)
		p.until(want, rows+` === `+js(want))
		return p.str(`window.sent`)
	}
	op := func(f, v string) {
		t.Helper()
		p.do(`((s) => { s.value = ` + js(v) + `; s.dispatchEvent(new Event("change", { bubbles: true })); })(` + cond(f) + `.querySelector(".cond-op"))`)
	}

	// Vaqt şarti: sekund ulişi yöqolmaydi (aks holda A ham çiqardi), qölda özgartirilsa yangisi ketadi.
	open("since__gt=2026-01-01T00:00:00.25Z", "B")
	if got := show("B"); !strings.Contains(got, "since__gt=2026-01-01T00:00:00.25Z") {
		t.Errorf("vaqt: %s", got)
	}
	// Oraliq va «töldirilgan» birga: ikkalasi körinadi va ketadi.
	open("since__filled=true&since__to=2026-02-01T00:00:00Z", "A")
	if got := show("A"); !strings.Contains(got, "since__filled=true") || !strings.Contains(got, "since__to=") {
		t.Errorf("oraliq: %s", got)
	}
	// «Ha/yöq» maydoni faqat havolada kelsa körinadi.
	open("ready=false", "B,C")
	p.until("yöq tanlangan", cond("ready")+`.querySelector(".cond-value select").selectedOptions[0].textContent === t("common.no")`)
	p.screenshot("bool")
	// Formada yaşirilgan maydon va `maydon:şart`.
	open("grade__ne=x", "B")
	p.until("yaşirin maydon körindi", `!!`+cond("grade__ne"))
	open("grade:ne=x", "B,C")
	if got := show("B,C"); !strings.Contains(got, "grade:ne=x") {
		t.Errorf("nomi öxşaş maydon: %s", got)
	}

	// «Içida bor»: maydon qolipi qiymat bölagiga tegişli emas.
	open("", "A,B,C")
	p.until("ha/yöq taklif qilinmaydi", `!`+cond("ready"))
	op("code", "has")
	p.fill("bölak", `[...`+cond("code")+`.querySelectorAll(".cond-value input")].find((i) => i.offsetParent)`, "B")
	if got := show("A,B"); !strings.Contains(got, "code__has=B") {
		t.Errorf("bölak: %s", got)
	}
	op("code", "filled")
	// Köp qatorli qiymat röyxatga tuşmaydi: u ikki qiymat bölib ketardi.
	p.do(`((i) => { i.value = "bir\nikki"; i.dispatchEvent(new Event("input", { bubbles: true })); })(` + cond("note") + `.querySelector("textarea"))`)
	op("note", "in")
	p.until("aytildi", `document.body.textContent.includes(t("report.cond_one_line")) && !`+cond("note")+`.querySelector(".cond-chip")`)
	p.screenshot("list")

	// Aylanma hisobotida kirim va çiqim hisoblanadi: ularga şart yöq, ölçovga bor.
	p.open("/#/report/PcsTurn")
	p.until("aylanma", `!!`+cond("thing"))
	if got := p.str(`[...document.querySelectorAll("main [data-cond]")].map((x) => x.dataset.cond).join()`); got != "thing" {
		t.Errorf("aylanma otbori: %s", got)
	}

	// Saqlangan şart va havoladagi davrning bir tomoni: ikkinçisi saqlangani bölib qoladi.
	req, _ := http.NewRequest(http.MethodPut, a.url+"/api/v1/settings/user/report/ThingList", strings.NewReader(`{"filters":{"since__from":"2026-02-01T00:00:00Z","grade":"y"}}`))
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode >= 300 {
		t.Fatalf("sozlama: %v %v", resp, err)
	}
	open("since__to=2026-12-01T00:00:00Z&grade__filled=true", "B")
	if got := show("B"); !strings.Contains(got, "since__from=") || strings.Contains(got, "grade=y") {
		t.Errorf("saqlangan: %s", got)
	}
}

// Bosganda oçiliş va diagramma (O123 tekşiruvi): hisobot özini boşqa tanlov bilan oçadi, köriş joriy tanlovni ham aytadi, manba
// almaşganda qoidalar qoladi, ustma-ust ustunlarda har öqning öz ustuni bor, çala sana taʼrif yangilanganda ham çala qoladi.
func TestUI_ReportDrillReview(t *testing.T) {
	a := errAppWith(t, nil)
	wares := "kind: catalog\nname: Wares\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: price, type: decimal, precision: 15, scale: 2}\n  - {name: unit, type: ref, ref: Catalog.Units, optional: true}\n"
	if err := os.WriteFile(filepath.Join(a.schema, "catalogs", "wares.yaml"), []byte(wares), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, src := range map[string]string{
		"own.yaml": "kind: report\nname: Own\nsource: Catalog.Wares\ncolumns: [title, price, unit]\ndrill:\n  - {column: title, open: Report.Own, filter: {unit: unit}}\n",
		"two.yaml": "kind: report\nname: Two\nquery: |\n  SELECT i.title AS title, i.price AS a, i.price AS b, i.price AS c FROM Catalog.Wares AS i ORDER BY title\n" +
			"chart: {type: bar, label: title, stacked: true, series: [{value: a}, {value: b}, {value: c, axis: right}]}\n",
		"per.yaml": "kind: report\nname: Per\nquery: SELECT s.number AS n FROM Document.Sale AS s WHERE s.date >= &From AND s.date < &To\n",
	} {
		if err := os.WriteFile(filepath.Join(a.schema, "reports", name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	kg, dona := a.create("/catalogs/Units", map[string]any{"title": "kg"}), a.create("/catalogs/Units", map[string]any{"title": "dona"})
	for i, u := range []string{kg, dona, kg} {
		a.create("/catalogs/Wares", map[string]any{"title": fmt.Sprintf("T%d", i), "price": fmt.Sprintf("%d.00", i+1), "unit": u})
	}
	p := newPage(t, a.url)
	rows := `[...document.querySelectorAll("main section.flush table tbody tr")].map((r) => r.cells[0].textContent).sort().join()`
	p.open("/#/report/Own")
	p.until("hammasi", rows+` === "T0,T1,T2"`)
	p.click("qator", `[...document.querySelectorAll("main section.flush table tbody tr")].find((r) => r.cells[0].textContent === "T0").cells[0]`)
	p.until("özi, endi bitta birlik", rows+` === "T0,T2" && location.hash === "#/report/Own"`)

	// Birligi yöq tovar bosilsa ham tanlov qoladi: avval nişon hamma tovarni körsatardi.
	p.open("/#/report/SalesByCustomer")
	a.create("/catalogs/Wares", map[string]any{"title": "T3", "price": "4.00"})
	p.open("/#/report/Own")
	p.until("tört tovar", rows+` === "T0,T1,T2,T3"`)
	p.click("birliksiz qator", `[...document.querySelectorAll("main section.flush table tbody tr")].find((r) => r.cells[0].textContent === "T3").cells[0]`)
	p.until("faqat birliksizi", rows+` === "T3"`)
	// Körişdagi izoh: joriy tanlovdan ötgan havola ham nomi bilan yoziladi, ID bilan emas.
	p.do(`(window.note = document.createElement("p"), drillPreview({ columns: [{ name: "title", type: "string" }], drill: [{ column: "title", kind: "report", name: "Own", filter: { title: "title" } }] },
	  new Map(), window.note, { unit__eq: ` + js(kg) + `, unit__empty: "true" }, state.meta.reports.find((r) => r.name === "Own"))({ cells: { title: "T0" } }))`)
	p.until("nomi bilan", `window.note.textContent.includes("unit__eq = kg") && window.note.textContent.includes("title = T0")`)

	p.open("/#/report/Two")
	p.click("körsatiş", byText("main button", `t("common.show")`))
	p.until("diagramma", `document.querySelectorAll("main svg.chart rect").length >= 12`)
	// Har yorliqda ikkita ustun: çap öqning ikki qatori ustma-ust, öng öqniki yonida.
	if got := p.str(`(() => { const r = [...document.querySelectorAll("main svg.chart rect")].filter((x) => x.querySelector("title")); return r.length + "/" + new Set(r.map((x) => x.getAttribute("x"))).size; })()`); got != "12/8" {
		t.Errorf("ustunlar/joylar: %s, kutilgan 12/8", got)
	}
	p.screenshot("stack")

	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	frame := func(js string) string {
		return `((d) => ` + js + `)(document.querySelector(".rd-pv .pf-frame")?.contentDocument)`
	}
	p.do(`openReportDesigner("Own")`)
	p.until("taʼrif", `rd?.name === "Own" && !!rd.def`)
	p.click("köriş", `document.querySelector("[data-rd-pv]")`)
	p.until("natija", frame(`d?.querySelectorAll("table.report tbody tr").length === 4 && ![...d.querySelectorAll("button.primary")].some((b) => b.disabled)`))
	p.do(frame(`((c) => { const s = c.querySelector(".cond-op"), i = c.querySelector(".cond-value input"); s.value = "gt"; s.dispatchEvent(new Event("change", { bubbles: true })); i.value = "1.5"; i.dispatchEvent(new Event("input", { bubbles: true })); })(d.querySelector('[data-cond="price"]'))`))
	p.do(frame(`[...d.querySelectorAll("button")].find((b) => b.textContent === d.defaultView.eval('t("common.show")')).click()`))
	p.until("uçtasi", frame(`d.querySelectorAll("table.report tbody tr").length === 3`))
	p.do(frame(`d.querySelectorAll("table.report tbody tr")[0].click()`))
	p.until("joriy tanlov ham aytildi", frame(`/unit = (kg|dona)/.test(d.querySelector("[data-drill-note]").textContent) && /price__gt = 1[.,]5/.test(d.querySelector("[data-drill-note]").textContent)`))
	p.screenshot("note")

	// Svod ustunlarida faqat guruhlaş maydoni qoladi; manba almaşsa qoida öçmaydi.
	if got := p.str(`((old) => { rd.p.group_by = ["title", "unit"]; rd.p.pivot = { field: "unit" }; const c = rdDrillColumns().join(); rd.p.group_by = old; delete rd.p.pivot; return c; })(rd.p.group_by)`); got != "title" {
		t.Errorf("svodda bosiladigan ustunlar: %s", got)
	}
	p.do(`((s) => { s.value = "Catalog.Units"; s.dispatchEvent(new Event("change")); })([...document.querySelectorAll(".fd-body select")].find((s) => s.value === "Catalog.Wares"))`)
	p.until("yangi manba, qoida joyida", `rd.p.source === "Catalog.Units" && rd.p.drill.length === 1 && !!document.querySelector('[data-drill="0"]')`)
	p.do(`closeReportDesigner()`)

	p.do(`openReportDesigner("Per")`)
	p.until("Per", `rd?.name === "Per" && !!rd.def`)
	p.click("köriş", `document.querySelector("[data-rd-pv]")`)
	p.until("sanalar", frame(`d?.querySelectorAll('.report-filter input[type="datetime-local"], .report-filter input[type="date"]').length === 2`))
	first := frame(`d.querySelectorAll(".report-filter input")[0]`)
	p.do(`document.querySelector(".rd-pv .pf-frame").contentWindow.focus(); ` + first + `.focus()`)
	p.key("Backspace", 8)
	p.until("çala", first+`.validity.badInput`)
	p.do(`(rd.p.column_synonyms = { n: { ru: "Nomer" } }, rd.p.filter_form = { columns: 2, order: [], hidden: [] }, rdDirty())`)
	p.until("yangi taʼrifda ham çala", frame(`d.defaultView.eval("state.reportPreview.report.filter_form?.columns") === 2 && d.querySelectorAll(".report-filter input")[0].validity.badInput`))
}
