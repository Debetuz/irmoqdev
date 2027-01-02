package uitest

import (
	"os"
	"path/filepath"
	"strconv"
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
	p.do(`(() => { const r = [...document.querySelectorAll("#form-designer .fe-row")].at(-1).querySelector("[data-k=name]"); r.value = "color"; r.dispatchEvent(new Event("input")); })()`)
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

// Jadvalda ustun sarlavhalari va "Nomi" bor: nom sinonimga yoziladi, yangi maydonning identifikatori undan tuziladi. Xabar va xatolar
// foydalanuvçi tilida (Қ11, O156).
func TestUI_ConfigFieldTitles(t *testing.T) {
	a := errAppWith(t, nil)
	file := filepath.Join(a.schema, "catalogs", "moneyplaces.yaml")
	read := func() string { b, _ := os.ReadFile(file); return string(b) }
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("til", `(i18n.lang === "ru" || (localStorage.setItem("irmoq_lang", "ru"), location.reload(), false))`)
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.expectError("400")
	p.do(`openFieldsEditor("catalog", "MoneyPlaces")`)
	p.until("maydonlar", `fe?.name === "MoneyPlaces"`)
	if got := p.str(`[...document.querySelectorAll(".fe-table th")].map((x) => x.textContent).join("|")`); got != "Наименование|Идентификатор|Тип|Размер, ссылка или значения|Обязательное|" {
		t.Errorf("sarlavha: %s", got)
	}
	if got := p.str(`[...document.querySelectorAll(".fe-row")].slice(0, 3).map((r) => r.querySelector("[data-k=title]").value + "/" + r.querySelector("[data-k=type]").selectedOptions[0].textContent).join("|")`); got != "Наименование/Текст|Код/Текст|Вид/Список значений" {
		t.Errorf("nom va tur: %s", got)
	}
	set := func(k, v string) {
		t.Helper()
		p.do(`((e) => { e.value = ` + strconv.Quote(v) + `; e.dispatchEvent(new Event("input")); })([...document.querySelectorAll(".fe-row")].at(-1).querySelector("[data-k=` + k + `]"))`)
	}
	ident := `[...document.querySelectorAll(".fe-row")].at(-1).querySelector("[data-k=name]").value`
	p.click("maydon qöşiş", `document.querySelector(".fe-add")`)
	set("title", "Цвет товара, №2")
	if got := p.str(ident); got != "tsvet_tovara_2" {
		t.Errorf("identifikator: %s", got)
	}
	set("title", "Код")
	if got := p.str(ident); got != "kod" {
		t.Errorf("identifikator: %s", got)
	}
	set("name", "Цвет товара") // qölda yozilgani avtomatik almaşmaydi
	set("title", "Цвет")
	n := len(p.dialogs())
	p.do(`saveFieldsEditor()`)
	if d := p.dialogs()[n:]; len(d) != 1 || !strings.Contains(d[0], "Идентификатор «Цвет товара» не подходит") || strings.Contains(d[0], "bo'lishi") {
		t.Errorf("xato: %v", d)
	}
	set("name", "color")
	p.do(`saveFieldsEditor()`)
	if got := p.str(`document.getElementById("status").textContent`); got != "Сохранено и проверено. Чтобы изменение вступило в силу, нажмите ▶." {
		t.Errorf("xabar: %s", got)
	}
	got := read()
	if i := strings.Index(got, "name: color"); i < 0 || !strings.Contains(got[i:], "ru: \"Цвет\"") || !strings.Contains(got, "ru: \"Наименование\", uz-Cyrl: \"Номи\"") {
		t.Errorf("sinonim yozilmadi yoki boşqasi özgardi:\n%s", got)
	}
	p.do(`applySchema()`)
	if got := p.str(`document.getElementById("status").textContent`); !strings.Contains(got, "добавлена колонка color") || strings.Contains(got, "qayta") {
		t.Errorf("▶ xabari: %s", got)
	}
}
