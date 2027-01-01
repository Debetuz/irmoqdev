package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// O121: hisobot dizaynerida ustun va parametr nomlari 4 tilda, körinişi va tartibi. Saqlangan faylda izohlar qoladi,
// nom hisobotda çiqadi, yozib turganda fokus yöqolmaydi.
func TestUI_ReportNames(t *testing.T) {
	a := errAppWith(t, nil)
	file := filepath.Join(a.schema, "reports", "nm.yaml")
	src := `kind: report
name: Nm
title: Narxlar
source: Catalog.Items
# tovar nomi
column_synonyms:
  title: {uz-Latn: Tovar}
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	a.create("/catalogs/Items", map[string]any{"title": "A", "price": "7.00", "unit": unit})
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.do(`(i18n.lang = "uz-Latn", openReportDesigner("Nm"))`)

	const table = `document.querySelector('[data-rd="columns"]')`
	row := func(name string) string { return table + `.querySelector('tr[data-col="` + name + `"]')` }
	cell := func(name, lang string) string { return row(name) + `.querySelector('input[lang="` + lang + `"]')` }
	typeIn := func(input, v string) {
		p.do(`((i) => { i.focus(); i.value = "` + v + `"; i.dispatchEvent(new Event("input", { bubbles: true })); })(` + input + `)`)
	}
	order := `[...` + table + `.querySelectorAll("tr[data-col]")].map((r) => r.dataset.col).join()`
	p.until("jadval", table+`?.querySelectorAll("tr[data-col]").length === 4 && rd.def && `+cell("title", "uz-Latn")+`.value === "Tovar"`)
	// Böş katakda maydonning öz nomi.
	p.until("öz nomi", cell("price", "ru")+`.placeholder !== "" && `+cell("price", "ru")+`.value === ""`)

	typeIn(cell("price", "uz-Latn"), "Narxi")
	// Boşqa röyxatlarda «Nomi (nom)», nom yozilayotgan katak qayta çizilmaydi.
	p.do(`document.querySelector('[data-rd="format"] button').click()`)
	p.until("röyxatda nom", `[...document.querySelector('[data-rd="format"] select').options].some((o) => o.value === "price" && o.textContent === "Narxi (price)")`)
	typeIn(cell("price", "uz-Latn"), "Narx")
	p.until("röyxat yangilandi", `[...document.querySelector('[data-rd="format"] select').options].some((o) => o.textContent === "Narx (price)") && document.activeElement === `+cell("price", "uz-Latn"))
	typeIn(cell("price", "en"), "Cost")
	typeIn(cell("price", "ru"), "Стоимость")
	// Parametrlar jadvali - şu nomlarning özi.
	param := `document.querySelector('[data-rd="filters"] tr[data-param="title"] input[lang="uz-Latn"]')`
	p.until("parametr jadvali", param+`?.value === "Tovar"`)
	typeIn(param, "Mahsulot")
	p.until("ikkalasi birga", cell("title", "uz-Latn")+`.value === "Mahsulot"`)
	typeIn(`document.querySelector('[data-rd="title"] input[lang="en"]')`, "Prices")
	// Faqat «en» yozilsa, boşqa tillarda ham şu körinadi - kulrang matn şuni aytadi.
	p.until("en zaxira", `document.querySelector('[data-rd="title"] input[lang="ru"]').placeholder === "Prices"`)

	// Tartib va körinişi.
	before := p.str(order)
	p.click("yuqoriga", row("price")+`.querySelector('[data-move="-1"]')`)
	p.until("tartib özgardi", `rd.p.columns.length === 4 && `+order+` !== "`+before+`"`)
	p.click("yaşirildi", row("unit")+`.querySelector('input[type=checkbox]')`)
	p.until("uçta ustun", `rd.p.columns.length === 3 && !rd.p.columns.includes("unit") && !!`+row("unit"))
	p.screenshot("names")
	// Tartib özgargaç taʼrif javobi kelguncha yozila boşlagan katak qayta çizilmaydi.
	p.click("pastga", row("price")+`.querySelector('[data-move="1"]')`)
	p.do(`(window.__seq = rd.seq, ` + cell("title", "uz-Latn") + `.focus(), window.__cell = document.activeElement)`)
	p.until("javob keldi", `rd.seq > window.__seq && rd.body?.columns?.join() === rd.p.columns.join()`)
	p.until("fokus joyida", `document.activeElement === window.__cell && window.__cell.isConnected`)
	// Manba almaşsa, yangisida yöq ustunning nomi olib taşlanadi, bori qoladi.
	p.do(`((s) => { window.__p = JSON.stringify(rd.p); s.value = "Catalog.Units"; s.dispatchEvent(new Event("change")); })([...document.querySelectorAll(".fd-body select")][0])`)
	p.until("yangi manba", `rd.p.source === "Catalog.Units" && !!rd.p.column_synonyms?.title && !rd.p.column_synonyms.price && !document.querySelector(".rd-stale")`)
	p.do(`(rd.p = JSON.parse(window.__p), rd.def = rd.colOrder = null, rdDirty())`)
	p.until("qaytdi", `rd.def && !document.querySelector(".rd-note").textContent && `+row("price")+`!== null`)
	p.do(`saveReportDesigner()`)
	p.until("saqlandi", `!rd.dirty`)
	out, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# tovar nomi", "title: {uz-Latn: Mahsulot}", "price: {", "uz-Latn: Narx", "en: Cost", "synonyms: {en: Prices}", "columns:"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("faylda %q yöq:\n%s", want, out)
		}
	}
	if strings.Contains(string(out), "- unit") {
		t.Errorf("yaşirilgan ustun yozildi:\n%s", out)
	}
	p.do(`(rd.pv.root.hidden && document.querySelector("[data-rd-pv]").click(), rdSoon(0))`)
	p.until("hisobotda nom", `document.querySelector(".rd-pv .pf-frame")?.contentDocument?.querySelector("table.report thead")?.textContent.includes("Стоимость")`)
	p.screenshot("split")

	// Sörov hisoboti: parametr nomi, tartib körsatilmaydi.
	p.do(`closeReportDesigner()`)
	q := "kind: report\nname: Nq\nquery: SELECT i.title AS title, i.title AS constructor FROM Catalog.Items AS i WHERE i.price >= &Min\n"
	if err := os.WriteFile(filepath.Join(a.schema, "reports", "nq.yaml"), []byte(q), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p.do(`openReportDesigner("Nq")`)
	min := `document.querySelector('[data-rd="filters"] tr[data-param="Min"] input[lang="uz-Latn"]')`
	p.until("sörov jadvali", `!!`+min+` && !!`+row("title")+` && !`+row("title")+`.querySelector("[data-move], input[type=checkbox]")`)
	typeIn(min, "Eng kam narx")
	typeIn(cell("title", "uz-Latn"), "Nomi")
	p.until("fokus qoldi", `rd.body?.param_synonyms?.Min?.["uz-Latn"] === "Eng kam narx" && rd.body.column_synonyms.title["uz-Latn"] === "Nomi" && document.activeElement === `+cell("title", "uz-Latn"))
	typeIn(cell("constructor", "uz-Latn"), "Quruvçi") // JavaScript'dagi meros kalit bilan bir xil nom
	p.until("constructor nomi", `rd.body?.column_synonyms && Object.hasOwn(rd.body.column_synonyms, "constructor")`)
	p.screenshot("query")
	p.do(`saveReportDesigner()`)
	p.until("saqlandi", `!rd.dirty`)
	out, err = os.ReadFile(filepath.Join(a.schema, "reports", "nq.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Min: {uz-Latn: Eng kam narx}", "title: {uz-Latn: Nomi}", "constructor: {uz-Latn: Quruvçi}"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("faylda %q yöq:\n%s", want, out)
		}
	}
}
