package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Röyxat tugmalarining hammasi bitta hujjatga işlaydi (2026-12-31): bittasiga belgi qöyib boşqa qator bosilsa belgi olinadi
// (1C va Explorer kabi), aks holda "Oçiş" biriga, "Ötkaziş" boşqasiga ketardi. Bir neçta belgi esa joyida qoladi.
func TestUI_ListButtonsOneTarget(t *testing.T) {
	a := startAppWith(t, func(dir string) { stockNonNegative(t, dir) })
	r := a.seed()
	sale := func(qty string) string {
		return a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner, "date": "2026-01-20T09:00:00Z"},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": qty, "price": "6000.00"}}}})
	}
	a.receiptID(r, "10", true)
	short, good, third := sale("500"), sale("2"), sale("1")
	posted := func(id string) string {
		return p2(a, "/documents/Sale/"+id)
	}
	p := newPage(t, a.url)
	p.expectError("422")
	tr := func(id string) string { return `document.querySelector('main tbody tr[data-id="` + id + `"]')` }
	box := func(id string) string { return tr(id) + `.querySelector("input[type=checkbox]")` }
	btn := func(key string) string { return `document.querySelector("main .list-cmd [data-row-cmd=` + key + `]")` }
	only := func(id string) string {
		return `document.querySelectorAll("main tbody tr.selected").length === 1 && ` + tr(id) + `?.classList.contains("selected")`
	}
	post := byText(".group-bar button", `t("doc.group_post")`)
	p.open("/#/document/Sale")
	p.until("röyxat", `!!`+tr(good))
	p.click("birinçisiga belgi", box(short))
	p.until("belgilandi", only(short)+` && `+box(short)+`.checked`)
	p.until("ortiqça belgi yöq", btn("open")+`.disabled === false`)
	p.click("ikkinçi qator", tr(good)+`.cells[2]`)
	p.until("belgi olindi, tanlov ikkinçida", only(good)+` && !`+box(short)+`.checked && document.querySelector(".group-bar .muted").textContent === ""`)
	p.click("ötkaziş", post)
	p.until("ikkinçisi ötdi", tr(good)+`?.querySelector(".badge.ok") && `+only(good))
	if posted(short) != "false" || posted(good) != "true" {
		t.Errorf("tanlangan hujjat ötişi kerak edi: birinçi %s, ikkinçi %s", posted(short), posted(good))
	}

	// Bir neçta belgi: qatorni bosiş ularni olmaydi, bitta hujjatlik tugmalar faol emas.
	p.click("belgi 1", box(short))
	p.click("belgi 2", box(third))
	p.click("belgisiz qator", tr(good)+`.cells[2]`)
	p.until("belgilar joyida", only(good)+` && `+box(short)+`.checked && `+box(third)+`.checked && `+btn("open")+`.disabled && !`+post+`.disabled`)

	// Guruhdan bittasi ötmay qolsa belgi va tanlov şu bittasida.
	p.click("ötkaziş", post)
	p.until("ötmagani", `!!document.querySelector("#group-result") && `+box(short)+`?.checked && `+only(short)+` && !`+btn("open")+`.disabled`)
	p.click("oçiş", btn("open"))
	p.until("ötmagani oçildi", `location.hash === "#/document/Sale/`+short+`"`)
}

// p2 - hujjat ötkazilganmi ("true" yoki "false").
func p2(a *app, path string) string {
	a.t.Helper()
	var h struct {
		Header struct{ Posted, Deleted bool }
	}
	a.call("GET", path, nil, &h)
	if h.Header.Deleted {
		return "belgilangan"
	}
	if h.Header.Posted {
		return "true"
	}
	return "false"
}

