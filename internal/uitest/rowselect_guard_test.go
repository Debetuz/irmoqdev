package uitest

import "testing"

// hold - app.js dagi global funksiyani töxtatib turadi: çaqiruvlar __calls ga yoziladi, __free() dan keyin davom etadi.
const holdJS = `(() => { window.__calls = []; window.__hold = (name, when) => { const f = window[name]; const gate = new Promise((ok) => { window.__free = () => { window[name] = f; ok(); }; });
  window[name] = async (...a) => { if (when(a)) { __calls.push(a); await gate; } return f(...a); }; }; return true; })()`

// Tanlangan qator va tugmalar doim bir hujjatga tegişli (2026-12-31): jurnal yangilanayotganda, bir xil ID da, oyna
// ortida, sekin ötkazişda va boşqa odam ötkazib qöygan hujjatda.
func TestUI_RowSelectJournalGuards(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		stockNonNegative(t, dir)
		writeJournal(t, dir, "AllDocs", "documents: [Receipt, Sale]\nperiod: all\n")
	})
	r := a.seed()
	receipt := a.receiptID(r, "10", true)
	sale := a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner, "date": "2026-01-10T09:00:00Z"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "2", "price": "6000.00"}}}})
	p := newPage(t, a.url)
	p.expectError("409") // boşqa odam holatni özgartirgan
	row := func(doc string) string {
		return `[...document.querySelectorAll("main .journal-grid tbody tr")].find((x) => x.cells[2].textContent === lbl(metaOf("documents", ` + js(doc) + `)))`
	}
	btn := func(key string) string { return `document.querySelector("main .row-cmds [data-row-cmd=` + key + `]")` }
	only := func(doc string) string {
		return `document.querySelectorAll("main .journal-grid tr.selected").length === 1 && ` + row(doc) + `?.classList.contains("selected")`
	}
	p.open("/#/journal/AllDocs")
	p.until("jurnal", `!!`+row("Sale")+` && `+holdJS)

	// Yangilaniş ketayotganda boşqa qator tanlandi: yangi jadvalda ham şu qator yonadi.
	p.click("kirim", row("Receipt")+`.cells[3]`)
	p.until("yangilaniş boşlandi", `(__hold("journalSummary", () => true), window.__old = `+row("Sale")+`, render(), true)`)
	p.until("yangilaniş kutmoqda", `__calls.length === 1`)
	p.click("sotuv", row("Sale")+`.cells[3]`)
	p.until("davom", `(__free(), true)`)
	p.until("yangi jadvalda ham sotuv", `!__old.isConnected && `+only("Sale")+` && !`+btn("post")+`.disabled && `+btn("unpost")+`.disabled`)

	// Oyna ortidagi jadvalga klaviş ötmaydi.
	p.until("fokus jadvalda", `(document.querySelector("main .journal-grid").focus(), showStructure("Sale", `+js(sale)+`), true)`)
	p.until("oyna", `!!document.querySelector(".overlay .doc-tree") && document.querySelector(".overlay").contains(document.activeElement)`)
	p.until("Delete", `(document.querySelector("main .journal-grid").dispatchEvent(new KeyboardEvent("keydown", { key: "Delete", bubbles: true })), true)`)
	if len(p.dialog) != 0 {
		t.Errorf("oyna ortida belgilaş savoli çiqdi: %q", p.dialog)
	}
	p.click("yopiş", `document.querySelector(".overlay .icon-btn")`)

	// Sekin ötkaziş: qator qayta tanlansa ham ikkinçi sörov ketmaydi.
	p.until("sekin", `(__calls.length = 0, __hold("api", ([m, u]) => m === "POST" && u.endsWith("/post")), true)`)
	p.click("ötkaziş", btn("post"))
	p.until("sörov ketdi", `__calls.length === 1`)
	p.click("yana sotuv", row("Sale")+`.cells[3]`)
	p.until("tugma qulflangan", btn("post")+`.disabled && `+btn("mark")+`.disabled`)
	p.until("menyudan", `(docRowItems(metaOf("documents", "Sale"), "Sale", { id: `+js(sale)+`, posted: false, deleted: false }).find((x) => x.key === "post").onClick(), true)`)
	if n := p.str(`String(__calls.length)`); n != "1" {
		t.Errorf("ötkaziş sörovlari = %s", n)
	}
	p.until("tugadi", `(__free(), true)`)
	p.until("ötdi", only("Sale")+` && !`+btn("unpost")+`.disabled`)

	// Öz amalidan keyin röyxat yangilangunça ham qator yangi holatda: belgilaş "boşqa odam özgartirgan" deb rad etilmaydi.
	p.until("yangilanmay turibdi", `(window.__render = render, render = async () => {}, true)`)
	p.click("bekor qiliş", btn("unpost"))
	p.until("tugma almaşdi", `!`+btn("post")+`.disabled && `+btn("unpost")+`.disabled`)
	p.click("ötkaziş", btn("post"))
	p.until("tugma qaytdi", `!`+btn("unpost")+`.disabled`)
	p.click("belgilaş", btn("mark"))
	p.until("belgilandi", `(async () => { const x = await api("GET", "/api/v1/documents/Sale/`+sale+`"); return x.header.deleted && !x.header.posted; })()`)
	p.until("belgi oliş tugmasi", btn("mark")+`.textContent === t("deletion.unmark") && !`+btn("mark")+`.disabled`)
	p.click("belgini oliş", btn("mark"))
	p.until("belgisiz", `!`+btn("post")+`.disabled`)
	p.click("yana ötkaziş", btn("post"))
	p.until("ötdi", `!`+btn("unpost")+`.disabled`)
	// Jonli xabar bu yerda keçikkan deb olinadi: u kelsa jadval bosişdan oldin yangilanib, eski holat qolmasdi.
	p.until("jonli xabarsiz", `(clearTimeout(live.refreshTimer), liveScheduleRefresh = () => {}, true)`)
	p.until("yangilanadi", `(async () => { render = __render; await render(); return true; })()`)
	p.until("jadval", only("Sale")+` && !`+btn("unpost")+`.disabled`)

	// Boşqa odam bekor qilgan: xatodan keyin jadval yangilanadi.
	p.until("jadval eski", `(window.__render = render, render = async () => {}, true)`)
	a.call("POST", "/documents/Sale/"+sale+"/unpost", map[string]any{}, nil)
	p.until("jadval yana yangilanadi", `(render = __render, true)`)
	p.click("bekor qiliş", btn("unpost"))
	p.until("xatodan keyin yangi holat", only("Sale")+` && !`+btn("post")+`.disabled && `+btn("unpost")+`.disabled`)

	// Qoralama deb turgan hujjatni boşqa odam ötkazib qöygan: belgilaş uni bildirmay bekor qilmaydi.
	p.until("jadval eski 2", `(render = async () => {}, true)`)
	a.call("POST", "/documents/Sale/"+sale+"/post", map[string]any{}, nil)
	p.until("jadval yana yangilanadi 2", `(render = __render, true)`)
	p.click("belgilaş", btn("mark"))
	p.until("belgilanmadi, yangi holat", only("Sale")+` && !`+btn("unpost")+`.disabled && !`+row("Sale")+`.classList.contains("deleted")`)

	// Ikki turda bir xil ID: tanlov va tugma bitta qatorniki.
	p.until("bir xil ID", `(window.__api = api, api = async (m, u, b) => { const x = await __api(m, u, b); if (m === "GET" && u.startsWith("/api/v1/documents/Receipt?")) x.forEach((y) => { y.id = `+js(sale)+`; y.posted = false; }); return x; }, render(), true)`)
	p.until("jadval", `!!`+row("Receipt")+` && !`+row("Receipt")+`.querySelector(".ok")`)
	p.click("kirim qatori", row("Receipt")+`.cells[3]`)
	p.until("tugma kirimniki", only("Receipt")+` && !`+btn("post")+`.disabled && `+btn("unpost")+`.disabled`)
	p.until("asli", `(api = __api, true)`)
	_ = receipt

	// Keçikkan nusxa boşqa sahifani bosib ötmaydi.
	p.until("jadval 2", `(render(), true)`)
	p.until("kirim ötkazilgan", `!!`+row("Receipt")+`?.querySelector(".ok, .posted, svg, .badge")`)
	p.click("sotuv 2", row("Sale")+`.cells[3]`)
	p.until("sekin nusxa", `(__calls.length = 0, __hold("api", ([m, u]) => m === "GET" && u.endsWith("/Sale/`+sale+`")), true)`)
	p.click("nusxa", btn("copy"))
	p.until("nusxa ketdi", `__calls.length === 1`)
	p.until("boşqa sahifa", `(location.hash = "#/document/Receipt", true)`)
	p.until("röyxat oçildi", `!!document.querySelector("main .doc-list tbody tr")`)
	p.until("nusxa keldi", `(__free(), new Promise((ok) => setTimeout(() => ok(true), 300)))`)
	if got := p.str(`location.hash`); got != "#/document/Receipt" {
		t.Errorf("keçikkan nusxa sahifani almaştirdi: %s", got)
	}
}

