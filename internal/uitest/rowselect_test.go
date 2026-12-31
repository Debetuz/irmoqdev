package uitest

import (
	"testing"
)

// dbl - ikki marta bosiş (brauzerdagidek: ikki click va dblclick).
func dbl(el string) string {
	return `(() => { const e = ` + el + `; if (!e) return false;
	  for (const [k, n] of [["click", 1], ["click", 2], ["dblclick", 2]]) e.dispatchEvent(new MouseEvent(k, { bubbles: true, cancelable: true, detail: n })); return true; })()`
}

// Hujjatlar röyxati va jurnalda qator bosilsa 1C dagidek faqat tanlanadi (2026-12-31): fon özgaradi, tugmalar şu
// qatorga işlaydi, hujjat ikki marta bosilganda yoki Enter bilan oçiladi.
func TestUI_RowSelectJournal(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		stockNonNegative(t, dir)
		writeJournal(t, dir, "AllDocs", "documents: [Receipt, Sale]\nperiod: all\n")
	})
	r := a.seed()
	receipt := a.receiptID(r, "10", true)
	sale := a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner, "date": "2026-01-10T09:00:00Z"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "2", "price": "6000.00"}}}})
	p := newPage(t, a.url)
	const journal = "#/journal/AllDocs"
	row := func(doc string) string {
		return `[...document.querySelectorAll("main .journal-grid tbody tr")].find((x) => x.cells[2].textContent === lbl(metaOf("documents", ` + js(doc) + `)))`
	}
	btn := func(key string) string { return `document.querySelector("main .row-cmds [data-row-cmd=` + key + `]")` }
	only := func(doc string) string {
		return `document.querySelectorAll("main .journal-grid tr.selected").length === 1 && ` + row(doc) + `.classList.contains("selected") && location.hash === ` + js(journal)
	}

	p.open("/" + journal)
	p.until("tanlanmagan - tugmalar faol emas", `!!`+row("Sale")+` && [...document.querySelectorAll("main .row-cmds button")].length === 6 && [...document.querySelectorAll("main .row-cmds button")].every((b) => b.disabled)`)
	plain := p.str(`getComputedStyle(` + row("Sale") + `.cells[3]).backgroundColor`)
	p.click("sotuv qatori", row("Sale")+`.cells[3]`)
	p.until("tanlandi, sahifa özgarmadi", only("Sale"))
	p.do(`(document.querySelector("main h1").dispatchEvent(new MouseEvent("mouseover", { bubbles: true })), null)`)
	if got := p.str(`getComputedStyle(` + row("Sale") + `.cells[3]).backgroundColor`); got == plain {
		t.Errorf("tanlangan qator foni özgarmadi: %s", got)
	}
	p.until("qoralama tugmalari", `!`+btn("open")+`.disabled && !`+btn("copy")+`.disabled && !`+btn("post")+`.disabled && `+btn("unpost")+`.disabled && !`+btn("mark")+`.disabled`)
	p.screenshot("selected")
	p.click("kirim qatori", row("Receipt")+`.cells[3]`)
	p.until("tanlov köçdi", only("Receipt")+` && `+btn("post")+`.disabled && !`+btn("unpost")+`.disabled && !`+btn("moves")+`.disabled`)

	// Belgilaş: amaldan keyin tanlov joyida, tugma teskarisiga almaşadi.
	p.click("sotuv qatori", row("Sale")+`.cells[3]`)
	p.click("belgilaş", btn("mark"))
	p.until("çizildi, tanlov joyida", only("Sale")+` && `+row("Sale")+`.classList.contains("deleted") && `+btn("mark")+`.textContent === t("deletion.unmark") && `+btn("post")+`.disabled`)
	p.click("belgini oliş", btn("mark"))
	p.until("oddiy qator", only("Sale")+` && !`+row("Sale")+`.classList.contains("deleted")`)

	// Klaviatura: ↑↓ tanlaydi, Delete savol bilan belgilaydi, Enter oçadi.
	grid := `document.querySelector("main .journal-grid")`
	p.until("fokus jadvalda", `(`+grid+`.focus(), document.activeElement === `+grid+`)`)
	p.until("↑", keyExpr("ArrowUp", ""))
	p.until("kirim tanlandi", only("Receipt"))
	p.until("↓", keyExpr("ArrowDown", ""))
	p.until("sotuv tanlandi", only("Sale"))
	p.until("Delete", keyExpr("Delete", ""))
	p.until("belgilandi", only("Sale")+` && `+row("Sale")+`.classList.contains("deleted") && document.activeElement === `+grid)
	if len(p.dialog) != 1 {
		t.Errorf("Delete bitta savol berişi kerak: %q", p.dialog)
	}
	p.until("Enter", keyExpr("Enter", ""))
	p.until("sotuv oçildi", `location.hash === "#/document/Sale/`+sale+`"`)

	// Qaytganda oçilgan qator tanlangan; ikki marta bosiş oçadi.
	p.open("/" + journal)
	p.until("ikki marta", dbl(row("Receipt")+`?.cells[3]`))
	p.until("kirim oçildi", `location.hash === "#/document/Receipt/`+receipt+`"`)
	p.until("jurnalga qaytiş", `(location.hash = `+js(journal)+`, true)`)
	p.until("kirim tanlangan holda", `!!`+row("Receipt")+` && `+only("Receipt"))

	// Barmoq bilan bosişda ikki marta bosiş noqulay: avvalgidek darhol oçiladi.
	p.until("barmoq", `(`+row("Sale")+`.cells[3].dispatchEvent(new PointerEvent("click", { bubbles: true, pointerType: "touch" })), true)`)
	p.until("sotuv oçildi", `location.hash === "#/document/Sale/`+sale+`"`)
}