// Oçiq formadagi «Öçirişga belgilaş»: hujjatni şu orada boşqa odam ötkazgan bölsa, u bildirmay bekor qilinmaydi va formada
// yozilgani saqlanadi. Forma almaşgandan keyin kelgan javob esa boşqa sahifaga tegmaydi.
func TestUI_FormMarkStale(t *testing.T) {
	a := startAppWith(t, func(dir string) { stockNonNegative(t, dir) })
	r := a.seed()
	id := a.receiptID(r, "10", false)
	p := newPage(t, a.url)
	p.expectError("409")
	mark := byText("main button", `t("deletion.mark")`)
	qty := cell(0, 1)
	p.open("/#/document/Receipt/" + id)
	p.until("forma", `!!(`+mark+`) && !!(`+qty+`)`)
	p.fill("miqdor", qty, "77")
	a.call("POST", "/documents/Receipt/"+id+"/post", map[string]any{}, nil)
	p.click("belgilaş", mark)
	p.until("holat eskirgani aytildi", `document.querySelector("main .alert.err")?.textContent.includes(t("err.stale_state"))`)
	if got := p2(a, "/documents/Receipt/"+id); got != "true" {
		t.Errorf("boşqa odam ötkazgan hujjat bekor qilindi: %s", got)
	}
	if got := p.str("(" + qty + ").value"); got != "77" {
		t.Errorf("yozilgan miqdor yöqoldi: %q", got)
	}

	// Sekin javob: forma yopilib boşqasi oçilgan.
	other := a.receiptID(r, "7", false)
	p.discard()
	p.open("/#/document/Receipt/" + other)
	p.until("forma 2", `!!(`+mark+`) && `+holdJS)
	p.until("sekin", `(__hold("api", ([m, u]) => m === "POST" && u.endsWith("/deletion-mark")), true)`)
	p.click("belgilaş", mark)
	p.until("sörov ketdi", `__calls.length === 1`)
	p.until("yangi hujjat", `(location.hash = "#/document/Receipt/new", true)`)
	p.until("yangi forma", `document.querySelector("main h1")?.textContent === t("doc.new_title", { name: lbl(metaOf("documents", "Receipt")) })`)
	p.fill("miqdor", qty, "5")
	p.until("tugadi", `(window.typed = `+qty+`, __free(), new Promise((ok) => setTimeout(() => ok(true), 700)))`)
	if got := p.str(`typed.isConnected + " " + typed.value`); got != "true 5" {
		t.Errorf("keçikkan belgilaş boşqa formani qayta çizdi: %s", got)
	}
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Röyxatdagi sekin amal tugaganda odam boşqa formada yozayotgan bölişi mumkin: u forma qayta çizilmaydi.
func TestUI_RowActionLateAnswer(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		stockNonNegative(t, dir)
		writeJournal(t, dir, "AllDocs", "documents: [Receipt, Sale]\nperiod: all\n")
	})
	r := a.seed()
	first, second := a.receiptID(r, "10", false), a.receiptID(r, "7", false)
	sale := a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner, "date": "2026-01-10T09:00:00Z"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "2", "price": "6000.00"}}}})
	p := newPage(t, a.url)
	tr := func(id string) string { return `document.querySelector('main tbody tr[data-id="` + id + `"]')` }
	btn := func(key string) string { return `document.querySelector("main .list-cmd [data-row-cmd=` + key + `]")` }
	post := byText(".group-bar button", `t("doc.group_post")`)
	qty := cell(0, 1)
	// Bitta qatorli röyxat: ustun boşidagi belgi ham şu qatorni tanlaydi, tugmalar işlaydi.
	p.open("/#/document/Sale")
	p.until("bitta hujjat", `!!`+tr(sale)+` && document.querySelectorAll("main tbody tr[data-id]").length === 1`)
	p.click("hammasiga belgi", `document.querySelector("main thead input[type=checkbox]")`)
	p.until("qator tanlandi", tr(sale)+`.classList.contains("selected") && !`+btn("open")+`.disabled`)

	p.open("/#/document/Receipt")
	p.until("röyxat", `!!`+tr(first)+` && `+holdJS)
	p.click("birinçi", tr(first)+`.cells[2]`)
	p.until("sekin", `(__hold("api", ([m, u]) => m === "POST" && u.endsWith("/post")), true)`)
	p.click("ötkaziş", post)
	p.until("sörov ketdi", `__calls.length === 1`)
	p.until("yangi hujjat", `(location.hash = "#/document/Receipt/new", true)`)
	p.until("yangi forma", `!!(`+qty+`)`)
	p.fill("miqdor", qty, "5")
	p.until("tugadi", `(window.typed = `+qty+`, __free(), new Promise((ok) => setTimeout(() => ok(true), 700)))`)
	if got := p.str(`typed.isConnected + " " + typed.value`); got != "true 5" {
		t.Errorf("röyxatdagi amal boşqa formani qayta çizdi: %s", got)
	}

	// Ikki nusxa ketma-ket: oxirgi bosilgani oçiladi, javoblar tartibi muhim emas.
	p.until("röyxatga", `(dirtyGuard = null, location.hash = "#/document/Receipt", true)`)
	p.until("röyxat", `!!`+tr(first)+` && !!`+btn("copy"))
	p.until("nusxa sörovlari alohida turadi", `(window.gates = {}, window.__api = api, api = async (m, u, ...x) => { if (m === "GET" && /\/Receipt\/[0-9a-f-]{36}$/.test(u)) await new Promise((ok) => { gates[u.slice(-36)] = ok; }); return __api(m, u, ...x); }, true)`)
	p.click("yana", `document.querySelector("main .cmd-more summary")`)
	p.click("birinçi", tr(first)+`.cells[2]`)
	p.until("nusxa 1", `(`+btn("copy")+`.click(), !!gates[`+js(first)+`])`)
	p.click("ikkinçi", tr(second)+`.cells[2]`)
	p.until("nusxa 2", `(`+btn("copy")+`.click(), !!gates[`+js(second)+`])`)
	p.until("birinçisi keldi", `(gates[`+js(first)+`](), new Promise((ok) => setTimeout(() => ok(true), 300)))`)
	if got := p.str(`location.hash`); got != "#/document/Receipt" {
		t.Errorf("eski nusxa oçildi: %s", got)
	}
	p.until("ikkinçisi keldi", `(gates[`+js(second)+`](), api = __api, true)`)
	p.until("ikkinçisining nusxasi", `location.hash === "#/document/Receipt/new" && (`+qty+`)?.value.startsWith("7")`)

	// Nusxa kelguniça boşqa sahifaga ötib qaytilsa u endi oçilmaydi.
	p.until("röyxatga", `(dirtyGuard = null, location.hash = "#/document/Receipt", true)`)
	p.until("röyxat", `!!`+tr(first)+` && !!`+btn("copy"))
	p.until("nusxa yana sekin", `(window.gates = {}, api = async (m, u, ...x) => { if (m === "GET" && /\/Receipt\/[0-9a-f-]{36}$/.test(u)) await new Promise((ok) => { gates[u.slice(-36)] = ok; }); return __api(m, u, ...x); }, true)`)
	p.click("birinçi", tr(first)+`.cells[2]`)
	p.until("nusxa", `(`+btn("copy")+`.click(), !!gates[`+js(first)+`])`)
	p.until("çiqildi", `(location.hash = "#/document/Sale", true)`)
	p.until("sotuvlar", `!!document.querySelector('main tbody tr[data-id="`+sale+`"]')`)
	p.until("qaytildi", `(location.hash = "#/document/Receipt", true)`)
	p.until("röyxat", `!!`+tr(first))
	p.until("eski nusxa keldi", `(gates[`+js(first)+`](), api = __api, new Promise((ok) => setTimeout(() => ok(true), 400)))`)
	if got := p.str(`location.hash`); got != "#/document/Receipt" {
		t.Errorf("qaytib kelingaç eski nusxa oçildi: %s", got)
	}

	// Jurnal: amal ketayotganda jadval yangilansa va amal rad etilsa, yangi jadvalning tugmalari qulflanib qolmaydi.
	jrow := func(doc string) string {
		return `[...document.querySelectorAll("main .journal-grid tbody tr")].find((x) => x.cells[2].textContent === lbl(metaOf("documents", ` + js(doc) + `)))`
	}
	jbtn := func(key string) string { return `document.querySelector("main .row-cmds [data-row-cmd=` + key + `]")` }
	p.until("jurnalga", `(dirtyGuard = null, location.hash = "#/journal/AllDocs", true)`)
	p.click("sotuv", jrow("Sale")+`.cells[3]`)
	p.until("rad etiladigan ötkaziş", `(window.__api = api, api = async (m, u, ...x) => { if (m === "POST" && u.endsWith("/post")) { await new Promise((ok) => { window.reject1 = ok; }); throw new Error("rad"); } return __api(m, u, ...x); }, true)`)
	p.click("ötkaziş", jbtn("post"))
	p.until("sörov ketdi", `!!window.reject1`)
	p.until("jadval yangilandi", `(async () => { const old = `+jrow("Sale")+`; await render(); return !old.isConnected && `+jbtn("post")+`.disabled; })()`)
	p.until("rad etildi, tugma faol", `(reject1(), new Promise((ok) => setTimeout(() => ok(!`+jbtn("post")+`.disabled && !`+jbtn("mark")+`.disabled), 200)))`)

	// Ikki turda bir xil ID (almaşinuvdan): birining amali boşqasini qulflamaydi.
	p.until("bir xil ID", `(window.sent = [], api = async (m, u, b) => { if (m === "POST" && u.endsWith("/post")) { const k = u.split("/")[4]; sent.push(k); await new Promise((ok) => { (window.free2 ||= {})[k] = ok; }); throw new Error("rad"); }
		const x = await __api(m, u, b); if (m === "GET" && u.startsWith("/api/v1/documents/Receipt?")) { x.splice(1); x[0].id = `+js(sale)+`; x[0].posted = false; } return x; }, render(), true)`)
	p.until("jadval", `document.querySelectorAll("main .journal-grid tbody tr").length === 2 && !`+jrow("Receipt")+`.querySelector(".ok")`)
	p.click("sotuv", jrow("Sale")+`.cells[3]`)
	p.click("ötkaziş", jbtn("post"))
	p.until("sotuv ketdi", `sent.join() === "Sale" && `+jbtn("post")+`.disabled`)
	p.click("kirim", jrow("Receipt")+`.cells[3]`)
	p.until("kirim tugmasi faol", `!`+jbtn("post")+`.disabled`)
	p.click("kirimni ötkaziş", jbtn("post"))
	p.until("ikkalasi ketdi", `sent.join() === "Sale,Receipt"`)
	p.until("sotuv tugadi: kirim hali band", `(free2.Sale(), new Promise((ok) => setTimeout(() => ok(`+jbtn("post")+`.disabled), 200)))`)
	p.click("sotuv", jrow("Sale")+`.cells[3]`)
	p.until("sotuv tugmasi faol", `!`+jbtn("post")+`.disabled`)
	p.click("kirim", jrow("Receipt")+`.cells[3]`)
	p.until("kirim ham tugadi", `(free2.Receipt(), new Promise((ok) => setTimeout(() => ok(!`+jbtn("post")+`.disabled), 200)))`)
}