// Hujjatlar röyxatida belgi qöyilgan qator tanlanadi ham: Delete, "Öçirişga belgilaş" va oçiş bir qatorga işlaydi. Bitta
// tanlangan qatorni ötkaziş - oddiy ötkaziş, guruhlab emas (töxtagan navbatdagi hujjat ham ötadi).
func TestUI_RowSelectListGuards(t *testing.T) {
	a := startAppWith(t, func(dir string) { stockNonNegative(t, dir) })
	r := a.seed()
	first, second := a.receiptID(r, "10", false), a.receiptID(r, "7", false)
	p := newPage(t, a.url)
	tr := func(id string) string { return `document.querySelector('main tbody tr[data-id="` + id + `"]')` }
	btn := func(key string) string { return `document.querySelector("main .list-cmd [data-row-cmd=` + key + `]")` }
	only := func(id string) string {
		return `document.querySelectorAll("main tbody tr.selected").length === 1 && ` + tr(id) + `?.classList.contains("selected")`
	}
	p.open("/#/document/Receipt")
	p.until("röyxat", `!!`+tr(first)+` && `+holdJS)
	p.click("birinçi", tr(first)+`.cells[2]`)
	p.click("ikkinçisiga belgi", tr(second)+`.querySelector("input[type=checkbox]")`)
	p.until("tanlov ham ikkinçida", only(second))
	p.click("belgilaş", btn("mark"))
	p.until("ikkinçisi belgilandi", tr(second)+`?.classList.contains("deleted") && !`+tr(first)+`.classList.contains("deleted") && `+only(second))
	p.click("belgini oliş", btn("mark"))
	p.until("qaytdi", `!`+tr(second)+`?.classList.contains("deleted")`)

	// Bir neçta belgi: bitta hujjatlik amallar faol emas, Delete ham.
	p.click("birinçi belgi", tr(first)+`.querySelector("input[type=checkbox]")`)
	p.click("ikkinçi belgi", tr(second)+`.querySelector("input[type=checkbox]")`)
	p.until("faol emas", btn("mark")+`.disabled && `+btn("open")+`.disabled`)
	p.until("Delete", `(document.querySelector("main [data-grid]").focus(), document.querySelector("main [data-grid]").dispatchEvent(new KeyboardEvent("keydown", { key: "Delete", bubbles: true })), true)`)
	if len(p.dialog) != 0 {
		t.Errorf("bir neçta belgida Delete bittasini söradi: %q", p.dialog)
	}
	p.click("birinçi belgi oliş", tr(first)+`.querySelector("input[type=checkbox]")`)
	p.click("ikkinçi belgi oliş", tr(second)+`.querySelector("input[type=checkbox]")`)

	// Qator menyusi ham qatorni tanlaydi.
	p.click("birinçi qator menyusi", tr(first)+`.querySelector(".row-act-btn")`)
	p.until("tanlandi", only(first)+` && (closeRowMenu(), true)`)

	p.until("kuzatiş", `(__hold("api", ([m, u]) => m === "POST" && u.endsWith("/post")), true)`)
	p.click("ötkaziş", byText(".group-bar button", `t("doc.group_post")`))
	p.until("sörov", `__calls.length === 1`)
	if got := p.str(`String(!!__calls[0][2].group)`); got != "false" {
		t.Errorf("bitta tanlangan qator guruhlab yuborildi")
	}
	p.click("yana şu qator", tr(first)+`.cells[2]`)
	p.until("qulflangan", byText(".group-bar button", `t("doc.group_post")`)+`.disabled`)
	p.until("davom", `(__free(), true)`)
	p.until("ötdi", tr(first)+`?.querySelector(".badge.ok") && `+only(first))
}
