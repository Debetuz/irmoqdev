package uitest

import "testing"

// O83: Esc röyxat hali oçilmasdan bosilsa ham, yöldagi javob uni keyin oçmaydi (tanlaş va Tab - TestUI_RefListLateAnswer).
func TestUI_RefListEscape(t *testing.T) {
	a := startApp(t)
	a.create("/catalogs/Units", map[string]any{"title": "dona"})
	p := newPage(t, a.url)
	p.open("/#/catalog/Items/new")
	unit := field("catalogs", "Items", "unit")
	p.until("forma", `!!`+unit)
	p.hold("/catalogs/Units")
	p.click("birligi", unit)
	p.until("birinçi javob", `gates.length === 1`)
	p.key("Escape", 27)
	p.do(`gates[0]()`)
	p.settle()
	if p.str(`[...document.querySelectorAll(".ref-list")].some((e) => !e.hidden)`) != "false" {
		t.Error("Esc dan keyin röyxat oçildi")
	}
}
