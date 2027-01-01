package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Maydonlar jadvali: "Majburiy" belgisi bor, yangi maydonda öçiq (Қ3, O153). bool va ПВХ havolasida belgi yöq.
func TestUI_ConfigFieldRequired(t *testing.T) {
	a := errAppWith(t, nil)
	file := filepath.Join(a.schema, "catalogs", "moneyplaces.yaml")
	read := func() string { b, _ := os.ReadFile(file); return string(b) }
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.do(`openFieldsEditor("catalog", "MoneyPlaces")`)
	p.until("maydonlar", `fe?.name === "MoneyPlaces"`)
	box := func(row string) string {
		return `[...document.querySelectorAll("#form-designer .fe-row")].at(` + row + `).querySelector(".fe-req input")`
	}
	if got := p.str(`[0, 1].map((i) => [...document.querySelectorAll("#form-designer .fe-row")][i].querySelector(".fe-req input").checked).join()`); got != "true,false" {
		t.Errorf("mavjud maydonlar belgisi: %s", got)
	}
	p.click("maydon qöşiş", `document.querySelector(".fe-add")`)
	if p.str(box("-1")+`.checked`) != "false" {
		t.Error("yangi maydon majburiy bölib oçildi")
	}
	p.do(`(() => { const r = [...document.querySelectorAll("#form-designer .fe-row")].at(-1).querySelector("input[type=text]"); r.value = "color"; r.dispatchEvent(new Event("input")); })()`)
	p.do(`saveFieldsEditor()`)
	if got := read(); !strings.Contains(got, "name: color") || !strings.Contains(got[strings.Index(got, "name: color"):], "optional: true") {
		t.Errorf("yangi maydon ixtiyoriy bölib yozilmadi:\n%s", got)
	}
	n := strings.Count(read(), "optional: true")
	p.click("majburiy", box("-1"))
	p.do(`saveFieldsEditor()`)
	if got := strings.Count(read(), "optional: true"); got != n-1 {
		t.Errorf("majburiy belgisi yozilmadi: %d -> %d\n%s", n, got, read())
	}
	p.do(`(() => { const s = [...document.querySelectorAll("#form-designer .fe-row")].at(-1).querySelector("select"); s.value = "bool"; s.dispatchEvent(new Event("change")); })()`)
	if p.str(`!!`+box("-1")) != "false" {
		t.Error("bool maydonda majburiylik belgisi bor")
	}
	p.do(`saveFieldsEditor()`)
	if got := read(); !strings.Contains(got, "bool") {
		t.Errorf("bool yozilmadi:\n%s", got)
	}
}
