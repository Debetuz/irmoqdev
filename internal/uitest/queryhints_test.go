package uitest

import "testing"

// Konsol sonni yaxlitlamaydi: parametr yozilganidek ketadi, natijadagi katta butun son töliq körinadi.
func TestUI_QueryExactNumbers(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	p.open("/#/query")
	params := `document.querySelectorAll("main textarea")[1]`
	p.fill("sörov", `document.querySelector("main textarea")`, `SELECT r.n FROM &Rows(n int) AS r WHERE r.n = &N`)
	p.fill("parametr", params, `{"Rows": [{"n": 9007199254740993}], "N": 9007199254740993}`)
	p.click("bajariş", byText("main button", `t("query.run")`))
	p.until("aniq son", `document.querySelector("main tbody tr")?.textContent.replace(/\D/g, "") === "9007199254740993"`)
	p.fill("kasr", params, `{"Rows": [{"n": 1}], "N": 1.0000000000000001}`)
	p.expectError("400")
	p.click("bajariş", byText("main button", `t("query.run")`))
	p.until("kasr rad etildi", `document.querySelector("main").textContent.includes("1.0000000000000001")`)
}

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
