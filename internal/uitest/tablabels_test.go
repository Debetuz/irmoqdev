package uitest

import (
	"strings"
	"testing"
)

// Oçiq sahifalar yorliqlari (O197): yangi element yorlig'ida maʼlumotnoma nomi bor, til almaşganda hamma yorliq yangi tilda. Ilgari
// yorliq matni saqlangan tilda qolardi, yangi element esa qaysi maʼlumotnomaniki ekani körinmasdi.
func TestUI_TabLabels(t *testing.T) {
	a, r := savdoApp(t)
	sale := a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.customer, "warehouse": r.warehouse, "date": "2026-01-10T09:00:00Z"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "25000.00", "amount": "25000.00"}}}})
	// Element nomi maʼlumotnoma nomi bilan boşlansa ham özgarmaydi.
	same := a.create("/catalogs/Warehouses", map[string]any{"title": "Склады A"})
	p := savdoPage(t, a)
	labels := func() string {
		return p.str(`[...document.querySelectorAll("#page-tabs .ptab-link")].map((e) => e.textContent).join("|")`)
	}
	want := func() string {
		return p.str(`(() => { const c = lbl(metaOf("catalogs", "Counterparties")), i = lbl(metaOf("catalogs", "Items")), d = lbl(metaOf("documents", "Sale"));
		  return [c, t("catalog.new_item", { name: i }), t("doc.new_title", { name: d }), "Склады A", window.saleTab.replace("@", d), t("nav.lock_date")].map((s) => s.length > 32 ? s.slice(0, 31) + "…" : s).join("|"); })()`)
	}
	var number string
	for _, path := range []string{"/#/catalog/Counterparties", "/#/catalog/Items/new", "/#/document/Sale/new", "/#/catalog/Warehouses/" + same, "/#/document/Sale/" + sale, "/#/lockdate"} {
		p.open(path)
		p.until("yorliq "+path, `document.querySelector("#page-tabs .ptab.active .ptab-link")?.getAttribute("href") === `+js(path[1:]))
		if strings.HasSuffix(path, sale) {
			number = p.str(`document.querySelector("#page-tabs .ptab.active").title.replace(lbl(metaOf("documents", "Sale")), "@")`)
		}
	}
	check := func(what string) {
		t.Helper()
		p.do(`window.saleTab = ` + js(number))
		if got, w := labels(), want(); got != w {
			t.Errorf("%s: yorliqlar %q, kutilgan %q", what, got, w)
		}
	}
	check("ruscha")
	for _, lang := range []string{"en", "uz-Cyrl"} {
		p.do(`localStorage.setItem("irmoq_lang", ` + js(lang) + `)`)
		p.open("/#/") // bosh sahifada ham
		p.until(lang+" yuklandi", `i18n.lang === `+js(lang)+` && document.querySelector("#page-tabs .ptab")`)
		check(lang)
	}
}
