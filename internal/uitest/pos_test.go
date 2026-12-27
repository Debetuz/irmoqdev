package uitest

import "testing"

// posApp - Savdo kassasi: fiskal çiqimi sinov rejimidagi kassa, ikki tovar (IKPU bilan) va çakana xaridor.
func posApp(t *testing.T) (*app, *page) {
	t.Helper()
	a, r := savdoApp(t)
	a.create("/catalogs/PosTerminals", map[string]any{"title": "Kassa-1", "warehouse": r.warehouse, "provider": "test"})
	var c struct {
		Version int `json:"version"`
	}
	a.call("GET", "/constants", nil, &c)
	a.call("PUT", "/constants", map[string]any{"values": map[string]any{"retail_customer": r.customer}, "version": c.Version}, nil)
	for _, id := range []string{r.item, r.item2} {
		var it map[string]any
		a.call("GET", "/catalogs/Items/"+id, nil, &it)
		it["ikpu"], it["package_code"] = "00702001001000001", "1234567"
		for _, k := range []string{"id", "created_at", "updated_at", "deleted", "is_deleted"} {
			delete(it, k)
		}
		a.call("PUT", "/catalogs/Items/"+id, it, nil)
	}
	p := savdoPage(t, a)
	p.open("/#/pos/PosReceipt")
	p.until("kassir ekrani", `!!document.querySelector(".pos-search")`)
	return a, p
}

const (
	posTerminal = `document.querySelector(".pos-head input.ref-text")`
	posSearch   = `document.querySelector(".pos-search")`
	posPay      = `document.querySelector(".pos-pay")`
	posDialog   = `document.querySelector(".pos-pay-dialog")`
)

func posQty(row string) string { return `document.querySelectorAll(".pos-qty")[` + row + `]` }

func (p *page) posAdd(title, rows string) {
	p.t.Helper()
	p.fill("qidiruv", posSearch, title)
	p.key("Enter", 13)
	p.until(title+" qöşildi", `document.querySelectorAll(".pos-table tbody tr").length === `+rows)
}

func (p *page) posTotal(want string) {
	p.t.Helper()
	p.until("jami "+want, `decNorm(normNum(document.querySelector(".pos-total-sum").textContent)) === `+js(want))
}

// D-L25: tanlanmagan «Касса» tölovdan keyin, server rad etganda aytilardi. Endi tölov oynasi oçilmaydi, maydon belgilanadi.
func TestUI_PosRequiredBeforePay(t *testing.T) {
	a, p := posApp(t)
	p.posAdd("Olma", "1")
	p.posTotal("25000")
	need := `t("errmsg.required", { label: lbl(metaOf("documents", "PosReceipt").header.find((f) => f.name === "terminal")) })`
	for _, how := range []string{"tugma", "F2"} {
		p.do(`document.querySelector(".pos-status").replaceChildren()`)
		if how == "F2" {
			p.key("F2", 113)
		} else {
			p.click("tölov", posPay)
		}
		p.until(how+": kassa söraldi", `document.querySelector(".pos-status").textContent.includes(`+need+`) && document.activeElement === `+posTerminal+` && !!document.querySelector(".pos-head .field-err")`)
		if p.str(`!`+posDialog) != "true" {
			t.Errorf("%s: kassa tanlanmagan, tölov oynasi oçildi", how)
		}
	}
	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.click("tölov", posPay)
	p.until("tölov oynasi", `!!`+posDialog)
	p.click("tasdiq", byText(".pos-pay-dialog button", `t("pos.confirm_pay")`))
	p.until("çek ötdi", `document.querySelector(".pos-status .alert.ok")?.textContent.includes(t("pos.done"))`)
	var docs []map[string]any
	a.call("GET", "/documents/PosReceipt", nil, &docs)
	if len(docs) != 1 || docs[0]["posted"] != true {
		t.Errorf("bitta ötkazilgan çek kutilgan: %v", docs)
	}
}

// 6.5 № 1: miqdor katagiga siçqonça bilan kiriladi. Avval qator bosilganda jadval qayta çizilib, katak fokusni yöqotardi.
func TestUI_PosQuantityByMouse(t *testing.T) {
	a, p := posApp(t)
	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.posAdd("Olma", "1")
	p.posAdd("Nok", "2")
	p.posTotal("32000")
	p.click("miqdor", posQty("0"))
	p.until("katak fokusda, qator tanlandi", `document.activeElement === `+posQty("0")+` && document.querySelectorAll(".pos-table tbody tr")[0].classList.contains("sel")`)
	p.typed("3")
	p.click("boşqa qator miqdori", posQty("1"))
	p.until("ikkinçi katak fokusda", `document.activeElement === `+posQty("1"))
	p.posTotal("82000")
	p.until("hisobdan keyin ham fokusda", `document.activeElement === `+posQty("1"))
	p.typed("2")
	p.key("Enter", 13)
	p.until("Enter - qidiruvga", `document.activeElement === `+posSearch)
	p.posTotal("89000")

	// Notöğri miqdor: avvalgisi qaytadi.
	p.click("miqdor", posQty("1"))
	p.typed("0")
	p.key("Enter", 13)
	p.until("rad", `document.querySelector(".pos-status").textContent.includes(t("pos.bad_qty")) && normNum(`+posQty("1")+`.value) === "2"`)

	// Miqdor yozilib darhol tölov bosilsa (sekin tarmoq), oyna yangi jami bilan oçiladi.
	p.do(`(() => { const real = window.fetch; window.fetch = async (u, o) => { if (String(u).includes("/compute")) await new Promise((r) => setTimeout(r, 400)); return real(u, o); }; })()`)
	p.click("miqdor", posQty("0"))
	p.typed("4")
	p.key("F2", 113)
	p.until("tölov oynasi yangi summa bilan", `decNorm(normNum(document.querySelector(".pos-pay-in")?.value)) === "114000" && !document.querySelector(".pos-status .alert")`)
	p.click("tasdiq", byText(".pos-pay-dialog button", `t("pos.confirm_pay")`))
	p.until("çek ötdi", `document.querySelector(".pos-status .alert.ok")?.textContent.includes(t("pos.done"))`)
	var docs []map[string]any
	a.call("GET", "/documents/PosReceipt", nil, &docs)
	if len(docs) != 1 || docs[0]["posted"] != true || docs[0]["cash"] != "114000.00" {
		t.Errorf("çek: %v", docs)
	}
}