// Hujjat röyxatida ham şunday: belgi qöyilmagan bölsa ötkaziş tugmalari tanlangan qatorga işlaydi.
func TestUI_RowSelectDocumentList(t *testing.T) {
	a := startAppWith(t, func(dir string) { stockNonNegative(t, dir) })
	r := a.seed()
	first := a.receiptID(r, "10", false)
	a.receiptID(r, "7", false)
	p := newPage(t, a.url)
	tr := `document.querySelector('main tbody tr[data-id="` + first + `"]')`
	btn := func(key string) string { return `document.querySelector("main .list-cmd [data-row-cmd=` + key + `]")` }
	group := func(key string) string { return byText(".group-bar button", `t(`+js(key)+`)`) }
	p.open("/#/document/Receipt")
	p.until("tanlanmagan", `!!`+tr+` && `+btn("open")+`.disabled && `+group("doc.group_post")+`.disabled`)
	p.click("qator", tr+`.cells[2]`)
	p.until("tanlandi", `location.hash === "#/document/Receipt" && `+tr+`.classList.contains("selected") && !`+btn("open")+`.disabled && !`+group("doc.group_post")+`.disabled && `+group("doc.group_unpost")+`.disabled`)
	p.until("belgilaş tugmasi belgi bilan, nomi aytiladi", btn("mark")+`.querySelector("svg") && `+btn("mark")+`.getAttribute("aria-label") === t("deletion.mark") && `+btn("mark")+`.title === t("deletion.mark")`)
	p.screenshot("selected")
	p.click("ötkaziş", group("doc.group_post"))
	p.until("faqat şu hujjat ötdi", `document.querySelectorAll("main .badge.ok").length === 1 && `+tr+`.querySelector(".badge.ok") && `+tr+`.classList.contains("selected") && `+group("doc.group_post")+`.disabled && !`+group("doc.group_unpost")+`.disabled`)
	// Belgi qöyilsa tugmalar belgilanganlarga tegişli, bittasi oçiladigan - belgilangani.
	p.click("ikkinçisini belgilaş", `document.querySelector('main tbody tr:not([data-id="`+first+`"]) input[type=checkbox]')`)
	p.until("tugma belgilanganga", `!`+group("doc.group_post")+`.disabled && !`+btn("open")+`.disabled`)
	p.click("belgini oliş", `document.querySelector('main tbody tr:not([data-id="`+first+`"]) input[type=checkbox]')`)
	p.click("birinçi qator", tr+`.cells[2]`)
	p.click("oçiş", btn("open"))
	p.until("oçildi", `location.hash === "#/document/Receipt/`+first+`"`)
}
