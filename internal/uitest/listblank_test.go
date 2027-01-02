package uitest

import "testing"

// O176: 1366 pikselli ekranda sahifada böş ustunlar (şartnoma, buyurtma) joy olmaydi, hujjat summasi körinadi.
func TestUI_DocListHidesBlankColumns(t *testing.T) {
	a, r := savdoApp(t)
	p := savdoPage(t, a)
	p.size(1366, 768)
	p.open("/#/document/Purchase")
	const heads = `[...document.querySelectorAll("main .doc-list .grid thead th")].map((e) => e.textContent.trim())`
	const label = `((n) => lbl(metaOf("documents", "Purchase").header.find((f) => f.name === n)))`
	sum := `lbl(metaOf("documents", "Purchase").list_totals[0].field)`
	p.until("röyxat", `document.querySelector("main .doc-list .grid tbody tr")`)
	p.screenshot("list")
	if p.str(`String(`+heads+`.includes(`+label+`("contract")) || `+heads+`.includes(`+label+`("supplier_order")))`) != "false" {
		t.Errorf("böş ustunlar körinyapti: %s", p.str(heads+`.join(" | ")`))
	}
	if got := p.str(`(() => { const th = [...document.querySelectorAll("main .doc-list .grid thead th")].find((e) => e.textContent.trim() === ` + sum + `);
	  const w = th.closest(".table-wrap").getBoundingClientRect(), b = th.getBoundingClientRect(); return b.right <= w.right + 1 && b.right <= innerWidth ? "ok" : b.right + " > " + w.right; })()`); got != "ok" {
		t.Errorf("summa ustuni ekrandan taşqarida: %s", got)
	}

	// Sozlama oynasida böş ustun belgilangan va izohli: saqlansa - körinadi.
	p.do(`document.querySelector("main .doc-list .list-head details")?.setAttribute("open", "")`)
	p.do(`[...document.querySelectorAll("main .doc-list button")].find((b) => b.textContent === t("list.cols_title")).click()`)
	row := `[...document.querySelectorAll(".cols-dialog .setup-row")].find((e) => e.textContent.includes(` + label + `("contract")))`
	p.until("sozlama oynasi", row)
	if got := p.str(`String(` + row + `.querySelector("input").checked) + " " + String(` + row + `.textContent.includes(t("list.cols_empty")))`); got != "true true" {
		t.Errorf("sozlama oynasida böş ustun: %s", got)
	}
	p.click("saqlaş", `document.querySelector(".cols-dialog .btn.primary")`)
	p.until("saqlangan sozlamada ustun körinadi", heads+`.includes(`+label+`("contract"))`)
	p.do(`api("PUT", "/api/v1/settings/user/list/document.Purchase", {}).then(() => { state.listCols.clear(); render(); })`)
	p.until("yana yaşirin", `!`+heads+`.includes(`+label+`("contract"))`)

	// Bitta hujjatda şartnoma bor - ustun özi çiqadi.
	c := a.create("/catalogs/Contracts", map[string]any{"title": "Şartnoma-1", "owner": r.supplier})
	a.create("/documents/Purchase", map[string]any{"header": map[string]any{"supplier": r.supplier, "warehouse": r.warehouse, "contract": c, "date": "2026-01-03T09:00:00Z"}, "sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "1.00", "amount": "1.00"}}}})
	p.do(`render()`)
	p.until("tölgan ustun", heads+`.includes(`+label+`("contract"))`)
}