// Nofaol qilingan hisob eski hujjatlarda turadi: jurnal va hisobot filtrida uni tanlab bölişi kerak, yangi hujjatda - yöq.
func TestUI_FilterInactiveAccount(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		y := "kind: document\nname: Memo\nheader:\n  - {name: account, type: ref, ref: ChartOfAccounts.Main, synonyms: {en: \"Acc\", ru: \"Acc\", uz-Cyrl: \"Acc\", uz-Latn: \"Acc\"}}\n"
		if err := os.WriteFile(filepath.Join(dir, "documents", "memo.yaml"), []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
		writeJournal(t, dir, "Memos", "documents: [Memo]\nperiod: all\nfilters: [account]\n")
	})
	acc := a.create("/charts/Main", map[string]any{"code": "9499", "title": "Eski xarajat", "parent": "9400", "is_active": true})
	a.create("/documents/Memo", map[string]any{"header": map[string]any{"account": acc, "date": "2026-01-10T09:00:00Z"}})
	var list []struct {
		ID      string
		Version int
	}
	a.call("GET", "/charts/Main", nil, &list)
	for _, x := range list {
		if x.ID == acc {
			a.call("PUT", "/charts/Main/"+acc, map[string]any{"code": "9499", "title": "Eski xarajat", "is_active": false, "version": x.Version}, nil)
		}
	}
	p := newPage(t, a.url)
	p.open("/#/journal/Memos")
	sel := `document.querySelector("main .list-filter .doc-filter-ref select")`
	has := `[...` + sel + `.options].some((o) => o.value === ` + js(acc) + `)`
	p.until("filtrda nofaol hisob bor", sel+`?.options.length > 3 && `+has)
	p.until("oyna", `(`+sel+`.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, cancelable: true, button: 0 })), true)`)
	const dlg = `document.querySelector(".overlay .choose-account")`
	row := `[...` + dlg + `.querySelectorAll("tbody tr.clickable")].find((r) => r.cells[0].textContent.trim().startsWith("9499"))`
	p.until("nofaolligi aytilgan", `!!`+dlg+` && `+row+`?.textContent.includes(t("chart.inactive"))`)
	p.click("9499", row+`.cells[1]`)
	p.until("eski hujjat topildi", `!document.querySelector(".overlay") && document.querySelectorAll("main .journal-grid tbody tr[data-id], main .journal-grid tbody tr.clickable").length === 1 && `+sel+`.value === `+js(acc))

	p.open("/#/document/Memo/new")
	entry := `(` + field("documents", "Memo", "account") + `)`
	p.until("yangi hujjatda nofaol hisob yöq", entry+`?.options.length > 3 && ![...`+entry+`.options].some((o) => o.value === `+js(acc)+`)`)
}
