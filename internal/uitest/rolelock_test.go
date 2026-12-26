package uitest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Rol taqiq sanasi (0.59): administrator uni taqiq sanasi sahifasida qöyadi, foydalanuvçi esa sababni öz tilida öqiydi.
func TestUI_RoleLock(t *testing.T) {
	a := rightsApp(t)
	r := a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	in := a.create("/documents/CashIn", map[string]any{"header": map[string]any{"place": bank, "amount": "1000", "date": "2026-01-01T10:00:00Z"}})
	a.call("POST", "/documents/CashIn/"+in+"/post", map[string]any{}, nil)
	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	late := a.create("/documents/CashOut", map[string]any{"header": map[string]any{"place": bank, "amount": "1", "date": yesterday.Format("2006-01-02") + "T10:00:00Z"},
		"sections": map[string]any{"goods": []any{map[string]any{"item": r.item, "quantity": "1"}}}})
	tokens := a.users([][2]string{{"boss", "admin"}, {"full", "Full"}})

	p := newPage(t, a.url)
	p.expectError("400", "401", "403", "409")
	as := func(name, lang string) {
		t.Helper()
		p.open("/")
		if err := p.eval(fmt.Sprintf(`(localStorage.setItem("irmoq_token", %s), localStorage.setItem("irmoq_lang", %s))`, js(tokens[name]), js(lang)), nil); err != nil {
			t.Fatal(err)
		}
		p.open("/#/")
		p.open("/")
		p.until("til "+lang, fmt.Sprintf(`i18n.lang === %s`, js(lang)))
	}
	row := func(role string) string { return `document.querySelector('main tr[data-role="` + role + `"]')` }
	choose := func(role, kind string) {
		t.Helper()
		if err := p.eval(fmt.Sprintf(`(() => { const s = %s.querySelector("select"); s.value = %s; s.dispatchEvent(new Event("change", { bubbles: true })); })()`, row(role), js(kind)), nil); err != nil {
			t.Fatal(err)
		}
	}
	setDate := func(el, v string) { // sana maydoniga matn terib bölmaydi
		t.Helper()
		if err := p.eval(fmt.Sprintf(`(() => { const e = %s; e.value = %s; e.dispatchEvent(new Event("input", { bubbles: true })); })()`, el, js(v)), nil); err != nil {
			t.Fatal(err)
		}
	}
	common := `document.querySelector("main .form-grid input[type=date]")`
	until := func(role string) string { return p.str(row(role) + `.lastElementChild.textContent`) }
	save := `document.querySelector("main .form-actions .btn.primary")`
	page := func() {
		t.Helper()
		p.open("/#/")
		p.open("/#/lockdate")
		p.until("rollar jadvali", row("Full"))
	}

	as("boss", "uz-Cyrl")
	page()
	choose("Full", "days")
	choose("Cashier", "month")
	p.fill("muhlat", row("Cashier")+`.querySelector("input[type=number]")`, "40")
	p.click("saqlaş", save)
	if got := p.str(`String(` + row("Cashier") + `.querySelector("input").validity.valid)`); got != "false" {
		t.Errorf("40 kunlik muhlat: %s", got)
	}
	p.fill("muhlat", row("Cashier")+`.querySelector("input[type=number]")`, "0")
	p.screenshot("editing")
	p.click("saqlaş", save)
	p.until("saqlandi", row("Full")+`?.lastElementChild.textContent === `+js(yesterday.Format("02.01.2006")))
	month := time.Date(now.Year(), now.Month(), 0, 0, 0, 0, 0, time.UTC)
	if got := until("Cashier"); got != month.Format("02.01.2006") {
		t.Errorf("ötgan oy oxiri: %q", got)
	}
	if got := until("Undoer"); got != "" {
		t.Errorf("qoidasiz rol: %q", got)
	}
	p.screenshot("saved")

	// Umumiy sana keyinroq: rol qoidasi yonida şu aytiladi. Yangi belgilangan sana undan erta bölmaydi.
	setDate(common, now.Format("2006-01-02"))
	p.click("saqlaş", save)
	p.until("umumiy sana işlaydi", row("Full")+`?.lastElementChild.textContent === `+`t("lock.common_later", { date: `+js(now.Format("02.01.2006"))+` })`)
	choose("Undoer", "date")
	setDate(row("Undoer")+`.querySelector("input[type=date]")`, "2026-01-10")
	p.click("saqlaş", save)
	p.until("rad etildi", `document.querySelector("main .alert.err .err-text")`)
	if got := p.str(`document.querySelector("main .alert.err .err-text").textContent`); !strings.Contains(got, "роли учун сана умумий санадан ("+now.Format("02.01.2006")+") олдин бўла олмайди") || rawText.MatchString(got) {
		t.Errorf("erta sana: %q", got)
	}
	p.screenshot("early")
	page()
	setDate(common, "")
	p.click("saqlaş", save)
	p.until("umumiy sana olindi", row("Full")+`?.lastElementChild.textContent === `+js(yesterday.Format("02.01.2006")))

	for lang, want := range map[string]string{
		"ru":      "Для вашей роли период закрыт по %s включительно, дата документа %[1]s",
		"uz-Cyrl": "Сизнинг ролингиз учун давр %s гача (шу кун ҳам) ёпилган, ҳужжат санаси %[1]s",
		"uz-Latn": "Sizning rolingiz uçun davr %s gaça (şu kun ham) yopilgan, hujjat sanasi %[1]s",
		"en":      "For your role the period is closed through %s, the document date is %[1]s",
	} {
		as("full", lang)
		p.open("/#/document/CashOut/" + late)
		p.until("forma", `document.querySelector("main input[type=datetime-local]")`)
		p.click("ötkaziş", cmd("post"))
		p.until("rad etildi", `document.querySelector("main .alert.err .err-text")`)
		date := p.str(`wallDate(` + js(yesterday.Format("2006-01-02")) + `)`)
		if got := p.str(`document.querySelector("main .alert.err .err-text").textContent`); !strings.Contains(got, fmt.Sprintf(want, date)) || rawText.MatchString(got) {
			t.Errorf("%s: %q", lang, got)
		}
	}
	p.screenshot("user")
}
