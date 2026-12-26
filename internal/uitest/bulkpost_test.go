package uitest

import (
	"testing"
)

// «Проведение документов»: davr va tur böyiça qoralamalar, serverda; natija sababi bilan (0.59).
func TestUI_BulkPost(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	draft := func(name, side, qty, date string) string {
		t.Helper()
		return a.create("/documents/"+name, map[string]any{"header": map[string]any{side: r.partner, "date": date},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": qty, "price": "6000.00"}}}})
	}
	draft("Sale", "customer", "2", "2026-01-10T09:00:00Z")
	draft("Receipt", "supplier", "5", "2026-01-05T09:00:00Z")
	draft("Receipt", "supplier", "1", "2026-03-05T09:00:00Z")

	p := newPage(t, a.url)
	p.open("/#/bulkpost")
	p.until("davr", `(() => { const [f, t] = document.querySelectorAll("main input[type=date]"); if (!t) return false; f.value = "2026-01-01"; t.value = "2026-01-31"; return true; })()`)
	p.click("topiş", byText("main button", `t("bulkpost.find")`))
	row := func(name string) string {
		return `[...document.querySelectorAll("main tbody tr")].find((e) => e.textContent.includes(lbl(metaOf("documents", "` + name + `"))))`
	}
	p.until("sanoq", row("Sale")+`?.textContent.includes("1") && `+row("Receipt")+`?.textContent.includes("1")`)
	run := byText("main button", `t("bulkpost.run", { n: 2 })`)
	p.until("tanlanmagan", `!`+run)
	p.click("sotuv", row("Sale")+`.querySelector("input")`)
	p.click("kirim", row("Receipt")+`.querySelector("input")`)
	p.screenshot("select")
	p.click("ötkaziş", run)
	p.until("natija", `document.getElementById("bulkpost-result")?.textContent.includes(t("doc.group_ok_post", { n: 2 }))`)
	p.screenshot("done")

	// Sahifadan çiqib qaytilganda oxirgi natija körinadi.
	p.open("/#/")
	p.open("/#/bulkpost")
	p.until("natija saqlandi", `document.getElementById("bulkpost-result")?.textContent.includes(t("doc.group_ok_post", { n: 2 }))`)
}
