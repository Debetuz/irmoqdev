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

// Yaratilgan element nomi fokus qaytgan maydonda darrov körinadi; boşqa sahifaga ötiş (brauzerdagi «orqaga» ham) yozilganini
// sörovsiz yöqotmaydi, yöq deyilsa oyna joyida qoladi.
func TestUI_QuickCreateResult(t *testing.T) {
	a := reqApp(t)
	old := a.create("/catalogs/ReqCat", map[string]any{"title": "Eski", "unit": "kg", "vip": false})
	p := newPage(t, a.url)
	dlg := `document.querySelector(".quick-create")`
	title := dlg + `?.querySelector("input[type=text]")`
	cat := `document.querySelector("main .ref-text")`
	p.open("/#/document/ReqDoc/new")
	p.pickRef("avvalgi element", cat, "Eski")
	p.quickCreate()
	p.fill("nomi", title, "Yangi")
	p.fill("birlik", dlg+`.querySelectorAll("input[type=text]")[1]`, "dona")
	p.click("saqlaş", dlg+`.querySelector("[type=submit]")`)
	p.until("yangi nom maydonda", `!`+dlg+` && `+cat+`.value === "Yangi"`)
	if id := p.str(`document.querySelector("main .ref-text").closest("form, main").querySelector("input[type=hidden]").value`); id == "" || id == old {
		t.Errorf("tanlangan element: %q", id)
	}

	p.discard()
	p.open("/#/document/ReqDoc/new")
	p.quickCreate()
	p.fill("nomi", title, "Uçinçi")
	p.confirms(false)
	p.do(`location.hash = "#/catalog/ReqCat"`)
	p.until("yöq deyildi: oyna qoldi", `asked.length === 1 && location.hash === "#/document/ReqDoc/new" && `+title+`.value === "Uçinçi"`)
	p.confirmed("form.unsaved")
	p.confirms(true)
	p.do(`location.hash = "#/catalog/ReqCat"`)
	p.until("ha deyildi: oyna yopildi", `asked.length === 1 && !`+dlg+` && document.querySelector("main .grid")`)
	p.open("/#/document/ReqDoc/new")
	p.quickCreate()
	p.confirms(false)
	p.do(`location.hash = "#/catalog/ReqCat"`)
	p.until("heç narsa yozilmagan: söralmaydi", `asked.length === 0 && !`+dlg+` && document.querySelector("main .grid")`)
}

// Havola maydonining röyxati oçiq payt Tab keyingi maydonga ötadi. Ilgari fokus röyxat içidagi havolaga tuşar, röyxat esa şu
// zahoti yopilib, fokus yöqolardi: Tab ikki marta bosilardi.
func TestUI_RefListTab(t *testing.T) {
	a := reqApp(t)
	a.create("/catalogs/ReqCat", map[string]any{"title": "Bor", "unit": "kg", "vip": false})
	p := newPage(t, a.url)
	p.open("/#/document/ReqDoc/new")
	p.click("havola maydoni", field("documents", "ReqDoc", "cat"))
	p.until("röyxat oçildi", `document.querySelector("main .ref-list:not([hidden]) .ref-item")`)
	p.key("Tab", 9)
	p.until("röyxat yopildi", `!document.querySelector("main .ref-list:not([hidden])")`)
	if got := p.str(`((e) => e.closest("main") && e.offsetParent && !e.closest(".ref-list") ? "" : e.outerHTML.slice(0, 80))(document.activeElement)`); got != "" {
		t.Errorf("fokus yöqoldi: %s", got)
	}
}
