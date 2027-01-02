package uitest

import "testing"

// Yopiq davrdagi hujjat (O195): formada "davr yopilgan" belgisi bor, ötkazilgani faqat köriladi. Ilgari u oddiy hujjat kabi
// tahrirlanardi, rad etiş esa saqlaşda çiqardi.
func TestUI_PeriodLockMark(t *testing.T) {
	a, r := savdoApp(t)
	head := map[string]any{"supplier": r.supplier, "warehouse": r.warehouse, "date": "2026-01-10T09:00:00Z"}
	rows := []any{map[string]any{"item": r.item, "quantity": "1", "price": "20000.00", "amount": "20000.00"}}
	posted := a.posted("Purchase", head, rows)
	draft := a.create("/documents/Purchase", map[string]any{"header": head, "sections": map[string]any{"rows": rows}})
	p := savdoPage(t, a)
	mark := `document.querySelector("main .period-locked")`
	btn := func(name string) string { return `document.querySelector("main [data-cmd=` + name + `]")` }
	form := func(what, id, state string) {
		t.Helper()
		p.open("/#/document/Purchase/" + id)
		p.until(what, `document.querySelector("main .doc-form") && document.querySelector("main .doc-form.doc-locked") `+state+` null`)
	}
	form("oçiq davr: tahrirlanadi", posted, "===")
	if p.str(`!`+mark+` && !!`+btn("save")+` && !!`+btn("unpost")) != "true" {
		t.Error("oçiq davrdagi ötkazilgan hujjat tahrirlanişi kerak")
	}
	a.call("PUT", "/settings/lock-date", map[string]any{"date": "2026-01-31"}, nil)
	p.open("/#/") // şu hujjat qayta oçiladi
	form("yopiq davr: faqat köriş", posted, "!==")
	if p.str(`!!`+mark+` && `+mark+`.textContent.includes(t("doc.period_locked_posted")) && !`+btn("save")+` && !`+btn("post")+` && !`+btn("unpost")+` && !`+btn("mark")) != "true" {
		t.Errorf("yopiq davrdagi ötkazilgan hujjat: belgi %q", p.str(`String(`+mark+`?.textContent)`))
	}
	form("yopiq davr: qoralama", draft, "===")
	if p.str(`!!`+mark+` && `+mark+`.textContent.includes(t("doc.period_locked_draft")) && !!`+btn("save")) != "true" {
		t.Errorf("yopiq davrdagi qoralama: belgi %q", p.str(`String(`+mark+`?.textContent)`))
	}
}
