package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Yarimta qoralama körinadigan joylar (0.60, A3 2-bosqiç): röyxat, jurnal, forma, bosma şakl va "asosida kiritiş".
func TestUI_IncompleteDraftViews(t *testing.T) {
	const names = `synonyms: {ru: "Касса / счёт", uz-Cyrl: "Касса / ҳисоб", uz-Latn: "Kassa / hisob", en: "Cash / account"}`
	a := startAppWith(t, func(dir string) {
		files := map[string]string{
			"journals/money.yaml": "kind: journal\nname: Money\nsynonyms: {ru: \"Деньги\"}\ndocuments: [CashIn, CashOut]\ncolumns: [place, amount]\n",
			"documents/refund.yaml": "kind: document\nname: Refund\nsynonyms: {ru: \"Возврат\", uz-Cyrl: \"Қайтариш\", uz-Latn: \"Qaytariş\", en: \"Refund\"}\nheader:\n  - {name: place, type: ref, ref: Catalog.MoneyPlaces, " + names + "}\n" +
				"  - {name: amount, type: decimal, precision: 18, scale: 2}\n  - {name: about, type: string, length: 60, optional: true}\nbased_on:\n  - source: CashOut\n    script_inline: |\n" +
				"      if source.note == \"hisob\" { fill.header.set({amount: decimal(source.amount) * 2}) }\n      fill.header.set({place: source.place, amount: source.amount, about: source.note})\n",
		}
		for name, text := range errSchema {
			if name == "documents/cashout.yaml" {
				text = strings.Replace(text, "name: CashOut\n", "name: CashOut\nincomplete_drafts: true\nprint_forms:\n  - {name: Slip, title: Slip, heading: \"Slip {number}: [{words:amount}]\", totals: [quantity]}\n"+
					"  - name: Sheet\n    title: Sheet\n    layout:\n      columns: [80]\n      areas:\n        - name: a\n          rows:\n            - cells: [{text: \"{x}\"}]\n      script: |\n        sheet.put(layout.area(\"a\", {x: \"x\" + string(decimal(header.amount))}))\n", 1)
			}
			files[name] = text
		}
		for name, text := range files {
			full := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	r := a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	goods := func(rows ...any) map[string]any { return map[string]any{"goods": rows} }
	half := a.create("/documents/CashOut", map[string]any{"incomplete": true, "header": map[string]any{"note": "yarimta"}, "sections": goods(map[string]any{"item": r.item, "quantity": "1"}, map[string]any{"item": r.item})})
	calc := a.create("/documents/CashOut", map[string]any{"incomplete": true, "header": map[string]any{"note": "hisob", "place": bank}})
	full := a.create("/documents/CashOut", map[string]any{"header": map[string]any{"note": "töliq", "place": bank, "amount": "10"}, "sections": goods(map[string]any{"item": r.item, "quantity": "1"})})

	p := newPage(t, a.url)
	p.open("/#/document/CashOut")
	if err := p.eval(`localStorage.setItem("irmoq_lang", "uz-Cyrl")`, nil); err != nil {
		t.Fatal(err)
	}
	const left = `Тўлдирилмаган майдонлар: Касса / ҳисоб; Сумма; Товарлар, 2-қатор: Миқдор`
	row := func(text string) string {
		return `[...document.querySelectorAll("main tbody tr")].find((x) => x.textContent.includes(` + js(text) + `))`
	}

	// Röyxat: faqat yarimtalari belgilangan, nimasi yetişmasligi belgida.
	p.open("/#/document/CashOut")
	p.until("röyxat", `i18n.lang === "uz-Cyrl" && `+row("yarimta"))
	p.until("belgi", row("yarimta")+`.querySelector(".badge.incomplete").title === `+js("Тўлиқ эмас. "+left))
	p.until("töliq hujjatda belgi yöq", `!`+row("töliq")+`.querySelector(".incomplete") && document.querySelectorAll("main tbody .incomplete").length === 2`)
	p.screenshot("list")

	// Jurnal: ixçam belgi.
	p.open("/#/journal/Money")
	p.until("jurnal", `document.querySelectorAll("main tbody .st-icon.incomplete").length === 2`)
	p.screenshot("journal")

	// Forma: holat yonida belgi, saqlab töldirilgaç yöqoladi.
	p.open("/#/document/CashOut/" + full)
	p.until("töliq forma", cell(0, 0)+` && !document.querySelector("main .incomplete")`)
	p.open("/#/document/CashOut/" + half)
	p.until("forma", `document.querySelector("main .badge.incomplete")?.title.includes(`+js(left)+`)`)
	p.screenshot("form")

	// Bosma şakl: ogohlantiriş ekranda, qog'ozda emas; böş summa - böş joy.
	const warn = `document.querySelector("main .alert.warn.print-hide")?.textContent`
	p.open("/#/print/CashOut/" + half + "/Slip")
	p.until("bosma şakl", warn+` === `+js("Ҳужжат охиригача тўлдирилмаган, чоп шаклида бўш жойлар бор. "+left))
	p.until("böş summa", `document.querySelector(".print-heading").textContent.endsWith(": []") && !/undefined|null|NaN/.test(document.querySelector(".print-page").textContent)`)
	p.screenshot("print")
	p.open("/#/print/CashOut/" + full + "/Slip")
	p.until("töliq hujjat", `document.querySelector(".print-heading") && !`+warn)

	// Skriptli şakl böş summada yiqiladi: sababi oddiy tilda.
	p.expectError("422")
	p.open("/#/print/CashOut/" + calc + "/Sheet")
	p.until("skriptli şakl", `document.querySelector("main .alert.err .err-text")?.textContent === "«Сумма» майдони тўлдирилмаган"`)
	p.screenshot("script")

	// Asosida kiritiş: bor maydonlar ötadi, asos yarimtaligi aytiladi; skript yiqilsa forma oçiq qoladi va maydon belgilanadi.
	p.open("/#/document/CashOut/" + half)
	based := `document.querySelector("[data-cmd='based_on:Refund']")`
	p.until("tugma", based)
	p.click("asosida", based)
	p.until("yangi hujjat", `location.hash === "#/document/Refund/new" && [...document.querySelectorAll("main input")].some((x) => x.value === "yarimta")`)
	p.until("asos haqida", `document.querySelector("#toast").textContent === `+js("Асос ҳужжат охиригача тўлдирилмаган. "+left))
	p.screenshot("based")
	p.open("/#/document/CashOut/" + calc)
	p.until("tugma", based)
	p.click("asosida", based)
	p.until("sabab", `document.querySelector("main .alert.err .err-text")?.textContent === "«Сумма» майдони тўлдирилмаган" && document.querySelector("main .field-err")`)
}
