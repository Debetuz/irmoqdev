package uitest

import (
	"strconv"
	"testing"
)

// O179: tor ekranda hujjatning maydonlari va röyxatning qatorlari birinçi ekranda boşlanadi.
func TestUI_NarrowContentFirst(t *testing.T) {
	a, r := savdoApp(t)
	id := a.posted("Sale", map[string]any{"customer": r.customer, "warehouse": r.warehouse, "date": "2026-01-03T09:00:00Z"},
		[]any{map[string]any{"item": r.item, "quantity": "2", "price": "25000.00", "amount": "50000.00"}})
	p := savdoPage(t, a)
	for _, c := range []struct {
		name       string
		w, h       int
		list, form int // birinçi qator va birinçi maydon şundan yuqorida
	}{{"phone", 390, 844, 620, 620}, {"narrow", 1024, 700, 400, 420}} {
		p.size(c.w, c.h)
		p.open("/#/document/Sale")
		p.until("röyxat", `document.querySelector("main .doc-list .grid tbody tr")`)
		p.screenshot(c.name + "-list")
		top := func(el string) string { return `Math.round(` + el + `.getBoundingClientRect().top + scrollY)` }
		if y := p.str(`String(` + top(`document.querySelector("main .doc-list .grid tbody tr")`) + `)`); !below(y, c.list) {
			t.Errorf("%s: röyxatning birinçi qatori %s px da", c.name, y)
		}
		if c.name == "phone" {
			date := `document.querySelector("main .list-filter input[type=date]").getClientRects().length`
			if got := p.str(`String(` + date + `)`); got != "0" {
				t.Errorf("otbor maydonlari yiğilmagan")
			}
			p.click("otbor", `document.querySelector("main .filter-fold")`)
			p.until("otbor oçildi", date+` > 0`)
		}
		p.open("/#/document/Sale/" + id)
		p.until("hujjat", `document.querySelector("main .doc-aside .doc-aside-hist")`)
		p.do(`new Promise((r) => setTimeout(r, 300))`)
		p.screenshot(c.name + "-form")
		if y := p.str(`String(` + top(`[...document.querySelectorAll("main .doc-main :is(input, select, textarea)")].find((e) => e.getClientRects().length)`) + `)`); !below(y, c.form) {
			t.Errorf("%s: birinçi maydon %s px da", c.name, y)
		}
		// Qolgan amallar va tarix yöqolmagan: "Yana" oçadi.
		shown := func(cmd string) string {
			return `String(document.querySelector('main .doc-aside [data-cmd="` + cmd + `"]').getClientRects().length > 0)`
		}
		if got := p.str(shown("post") + ` + ` + shown("save") + ` + ` + shown("unpost")); got != "truetruefalse" {
			t.Errorf("%s: yiğilgan panelda amallar: %s", c.name, got)
		}
		p.click("yana", `document.querySelector("main .doc-aside-fold")`)
		p.until("hamma amal", shown("unpost")+` === "true" && document.querySelector("main .doc-aside-hist").getClientRects().length > 0`)
	}
}

func below(y string, limit int) bool {
	n, err := strconv.Atoi(y)
	return err == nil && n <= limit
}
