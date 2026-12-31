package uitest

import "testing"

// O83: havola maydonida element tanlangaç yoki maydondan çiqilgaç kelgan qidiruv javobi röyxatni qayta oçmaydi (u keyingi
// maydonni yopib qolardi).
func TestUI_RefListLateAnswer(t *testing.T) {
	a := startApp(t)
	a.create("/catalogs/Units", map[string]any{"title": "dona"})
	p := newPage(t, a.url)
	p.open("/#/catalog/Items/new")
	unit := field("catalogs", "Items", "unit")
	item := byText(".ref-item", js("dona"))
	p.until("forma", `!!`+unit)
	// Birinçi sörov (fokusdagi töliq röyxat) darhol, keyingisi (yozilgan matn) keçikib javob beradi.
	slow := func() {
		p.do(`(() => { const real = window.realFetch || (window.realFetch = window.fetch); window.asked = 0; window.came = 0;
		  window.fetch = async (u, o) => {
		    if (!String(u).includes("/catalogs/Units") || ++asked === 1) return real(u, o);
		    await new Promise((r) => setTimeout(r, 1000));
		    const resp = await real(u, o);
		    setTimeout(() => { came++; }, 200); // javob sahifada qayta işlangaç
		    return resp;
		  }; })()`)
	}
	check := func(what string) {
		t.Helper()
		p.until(what+": keç javob keldi", `came > 0`)
		if p.str(`[...document.querySelectorAll(".ref-list")].some((e) => !e.hidden)`) != "false" {
			t.Errorf("%s: röyxat qayta oçildi", what)
		}
	}

	slow()
	p.click("birligi", unit)
	p.until("röyxat", `!!`+item)
	p.fill("birligi", unit, "dona")
	p.until("qidiruv ketdi", `asked === 2`)
	p.click("dona", item)
	p.until("tanlandi", `(`+unit+`).value === "dona"`)
	check("tanlangaç")

	p.do(`document.activeElement.blur()`)
	slow()
	p.click("birligi", unit)
	p.until("röyxat", `!!`+item)
	p.fill("birligi", unit, "don")
	p.until("qidiruv ketdi", `asked === 2`)
	p.do(`document.activeElement.blur()`)
	check("çiqilgaç")
	if got := p.str(`(` + unit + `).value`); got != "dona" {
		t.Errorf("oldingi tanlov qaytişi kerak: %q", got)
	}
}
