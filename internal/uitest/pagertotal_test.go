package uitest

import (
	"fmt"
	"testing"
)

// Sahifalaşda jami son va oxirgi sahifa (O198): ilgari 3000 tovarda ham faqat "Sahifa 1" yozilardi.
func TestUI_PagerTotal(t *testing.T) {
	a, r := savdoApp(t)
	for i := range 43 { // savdoApp dagi ikkitasi bilan 45
		a.create("/catalogs/Counterparties", map[string]any{"title": fmt.Sprintf("Mijoz %02d", i), "tin": fmt.Sprint(200000000 + i)})
	}
	var sales []string
	for range 21 {
		sales = append(sales, a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.customer, "warehouse": r.warehouse, "date": "2026-01-10T09:00:00Z"},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "25000.00", "amount": "25000.00"}}}}))
	}
	p := savdoPage(t, a)
	p.open("/#/catalog/Items")
	p.do(`localStorage.setItem("irmoq_page_size", "20")`)
	info := func(what string, pages, rows int) {
		t.Helper()
		p.until(what, fmt.Sprintf(`document.querySelector("main .pager-total")?.textContent === t("pager.total", { pages: "%d", total: "%d" })`, pages, rows))
	}
	rows := func(what string, page, n int) {
		t.Helper()
		p.until(what, fmt.Sprintf(`document.querySelector("main .pager")?.textContent.includes(t("pager.page", { n: %d })) && document.querySelectorAll("main .grid tbody tr").length === %d`, page, n))
	}
	edge := func(key string) string {
		return `document.querySelector('main .pager-edge[title="' + t(` + js(key) + `) + '"]')`
	}

	p.open("/#/catalog/Items")
	p.until("bitta sahifa: son söralmaydi", `document.querySelector("main .grid") && !document.querySelector("main .pager-total")`)
	p.open("/#/catalog/Counterparties")
	info("maʼlumotnoma jami", 3, 45)
	if p.str(`String(`+edge("pager.first")+`.disabled)`) != "true" {
		t.Error("birinçi sahifada «birinçi» tugmasi oçiq")
	}
	p.click("oxirgi sahifa", edge("pager.last"))
	rows("oxirgi sahifa", 3, 5)
	p.until("oxirgisi yopiq", edge("pager.last")+`.disabled`)
	p.click("birinçi sahifa", edge("pager.first"))
	rows("birinçi sahifa", 1, 20)
	p.fill("qidiruv", `document.querySelector("main .list-search")`, "Mijoz")
	p.key("Enter", 13)
	info("qidiruv böyiça", 3, 43)

	p.open("/#/document/Sale")
	info("hujjat jami", 2, 21)
	// Havoladagi qatʼiy şart: röyxatda belgilangan qoralamalar ham bor, son ularsiz emas.
	for _, id := range sales[:5] {
		a.call("POST", "/documents/Sale/"+id+"/deletion-mark", map[string]any{"deleted": true}, nil)
	}
	for _, c := range []struct {
		link string
		n    int
	}{{"posted=false", 21}, {"only_deleted=false", 21}, {"only_deleted=0&posted=0", 21}} {
		p.open("/#/document/Sale?" + c.link)
		info(c.link, 2, c.n)
		p.click("oxirgi sahifa", edge("pager.last"))
		rows(c.link+": oxirgi sahifa", 2, 1)
	}
}
