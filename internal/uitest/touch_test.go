package uitest

import (
	"context"
	"testing"
)

// touch - telefon: barmoq bilan işlaydigan ekran (`pointer: coarse`).
func (p *page) touch(w, h int) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	p.size(w, h)
	if err := p.b.call(ctx, p.session, "Emulation.setTouchEmulationEnabled", map[string]any{"enabled": true, "maxTouchPoints": 1}, nil); err != nil {
		p.t.Fatal(err)
	}
}

// Telefonda belgi tugmalari va belgilaş kataklari barmoqqa yetarli (O199): bosiladigan joyi kamida 40x40. Ilgari yorliqni yopiş
// belgisi 22x22, katak 13x13 edi - yonidagisi bosilib ketardi.
func TestUI_TouchTargets(t *testing.T) {
	a, r := savdoApp(t)
	id := a.posted("Sale", map[string]any{"customer": r.customer, "warehouse": r.warehouse, "date": "2026-01-03T09:00:00Z"},
		[]any{map[string]any{"item": r.item, "quantity": "2", "price": "25000.00", "amount": "50000.00"}})
	p := savdoPage(t, a)
	p.touch(390, 844)
	// Katak atrofidagi joy ham unga tegişli bölişi mumkin (yorliq yoki ::before), şuning uçun ölçami emas, bosilgan nuqtasi tekşiriladi.
	small := `[...document.querySelectorAll("main :is(input[type=checkbox], input[type=radio], .icon-btn, .row-act-btn, .btn), #ptabs .ptab-x")].map((e) => {
	  e.scrollIntoView({ block: "center", inline: "center" });
	  const r = e.getBoundingClientRect(); if (!r.width || e.disabled || !e.checkVisibility()) return "";
	  const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
	  const ok = (x, y) => { const hit = document.elementFromPoint(x, y); return hit && (hit === e || e.contains(hit) || (e.labels && [...e.labels].some((l) => l.contains(hit)))); };
	  const bad = [[-19, 0], [19, 0], [0, -19], [0, 19]].filter(([x, y]) => cx + x > 0 && cx + x < innerWidth && !ok(cx + x, cy + y));
	  return bad.length ? e.tagName + "." + e.className + (e.type || "") + " " + Math.round(r.width) + "x" + Math.round(r.height) + " @" + bad.join(";") + " -> " + bad.map(([x, y]) => { const q = document.elementFromPoint(cx + x, cy + y); return q && q.tagName + "." + q.className; }).join(";") : "";
	}).filter(Boolean).join("\n")`
	for _, s := range []struct{ name, path, ready string }{
		{"list", "/#/document/Sale", `document.querySelector("main .doc-list .grid tbody tr")`},
		{"form", "/#/document/Sale/" + id, `document.querySelector("main .doc-form")`},
		{"catalog", "/#/catalog/Counterparties/new", `document.querySelector("main form")`},
	} {
		p.open(s.path)
		p.until(s.name, s.ready)
		p.do(`new Promise((r) => setTimeout(r, 300))`)
		p.screenshot("touch-" + s.name)
		if bad := p.str(small); bad != "" {
			t.Errorf("%s: kiçik bosiladigan joylar:\n%s", s.name, bad)
		}
	}
}
