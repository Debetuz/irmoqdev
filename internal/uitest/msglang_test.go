package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Q2: skript xabari {til: matn} bölsa interfeys tilida çiqadi; til almaştirilsa keyingi xabar yangi tilda.
func TestUI_ScriptMessageLang(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "catalogs", "msglang.yaml"), []byte(`kind: catalog
name: MsgLang
synonyms: {ru: "Проверка", uz-Cyrl: "Текширув", uz-Latn: "Tekşiruv", en: "Check"}
attributes:
  - {name: title, type: string, length: 50, synonyms: {ru: "Имя", uz-Cyrl: "Ном", uz-Latn: "Nom", en: "Name"}}
before_write: |
  if object.title == "bad" { reject({ru: "Так нельзя", "uz-Cyrl": "Бундай бўлмайди", "uz-Latn": "Bunday bölmaydi", en: "Not allowed"}) }
  user_message({ru: "Сохраняем", "uz-Cyrl": "Сақлаяпмиз", "uz-Latn": "Saqlayapmiz", en: "Saving"})
`), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	p.expectError("422")
	for lang, want := range map[string][2]string{"ru": {"Так нельзя", "Сохраняем"}, "uz-Cyrl": {"Бундай бўлмайди", "Сақлаяпмиз"}, "en": {"Not allowed", "Saving"}} {
		p.open("/")
		_ = p.eval(`localStorage.setItem("irmoq_lang", "`+lang+`")`, nil)
		p.open("/?l=" + lang + "#/catalog/MsgLang/new")
		p.until(lang+": forma", `i18n.lang === "`+lang+`" && !!document.querySelector("main form input")`)
		p.fill("nom", `document.querySelector("main form input[type=text], main form input:not([type])")`, "bad")
		p.click("saqlaş", byText("main button", `t("common.save")`))
		p.until(lang+": rad matni", `document.querySelector("main").textContent.includes("`+want[0]+`")`)
		p.fill("nom", `document.querySelector("main form input[type=text], main form input:not([type])")`, "good")
		p.click("saqlaş", byText("main button", `t("common.save")`))
		p.until(lang+": xabar", `document.body.textContent.includes("`+want[1]+`")`)
	}
}
