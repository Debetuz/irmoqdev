package uitest

import "testing"

// «Qayta hisoblaş» tugmasi rad etilsa, sabab ekranda körinadi (O40): avval xato sahifaga ulanmagan elementga yozilardi.
func TestUI_RecalcLockedPeriod(t *testing.T) {
	a := startApp(t)
	emp := a.create("/catalogs/Employees", map[string]any{"title": "Ali"})
	for _, x := range [][4]string{{"Salary", "2026-10-01", "2026-10-31", "5000000"}, {"SickLeave", "2026-10-10", "2026-10-15", "600000"}} {
		a.posted("Accrual", map[string]any{"employee": emp, "calc_type": x[0], "date_from": x[1] + "T00:00:00Z", "date_to": x[2] + "T00:00:00Z",
			"amount": x[3], "date": "2026-11-01T09:00:00Z"}, nil)
	}
	p := newPage(t, a.url)
	p.expectError("409")
	p.open("/")
	p.do(`localStorage.setItem("irmoq_lang", "uz-Cyrl")`)
	p.open("/#/calcreg/Payroll")
	btn := byText("main button", `t("calc.recalc")`)
	a.call("PUT", "/settings/lock-date", map[string]any{"date": "2099-12-31"}, nil) // tugma joriy kunga yozadi
	p.click("qayta hisoblaş", btn)
	p.until("sabab", `document.querySelector("main .alert.err")?.textContent.includes(t("errmsg.period_locked_entry", { lock: wallDate("2099-12-31"), date: wallDate(new Date().toISOString().slice(0, 10)) }))`)
	p.screenshot("locked")
	a.call("PUT", "/settings/lock-date", map[string]any{"date": ""}, nil)
	p.click("qayta hisoblaş", btn)
	p.until("yozildi", `document.getElementById("toast").textContent === t("calc.recalc_done", { n: 1, m: 0 }) && !document.querySelector("main .alert.err")`)
}
