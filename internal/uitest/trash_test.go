package uitest

import "testing"

// «Удаление помеченных объектов» (A7, 0.59): röyxatdan havola orqali oçiladi, öçmagan yozuvning sababi - unga havola
// qilgan aniq hujjat (raqam va sana, bosib oçiladi), texnik nomsiz; hujjat ham belgilansa ikkalasi öçadi.
func TestUI_TrashReasons(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	doc := a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner, "date": "2026-01-10T09:00:00Z"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "2", "price": "6000.00"}}}})
	a.call("POST", "/catalogs/Items/"+r.item+"/deletion-mark", map[string]any{"deleted": true}, nil)

	p := newPage(t, a.url)
	p.open("/#/catalog/Items")
	link := `document.querySelector("main a[href='#/trash']")`
	p.until("röyxat", `!!document.querySelector("main .toggle input") && !`+link)
	menu := `document.querySelector("main .cmd-more summary")`
	p.click("yana", menu)
	p.click("belgilanganlarni körsatiş", `document.querySelector("main .toggle input")`)
	p.until("havola", `!!`+link)
	p.click("yana", menu)
	p.screenshot("list")
	p.click("havola", link)
	p.until("savat", `document.querySelectorAll("main tbody tr").length === 1`)
	_ = p.eval(`window.confirm = () => true`, nil)
	del := byText("main button", `t("trash.delete")`)
	p.click("öçiriş", del)
	why := `document.querySelector(".trash-blocked .trash-why")`
	p.until("sabab", why+`?.textContent.includes(lbl(metaOf("documents", "Sale"))) && !!`+why+`.querySelector("a[href*='`+doc+`']")`)
	p.until("texnik nom yöq", `!/Document\.|Catalog\.|Register\.|constraint/.test(document.querySelector(".trash-blocked").textContent)`)
	p.screenshot("blocked")

	a.call("POST", "/documents/Sale/"+doc+"/deletion-mark", map[string]any{"deleted": true}, nil)
	p.open("/#/")
	p.open("/#/trash")
	p.until("ikkalasi", `document.querySelectorAll("main tbody tr").length === 2`)
	p.click("öçiriş", del)
	p.until("böşadi", `document.querySelector("main").textContent.includes(t("trash.empty"))`)
	p.screenshot("done")
}
