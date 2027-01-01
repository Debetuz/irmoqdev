package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// O124: «Система -> Telegram» da bot tillari - keraksizini yopiş, asosiy tilni tanlaş; hammasini yopib bölmaydi.
func TestUI_TelegramLanguages(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		for name, text := range map[string]string{
			"app.yaml": "kind: app\ntelegram_bots:\n  - {name: clients, link: Catalog.TgContacts, handler: Processor.TgBot, languages: [uz-Cyrl, ru]}\n" +
				"  - {name: plain, link: Catalog.TgContacts, handler: Processor.TgBot}\n",
			"catalogs/tg_contacts.yaml": "kind: catalog\nname: TgContacts\nattributes:\n  - {name: title, type: string, length: 50}\n",
			"processors/tg_bot.yaml":    "kind: processor\nname: TgBot\nscript_inline: |\n  reply(message.text)\n",
		} {
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	p := newPage(t, a.url)
	const uz, ru = `document.querySelector("input[name='tg-lang-uz-Cyrl']")`, `document.querySelector("input[name='tg-lang-ru']")`
	const main = `document.querySelector("select[name='tg-main-lang']")`
	save := `[...` + main + `.closest("section").querySelectorAll("button")].find((b) => b.textContent === t("common.save"))`
	p.open("/#/telegram")
	p.until("ikki til oçiq, asosiysi özbekça", `!!`+uz+` && `+uz+`.checked && `+ru+`.checked && `+main+`.value === "uz-Cyrl" && `+main+`.options.length === 2`)
	p.until("languages yöq botda sozlama yöq", `document.querySelectorAll("select[name='tg-main-lang']").length === 1`)
	p.do(uz + `.click()`)
	p.until("yopilgan til asosiy bölolmaydi", main+`.value === "ru" && `+main+`.options.length === 1`)
	p.do(save + `.click()`)
	p.open("/")
	p.open("/#/telegram")
	p.until("saqlandi", `!!`+uz+` && !`+uz+`.checked && `+ru+`.checked && `+main+`.value === "ru"`)
	p.do(ru + `.click()`)
	p.do(save + `.click()`)
	p.until("hammasini yopib bölmaydi", `document.querySelector("main .alert.err")?.textContent.includes(t("tg.langs_one"))`)
}
