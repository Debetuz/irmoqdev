package uitest

import "testing"

// O103: sörov konsoli va konstruktor WHERE'dagi ölçov va resurs şartini tuşuntiradi, natija baribir çiqadi.
func TestUI_QueryHints(t *testing.T) {
	a := startApp(t)
	a.receipt(a.seed(), "2")
	p := newPage(t, a.url)
	p.open("/#/query")
	p.fill("sörov", `document.querySelector("main textarea")`, `SELECT b.item AS item FROM Register.Stock.Balance(NULL) AS b WHERE b.item IS NOT NULL`)
	p.click("bajariş", byText("main button", `t("query.run")`))
	p.until("eslatma va natija", `document.querySelector('[data-query-hint="vt_dimension"]')?.textContent.includes("Register.Stock.Balance") && document.querySelectorAll("main tbody tr").length === 1`)
	p.fill("töğri sörov", `document.querySelector("main textarea")`, `SELECT b.item AS item FROM Register.Stock.Balance(NULL, item IS NOT NULL) AS b`)
	p.click("bajariş", byText("main button", `t("query.run")`))
	p.until("eslatmasiz", `!document.querySelector("[data-query-hint]") && document.querySelectorAll("main tbody tr").length === 1`)
}
