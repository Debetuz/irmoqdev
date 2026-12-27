package uitest

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// 6.5 № 9: köp qator qöyilganda har tovar nomi uçun alohida sörov ketmaydi - nomlar bölaklab (150 tadan) olinadi.
func TestUI_PasteManyRowsFewRequests(t *testing.T) {
	a := startApp(t)
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	const n = 200
	var tsv strings.Builder
	tsv.WriteString("item\tquantity\tprice\n")
	for i := range n {
		title := fmt.Sprintf("Tovar %03d", i)
		a.create("/catalogs/Items", map[string]any{"title": title, "unit": unit, "price": "100.00"})
		fmt.Fprintf(&tsv, "%s\t%d\t100\n", title, i+1)
	}
	p := newPage(t, a.url)
	p.open("/#/document/Sale/new")
	p.until("forma", secCell("Sale", 0, "quantity"))
	p.do(`(() => { window.reqs = {}; const real = window.fetch; window.fetch = (u, o) => {
	  const k = new URL(u, location.href).pathname.replace(/[0-9a-f]{8}-[0-9a-f-]{27}/g, "{id}"); reqs[k] = (reqs[k] || 0) + 1; return real(u, o); }; })()`)
	p.do(`(() => { const dt = new DataTransfer(); dt.setData("text/plain", ` + js(tsv.String()) + `);
	  ` + secCell("Sale", 0, "quantity") + `.dispatchEvent(new ClipboardEvent("paste", { clipboardData: dt, bubbles: true, cancelable: true })); })()`)
	// Har qatorda öz tovari körinadi (nomlar aralaşib ketmagan).
	p.until("qatorlar va nomlar", fmt.Sprintf(`(() => { const r = [...document.querySelectorAll("main .grid.edit tbody tr")];
	  return r.length === %d && r.every((e, i) => e.querySelector("input.ref-text").value.startsWith("Tovar " + String(i).padStart(3, "0"))); })()`, n))
	var reqs map[string]int
	if err := json.Unmarshal([]byte(p.str(`JSON.stringify(reqs)`)), &reqs); err != nil {
		t.Fatal(err)
	}
	if one, list := reqs["/api/v1/catalogs/Items/{id}"], reqs["/api/v1/catalogs/Items"]; one > 0 || list > 2 {
		t.Errorf("tovar nomlari uçun sörovlar: bittalab %d, bölaklab %d (kutilgan 0 va 2): %v", one, list, reqs)
	}
}

// Qöyilgan qatorlar serverda tayyorlanayotganda «Saqlaş» bosilsa, saqlaş ularni kutadi; qöyiş yiqilsa - saqlanmaydi.
func TestUI_SaveWaitsForPaste(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	id := a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "100"}}}})
	rows := func() int {
		t.Helper()
		var d struct {
			Sections map[string][]any `json:"sections"`
		}
		a.call("GET", "/documents/Sale/"+id, nil, &d)
		return len(d.Sections["rows"])
	}
	p := newPage(t, a.url)
	p.open("/#/document/Sale/" + id)
	p.until("forma", secCell("Sale", 0, "quantity"))
	// Qöyiş javobi keçikadi; window.pasteFail bölsa - tarmoq uziladi.
	p.do(`(() => { const real = window.fetch; window.pasteSent = 0; window.saves = 0; window.fetch = async (u, o) => {
	  if (o && o.method === "PUT") saves++;
	  if (String(u).includes("/import-rows")) { pasteSent++; await new Promise((r) => setTimeout(r, 700)); if (window.pasteFail) throw new TypeError("uzildi"); }
	  return real(u, o); }; })()`)
	paste := func(n string) {
		t.Helper()
		p.do(`(() => { const dt = new DataTransfer(); dt.setData("text/plain", "item\tquantity\tprice\nOlma\t2\t100\nOlma\t3\t100\n");
		  ` + secCell("Sale", 0, "quantity") + `.dispatchEvent(new ClipboardEvent("paste", { clipboardData: dt, bubbles: true, cancelable: true })); })()`)
		p.until("qöyiş ketdi", `pasteSent === `+n)
	}
	paste("1")
	// Eski formada ham 3 qator bor: belgi qöyilmasa, test forma yangilanişidan oldin davom etib ketardi (yuklangan kompyuterda yiqilardi).
	p.do(`document.querySelector("main .grid.edit").dataset.old = "1"`)
	p.click("saqlaş", cmd("save"))
	p.toast("common.saved")
	if got := rows(); got != 3 {
		t.Errorf("saqlangan qatorlar: %d, kutilgan 3", got)
	}

	p.until("forma qayta oçildi", `!document.querySelector("main .grid.edit[data-old]") && document.querySelectorAll("main .grid.edit tbody tr").length === 3`)
	p.do(`(() => { window.pasteFail = true; window.saves = 0; })()`)
	paste("2")
	p.click("saqlaş", cmd("save"))
	p.until("xato körindi", `!!document.querySelector("main .alert.err")`)
	p.until("tugma qaytdi", `!`+cmd("save")+`.disabled`)
	if got := p.str(`saves`); got != "0" {
		t.Errorf("qöyiş yiqilgan, hujjat %s marta saqlandi", got)
	}
}
