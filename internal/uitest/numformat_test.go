package uitest

import (
	"fmt"
	"strings"
	"testing"
)

// Son maydoni har formatda özi körsatgan matnni öşa son qilib öqişi kerak (O41): minglar vergul bilan ajratilganda
// "50,000" 50 bölib saqlanardi.
func TestUI_NumberFormats(t *testing.T) {
	const out = "documents/cashout.yaml" // summa va jadval bitta sahifada tursin
	text := errSchema[out]
	from, to := strings.Index(text, "form:\n"), strings.Index(text, "post_registers:")
	a := errAppWith(t, map[string]string{out: text[:from] + text[to:]})
	p := newPage(t, a.url)
	p.open("/")
	p.until("yuklandi", "state.meta")
	bad := p.str(`(() => {
	  const out = [], keep = uiPrefs.number, box = document.createElement("div");
	  document.querySelector("main").append(box);
	  const same = (a, b) => decNorm(a) === decNorm(b);
	  for (const [group, decimal] of [["comma", "dot"], ["dot", "comma"], ["space", "comma"], ["space", "dot"], ["apostrophe", "dot"], ["none", "comma"], ["none", "dot"]])
	    for (const zeros of ["hide", "show"]) {
	      uiPrefs.number = { group, decimal, zeros };
	      for (const scale of [0, 2, 3])
	        for (const raw of ["0", "5", "900", "1000", "-1000", "12340", "50000", "999999", "1000000", "1234567890", "0.5", "1.25", "1.234", "12.345", "999.999", "1000.10", "1234.567", "-1234567.891"]) {
	          if ((raw.split(".")[1] || "").length > scale) continue;
	          const f = { name: "x", type: "decimal", scale }, tag = [group, decimal, zeros, scale, raw].join(" ");
	          const inp = input(f, raw);
	          box.replaceChildren(inp.el);
	          const check = (step) => {
	            let got;
	            try { got = inp.get(); } catch (err) { got = err.message; }
	            if (!same(got, raw)) out.push(tag + ", " + step + ": \"" + inp.el.value + "\" -> " + got);
	          };
	          check("oçildi");
	          inp.el.focus(); check("katakka kirildi");
	          inp.el.blur(); check("katakdan çiqildi");
	          setInputValue(f, inp, "0"); setInputValue(f, inp, raw); check("server yangiladi");
	          inp.el.focus(); setInputValue(f, inp, "0"); setInputValue(f, inp, raw); check("server fokusdagi katakni yangiladi");
	          inp.el.blur(); check("yana çiqildi");
	          inp.el.focus(); inp.el.value = fmtDec(raw); check("formatlangan matn qöyildi");
	          inp.el.blur(); check("qöyilgandan keyin çiqildi");
	          if (!sameRaw(f, raw, raw.includes(".") ? raw + "0" : raw + ".00")) out.push(tag + ": sameRaw");
	          if (!condsMet([{ field: "x", op: "equals", values: [raw] }], { x: raw }, [f])) out.push(tag + ": condsMet");
	        }
	    }
	  // Ajratgiçdan keyin uç raqam bölmasa, u avvalgidek kasr belgisi.
	  uiPrefs.number = { group: "comma", decimal: "dot", zeros: "hide" };
	  for (const [text, want] of [["12,5", "12.5"], ["0,500", "0.5"], ["1,25", "1.25"], ["1,000", "1000"], ["12,500", "12500"], ["1,234.5", "1234.5"], ["1234,567", "1234.567"]])
	    if (!same(normNum(text), want)) out.push("yozildi \"" + text + "\" -> " + normNum(text) + ", kutilgan " + want);
	  uiPrefs.number = keep;
	  box.remove();
	  return out.length ? out.length + " ta: \n" + out.slice(0, 40).join("\n") : "";
	})()`)
	if bad != "" {
		t.Errorf("körsatilgan son boşqa öqildi, %s", bad)
	}

	r := a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	for _, c := range []struct {
		name, lang    string
		format        map[string]any
		amount, qty   string // formada
		typed, stored string // qölda yozilgani
	}{
		{"inglizça", "en", map[string]any{}, "50,000", "12,500", "75,000", "75000.00"},
		{"nuqta va vergul", "uz-Cyrl", map[string]any{"group": "dot", "decimal": "comma"}, "50.000", "12.500", "75.000", "75000.00"},
		{"özbekça", "uz-Cyrl", map[string]any{}, "50 000", "12 500", "75 000", "75000.00"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPage(t, a.url)
			p.open("/")
			a.call("PUT", "/settings/shared/ui/number", c.format, nil)
			id := a.create("/documents/CashOut", map[string]any{"header": map[string]any{"place": bank, "amount": "50000", "date": "2026-03-01T09:00:00Z"},
				"sections": map[string]any{"goods": []any{map[string]any{"item": r.item, "quantity": "12500"}, map[string]any{"item": r.item, "quantity": "1.234"}}}})
			p.do(fmt.Sprintf(`localStorage.setItem("irmoq_lang", %s)`, js(c.lang)))
			read := func() (string, []string) {
				t.Helper()
				var doc struct {
					Header   map[string]any
					Sections map[string][]map[string]any
				}
				a.call("GET", "/documents/CashOut/"+id, nil, &doc)
				var q []string
				for _, x := range doc.Sections["goods"] {
					q = append(q, fmt.Sprint(x["quantity"]))
				}
				return fmt.Sprint(doc.Header["amount"]), q
			}
			amount := `[...document.querySelectorAll("main input.num")].find((e) => !e.closest("table") && e.dataset.scale === "2")`
			qty := func(n int) string {
				return fmt.Sprintf(`[...document.querySelectorAll('main table input.num')].filter((e) => e.dataset.scale === "3")[%d]`, n)
			}
			open := func() {
				t.Helper()
				p.open("/#/document/CashOut/" + id)
				p.until("forma", fmt.Sprintf(`i18n.lang === %s && state.meta && %s && %s && %s`, js(c.lang), cmd("save"), amount, qty(1)))
			}
			save := func() {
				t.Helper()
				p.do(`window.savedBefore = document.querySelector("main")?.firstElementChild`)
				p.click("saqlaş", cmd("save"))
				p.until("saqlandi", `document.querySelector("main")?.firstElementChild !== window.savedBefore && `+cmd("save"))
			}
			open()
			if got := strings.ReplaceAll(p.str(amount+".value"), "\u00a0", " "); got != c.amount {
				t.Errorf("summa %q, kutilgan %q", got, c.amount)
			}
			if got := strings.ReplaceAll(p.str(qty(0)+".value"), "\u00a0", " "); got != c.qty {
				t.Errorf("miqdor %q, kutilgan %q", got, c.qty)
			}
			p.do(`(() => { const e = document.querySelector("main input[type=datetime-local]"); e.value = "2026-03-02T09:00"; e.dispatchEvent(new Event("input", { bubbles: true })); e.dispatchEvent(new Event("change", { bubbles: true })); })()`)
			save()
			if sum, q := read(); sum != "50000.00" || strings.Join(q, " ") != "12500.000 1.234" {
				t.Errorf("faqat sana özgartirildi, bazada summa %s, miqdorlar %v", sum, q)
			}
			open()
			p.fill("summa", amount, c.typed)
			save()
			if sum, _ := read(); sum != c.stored {
				t.Errorf("%q yozildi, bazada %s, kutilgan %s", c.typed, sum, c.stored)
			}
		})
	}
}
