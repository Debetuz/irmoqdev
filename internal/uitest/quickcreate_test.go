package uitest

import "testing"

// Tez yaratiş oynasi (O192): Tab orqadagi sahifaga çiqib ketmaydi, Escape yozilganini sörovsiz yöqotmaydi va oçiq röyxatni yopganda
// oynaning özini yopmaydi; yopilgaç fokus hujjatdagi maydonga qaytadi.
func TestUI_QuickCreateKeyboard(t *testing.T) {
	a := reqApp(t)
	p := newPage(t, a.url)
	dlg := `document.querySelector(".quick-create")`
	title := dlg + `?.querySelector("input[type=text]")`
	p.open("/#/document/ReqDoc/new")
	p.quickCreate()
	if got := p.str(`((d) => [d.getAttribute("role"), d.getAttribute("aria-modal"), d.getAttribute("aria-label")].join("|"))(` + dlg + `)`); got != "dialog|true|"+p.str(`t("ref.create", { name: lbl(metaOf("catalogs", "ReqCat")) })`) {
		t.Errorf("oyna belgisi: %q", got)
	}
	p.until("fokus birinçi maydonda", `document.activeElement === `+title)
	n := 0
	if err := p.eval(`[...`+dlg+`.querySelectorAll("input,select,textarea,button")].filter((e) => !e.disabled && e.offsetParent).length`, &n); err != nil || n < 5 {
		t.Fatal(n, err)
	}
	seen := map[string]bool{}
	for i := 0; i < n+1; i++ {
		p.key("Tab", 9)
		seen[p.str(`((e) => e.tagName + (e.type || "") + [...`+dlg+`.querySelectorAll("*")].indexOf(e))(document.activeElement)`)] = true
		if p.str(`String(`+dlg+`.contains(document.activeElement))`) != "true" {
			t.Fatalf("Tab %d-marta bosilganda fokus oynadan çiqdi", i+1)
		}
	}
	p.key("Tab", 9, 8) // Shift+Tab
	if p.str(`String(`+dlg+`.contains(document.activeElement))`) != "true" {
		t.Fatal("Shift+Tab da fokus oynadan çiqdi")
	}
	if !seen[p.str(`((e) => e.tagName + e.type + [...`+dlg+`.querySelectorAll("*")].indexOf(e))(`+dlg+`.querySelector("[type=submit]"))`)] {
		t.Errorf("Tab saqlaş tugmasigaça yetmadi: %v", seen)
	}
	// Oçiq havola röyxatida Escape faqat röyxatni yopadi.
	p.click("havola maydoni", dlg+`.querySelector(".ref-text")`)
	p.until("röyxat oçildi", dlg+`.querySelector(".ref-list:not([hidden])")`)
	p.key("Escape", 27)
	p.until("röyxat yopildi, oyna qoldi", dlg+` && !`+dlg+`.querySelector(".ref-list:not([hidden])")`)
	// Heç narsa yozilmagan: Escape darhol yopadi.
	p.key("Escape", 27)
	p.until("yopildi", `!`+dlg)
	p.until("fokus sahifada", `document.activeElement.closest("main")`)

	// Yozilgan: avval söraladi.
	p.quickCreate()
	p.fill("nomi", title, "Yangi")
	p.do(`(window.__asked = [], window.confirm = (m) => { __asked.push(m); return __asked.length > 1; })`)
	p.key("Escape", 27)
	p.until("söraldi, yöq deyildi", `__asked.length === 1 && `+dlg+` && `+title+`.value === "Yangi"`)
	p.key("Escape", 27)
	p.until("ikkinçi marta ha", `__asked.length === 2 && !`+dlg)
}
