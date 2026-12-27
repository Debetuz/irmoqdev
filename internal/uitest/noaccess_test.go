package uitest

import (
	"fmt"
	"testing"
)

// D-L23: huquqi yöq foydalanuvçi «Umumiy sozlamalar»ni faqat köradi (avval tahrirlab, saqlaşda rad olardi); köra olmaydigan
// hujjat havolasida «sxemada topilmadi» emas, huquq haqida aytiladi. Administratorda hammasi avvalgidek.
func TestUI_NoAccessPages(t *testing.T) {
	a := rightsApp(t)
	tokens := a.users([][2]string{{"boss", "admin"}, {"cashier", "Cashier"}})
	p := newPage(t, a.url)
	p.expectError("401")
	p.open("/")
	as := func(name, lang string) {
		t.Helper()
		p.do(fmt.Sprintf(`(localStorage.setItem("irmoq_token", %s), localStorage.setItem("irmoq_lang", %s))`, js(tokens[name]), js(lang)))
	}
	const controls = `[...document.querySelectorAll("main .form-grid input:not([type=hidden]), main .form-grid select, main .form-grid button:not(.ref-open)")]`
	const save = `[...document.querySelectorAll("main button")].some((b) => b.textContent === t("common.save"))`
	for _, lang := range []string{"ru", "uz-Cyrl", "uz-Latn", "en"} {
		as("cashier", lang)
		p.open("/#/constants")
		p.until(lang+": faqat köriş", `i18n.lang === `+js(lang)+` && `+controls+`.length > 0 && `+controls+`.every((e) => e.disabled) && !`+save+` &&
			document.querySelector("main .alert.info")?.textContent === t("const.readonly")`)
		p.open("/#/document/Receipt")
		p.until(lang+": huquq yöq", `document.querySelector("main .alert.err")?.textContent.includes(t("errors.no_access")) && !document.querySelector("main .alert.err").textContent.includes("Receipt")`)
	}
	as("boss", "ru")
	p.open("/#/constants")
	p.until("administrator tahrirlaydi", controls+`.length > 0 && `+controls+`.every((e) => !e.disabled) && `+save+` && !document.querySelector("main .alert.info")`)
	p.open("/#/document/Yoq")
	p.until("administratorga aniq sabab", `document.querySelector("main .alert.err")?.textContent.includes(t("errors.not_in_schema", { name: "Yoq" }))`)
}
