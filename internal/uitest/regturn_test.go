package uitest

import "testing"

// D-L8: faqat aylanma yuritadigan registrda (qoldig'i yöq) «Qoldiq va aylanmalar» sahifasi server xatosini körsatardi.
func TestUI_TurnoverPageOfEveryRegister(t *testing.T) {
	a, _ := savdoApp(t)
	p := savdoPage(t, a) // rad etilgan sörov (400) konsolda körinib, testni yiqitadi
	p.open("/")
	p.until("sxema yuklandi", `state.meta && state.meta.registers.length > 10`)
	var regs []struct {
		Name    string `json:"name"`
		Balance bool   `json:"balance"`
	}
	if err := p.eval(`state.meta.registers.map((r) => ({ name: r.name, balance: r.kind === "balance" && r.resources.length > 0 }))`, &regs); err != nil {
		t.Fatal(err)
	}
	plain := 0
	for _, r := range regs {
		p.do(`location.hash = "#/regturnover/` + r.Name + `"`)
		title := `document.querySelector("main h1")?.textContent === lbl(metaOf("registers", ` + js(r.Name) + `))`
		if r.Balance {
			p.until(r.Name+" jadvali", title+` && [...document.querySelectorAll("main button")].some((b) => b.textContent === t("common.show")) && !document.querySelector("main .alert")`)
			continue
		}
		plain++
		p.until(r.Name+" izohi", title+` && document.querySelector("main .alert.info")?.textContent.includes(t("regturn.no_balance")) && !document.querySelector("main .alert.err")`)
		p.click("harakatlar", `document.querySelector('main .alert a[href="#/register/`+r.Name+`"]')`)
		p.until(r.Name+" harakatlari", `location.hash === "#/register/`+r.Name+`" && `+title)
	}
	if plain == 0 {
		t.Error("Savdo'da faqat aylanma registri topilmadi - test hech narsani tekşirmadi")
	}
}
