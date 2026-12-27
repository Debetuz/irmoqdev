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
