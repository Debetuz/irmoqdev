package uitest

import "testing"

// Tanlov röyxati yopilgandan keyin kelgan qidiruv javobi uni qayta oçmaydi: aks holda röyxat pastdagi maydonni tösib qolardi.
func TestUI_RefListLateAnswer(t *testing.T) {
	a := errApp(t)
	a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	p := newPage(t, a.url)
	p.open("/#/document/CashOut/new")
	page := `[...document.querySelectorAll("main .form-page")][1]`
	input := page + `.querySelector(".ref-field .ref-text")`
	list := page + `.querySelector(".ref-field .ref-list")`
	sum := page + `.querySelectorAll("input:not([type=hidden])")[1]`
	item := byText(".ref-item", js("Asosiy bank hisobi"))
	closed := func(what string) {
		t.Helper()
		p.do(`gates.splice(0).forEach((go) => go())`)
		p.settle()
		if p.str(`String(`+list+`.hidden)`) != "true" {
			t.Errorf("%s: keçikkan javob yopilgan röyxatni qayta oçdi", what)
			p.do(input + `.focus()`)
			p.key("Escape", 27)
		}
	}
	p.until("forma", cell(0, 0))
	p.click("ikkinçi vkladka", `document.querySelectorAll("main .form-tab")[1]`)
	p.hold("/catalogs/MoneyPlaces?")

	// Fokusdan darhol keyingi maydonga ötiş.
	p.click("kassa", input)
	p.until("birinçi sörov", `gates.length === 1`)
	p.tab()
	p.until("fokus ketdi", `document.activeElement !== `+input)
	closed("Tab")

	// Röyxat oçiq, yozilgan matn qidirilayotganda qator tanlanadi.
	p.click("kassa", input)
	p.until("sörov", `gates.length === 1`)
	p.do(`gates.splice(0).forEach((go) => go())`)
	p.until("röyxat oçildi", `!`+list+`.hidden`)
	p.typed("Aso")
	p.until("qidiruv yuborildi", `gates.length > 0`)
	p.click("qator", item)
	p.until("tanlandi", input+`.value === "Asosiy bank hisobi"`)
	closed("tanlaş")

	// Keyingi maydon bosiladi, röyxat esa kerak bölganda yana oçiladi.
	p.fill("summa", sum, "100")
	p.click("kassa", input)
	p.until("yana sörov", `gates.length === 1`)
	p.do(`gates.splice(0).forEach((go) => go())`)
	p.until("yana oçildi", `!`+list+`.hidden && !!`+item)
}
