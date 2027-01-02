package uitest

import "testing"

// O175: boş bazada boş sahifa birinçi qadamlarni körsatadi; bajarilgani belgilanadi, administrator yaşirsa boşqa çiqmaydi.
func TestUI_SavdoFirstSteps(t *testing.T) {
	a := startSavdo(t)
	org := a.create("/catalogs/Organizations", map[string]any{"title": "Asosiy taşkilot"}) // dasturda migratsiya yaratadi
	a.call("PUT", "/constants", map[string]any{"values": map[string]any{"main_organization": org}, "version": 0}, nil)
	p := savdoPage(t, a)
	const steps = `[...document.querySelectorAll("main .dash-setup li")].map((e) => e.className || "-").join(" ")`
	p.open("/#/")
	p.until("qadamlar", `document.querySelector("main .dash-setup")`)
	if got := p.str(steps); got != "next - - - -" {
		t.Errorf("boş baza: %q", got)
	}
	p.screenshot("empty")
	p.click("birinçi qadam", `document.querySelector("main .dash-setup li.next a")`)
	p.until("soliq rejimi formasi", `location.hash === "#/document/TaxRegimeSetup/new" && document.querySelector("main .doc-date-field, main .doc-date-bar")`)

	// Ombor yaratildi, soliq rejimi saqlandi, lekin ötkazilmadi: u hali bajarilmagan.
	a.create("/catalogs/Warehouses", map[string]any{"title": "Ombor-1"})
	regime := a.create("/documents/TaxRegimeSetup", map[string]any{"header": map[string]any{"date": "2026-01-01T00:00:00Z", "regime": "turnover"}})
	p.do(`(dirtyGuard = null, location.hash = "#/")`)
	p.until("ombor bajarildi", `document.querySelector("main .dash-setup li.done")`)
	if got := p.str(steps); got != "next done - - -" {
		t.Errorf("ombordan keyin: %q", got)
	}
	a.call("POST", "/documents/TaxRegimeSetup/"+regime+"/post", map[string]any{}, nil)
	p.do(`render()`)
	p.until("rejim bajarildi", steps+` === "done done next - -"`)

	p.click("yaşiriş", `document.querySelector("main .dash-setup button")`)
	p.until("yaşirildi", `!document.querySelector("main .dash-setup")`)
	p.do(`render()`)
	p.until("qayta çizildi", `document.querySelector("main .dash-actions")`)
	if p.str(`String(!!document.querySelector("main .dash-setup"))`) != "false" {
		t.Error("yaşirilgan röyxat qaytib çiqdi")
	}
}
