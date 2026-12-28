package uitest

import "testing"

// Hisoblar rejasida faqat hisoblar röyxati turadi; aylanma-saldo (guruh jami va sana bilan) - registrning öz sahifasida.
func TestUI_ChartWithoutBalances(t *testing.T) {
	a := startApp(t)
	supplier := a.create("/catalogs/Counterparties", map[string]any{"title": "Taʼminotçi", "tin": "123456789"})
	var accounts []struct {
		ID   string `json:"id"`
		Code string `json:"code"`
	}
	a.call("GET", "/charts/Main", nil, &accounts)
	ids := map[string]string{}
	for _, x := range accounts {
		ids[x.Code] = x.ID
	}
	expense := func(code, amount, period string) {
		id := a.create("/documents/Expense", map[string]any{"header": map[string]any{"supplier": supplier, "account": ids[code], "amount": amount, "note": "n"}, "sections": map[string]any{}})
		a.call("POST", "/documents/Expense/"+id+"/post", map[string]any{"period": period}, nil)
	}
	expense("9410", "100.00", "2026-09-01T09:00:00Z")
	expense("9420", "250.50", "2026-09-10T09:00:00Z")

	p := newPage(t, a.url)
	p.open("/#/chart/Main")
	p.until("hisoblar röyxati", `document.querySelector("main h1")?.textContent === metaLbl("charts", "Main") && [...document.querySelectorAll("main tbody tr")].some((r) => r.cells[0].textContent === "9410")`)
	if got := p.str(`document.querySelectorAll("main table").length + "|" + document.querySelectorAll("main input").length`); got != "1|0" {
		t.Errorf("rejada bitta jadval bölişi va sana maydoni bölmasligi kerak: %s", got)
	}

	p.click("Aylanma-saldo", `document.querySelector('main .page-head a[href="#/ledgerbalance/Journal"]')`)
	// row - hisob qatoridagi summalar: Debet, Kredit, Saldo Dt, Saldo Kt (ajratgiç probel oddiysiga keltiriladi).
	row := func(code string) string {
		return `[...document.querySelectorAll("main tbody tr")].filter((r) => r.cells[0].textContent === "` + code + `").map((r) => [...r.cells].slice(2).map((c) => c.textContent.replace(/\s/g, " ").replace(",", ".")).join("|")).join(";")`
	}
	p.until("guruh jami", row("9400")+`.startsWith("350.5")`)
	if got := p.str(row("9410")); got != p.str(`[fmtDec("100.00"), "", fmtDec("100.00"), ""].join("|").replace(/,/g, ".")`) {
		t.Errorf("9410: %q", got)
	}
	if got := p.str(`document.querySelectorAll("main a.btn[href='#/turnover/Journal'], main a.btn[href='#/chart/Main']").length`); got != "2" {
		t.Errorf("batafsil sahifa va rejaga havolalar: %s", got)
	}

	// Sana: 5-sentabrda faqat birinçi xarajat bor.
	p.do(`state.ledgerAsOf.set("Journal", "2026-09-05T00:00:00Z"); render()`)
	p.until("sanadagi jami", row("9400")+`.startsWith("100") && !`+row("9420"))
	p.click("rejaga qaytiş", `document.querySelector('main a.btn[href="#/chart/Main"]')`)
	p.until("yana röyxat", `location.hash === "#/chart/Main" && document.querySelectorAll("main table").length === 1 && !document.querySelector("main input")`)
}
