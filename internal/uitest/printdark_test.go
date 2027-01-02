package uitest

import (
	"context"
	"testing"
)

// O177: qorong'i mavzuda ham bosma şakl va qog'ozga çiqariladigan sahifa yorug' ranglarda - matn foni bilan farq qiladi.
func TestUI_PrintInDarkTheme(t *testing.T) {
	a, r := savdoApp(t)
	sale := a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.customer, "warehouse": r.warehouse, "date": "2026-01-03T09:00:00Z"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "2", "price": "25000.00", "amount": "50000.00"}}}})
	p := savdoPage(t, a)
	p.open("/#/")
	p.until("metadata", `(() => { try { return metaOf("documents", "Sale"); } catch { return null; } })()`)
	p.do(`document.documentElement.setAttribute("data-theme", "dark")`)
	// Matn va uning haqiqiy foni (şaffof bölsa - ota elementniki) orasidagi yorug'lik farqi past bölgan kataklar.
	p.do(`window.dimCells = (sel) => {
	  const c2d = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
	  const rgba = (c) => { c2d.clearRect(0, 0, 1, 1); c2d.fillStyle = c; c2d.fillRect(0, 0, 1, 1); return [...c2d.getImageData(0, 0, 1, 1).data]; };
	  const lum = (c) => { const [r, g, b] = rgba(c).map((x) => { x /= 255; return x <= .04045 ? x / 12.92 : ((x + .055) / 1.055) ** 2.4; }); return .2126 * r + .7152 * g + .0722 * b; };
	  const back = (e) => { for (; e; e = e.parentElement) { const c = getComputedStyle(e).backgroundColor; if (rgba(c)[3] > 200) return c; } return "#fff"; };
	  return [...document.querySelectorAll(sel)].filter((e) => e.textContent.trim() && e.getClientRects().length).filter((e) => {
	    const a = lum(getComputedStyle(e).color), b = lum(back(e)); return (Math.max(a, b) + .05) / (Math.min(a, b) + .05) < 4.5;
	  }).map((e) => e.tagName + " " + e.textContent.trim().slice(0, 20) + " " + getComputedStyle(e).color + "/" + back(e));
	}`)
	pf := p.str(`metaOf("documents", "Sale").print_forms.find((f) => !f.layout && !f.html)?.name || ""`)
	if pf == "" {
		t.Fatal("maketsiz bosma şakl topilmadi")
	}
	p.do(`location.hash = "#/print/Sale/` + sale + `/` + pf + `"`)
	p.until("bosma şakl", `document.querySelector("main .print-page .print-table tbody tr")`)
	p.screenshot("form")
	if got := p.str(`dimCells("main .print-page :is(h1, h3, th, td, p)").join("; ")`); got != "" {
		t.Errorf("bosma şaklda öqilmaydi: %s", got)
	}

	p.do(`location.hash = "#/report/StockByItem"`)
	p.until("hisobot", `document.querySelector("main .grid tbody td")`)
	if err := p.b.call(context.Background(), p.session, "Emulation.setEmulatedMedia", map[string]any{"media": "print"}, nil); err != nil {
		t.Fatal(err)
	}
	p.screenshot("report")
	// Qog'ozda fon odatda çiqmaydi: matn oq qog'ozda öqilişi kerak.
	if got := p.str(`(() => { const s = document.createElement("style"); s.textContent = "main * { background: none !important }"; document.head.append(s);
	  document.body.style.background = "#fff"; document.documentElement.style.background = "#fff";
	  return dimCells("main :is(h1, h2, th, td)").join("; "); })()`); got != "" {
		t.Errorf("hisobot qog'ozda öqilmaydi: %s", got)
	}
}
