package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Bir hujjatda bir neça yetişmovçilik (0.61): formada hammasi birdan, har biri öz qatorida, 4 tilda; 10 tadan ortiği -
// soni bilan. Guruhlab ötkaziş natijasida ham qatorlar qöşilib ketmaydi.
func TestUI_AllShortages(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		files := map[string]string{"documents/cashsplit.yaml": `kind: document
name: CashSplit
synonyms: {ru: "Выплата из касс", uz-Cyrl: "Кассалардан тўлов", uz-Latn: "Kassalardan tölov", en: "Split payment"}
header:
  - {name: note, type: string, length: 60, optional: true, synonyms: {ru: "Комментарий", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
tabular_sections:
  rows:
    - {name: place, type: ref, ref: Catalog.MoneyPlaces, synonyms: {ru: "Касса", uz-Cyrl: "Касса", uz-Latn: "Kassa", en: "Cash"}}
    - {name: amount, type: decimal, precision: 18, scale: 2, synonyms: {ru: "Сумма", uz-Cyrl: "Сумма", uz-Latn: "Summa", en: "Amount"}}
post_registers: [MoneyLedger]
script_inline: |
  for row in rows {
      movements.MoneyLedger.add({movement_kind: "expense", place: row.place, amount: decimal(row.amount)})
  }
`}
		for name, text := range errSchema {
			files[name] = text
		}
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	var rows []any
	for i := 1; i <= 12; i++ {
		place := a.create("/catalogs/MoneyPlaces", map[string]any{"title": fmt.Sprintf("Kassa %d", i)})
		rows = append(rows, map[string]any{"place": place, "amount": fmt.Sprint(i * 100)})
	}
	mk := func(rows []any) string {
		return a.create("/documents/CashSplit", map[string]any{"header": map[string]any{"date": "2026-03-10T10:00:00Z"}, "sections": map[string]any{"rows": rows}})
	}
	two, many := mk(rows[:2]), mk(rows)

	p := newPage(t, a.url)
	p.expectError("422")
	box := `document.querySelector("main .alert.err .err-text")`
	want := map[string]string{
		"ru":      "По «Kassa 1» не хватает остатка: Сумма, недостаёт 100\nПо «Kassa 2» не хватает остатка: Сумма, недостаёт 200",
		"uz-Cyrl": "«Kassa 1»да етмайди: Сумма, етишмаяпти 100\n«Kassa 2»да етмайди: Сумма, етишмаяпти 200",
		"uz-Latn": "«Kassa 1»da yetmaydi: Summa, yetişmayapti 100\n«Kassa 2»da yetmaydi: Summa, yetişmayapti 200",
		"en":      "Not enough at \"Kassa 1\": Amount, short by 100\nNot enough at \"Kassa 2\": Amount, short by 200",
	}
	for _, lang := range []string{"en", "ru", "uz-Latn", "uz-Cyrl"} {
		p.open("/#/document/CashSplit")
		if err := p.eval(fmt.Sprintf(`localStorage.setItem("irmoq_lang", %s)`, js(lang)), nil); err != nil {
			t.Fatal(err)
		}
		p.open("/#/document/CashSplit/" + two)
		p.until("til "+lang, fmt.Sprintf(`i18n.lang === %s && state.meta`, js(lang)))
		p.click("ötkaziş", cmd("post"))
		p.until("sabab", box)
		if got := strings.ReplaceAll(p.str(box+`.textContent`), "\u00a0", " "); !strings.HasSuffix(got, want[lang]) || rawText.MatchString(got) {
			t.Errorf("%s: %q, kutilgan %q", lang, got, want[lang])
		}
	}
	p.screenshot("two")

	p.open("/#/document/CashSplit/" + many)
	p.click("ötkaziş", cmd("post"))
	p.until("sabab", box)
	got := strings.Split(strings.ReplaceAll(p.str(box+`.textContent`), "\u00a0", " "), "\n")
	if len(got) != 11 || !strings.Contains(got[9], "Kassa 10") || got[10] != "яна 2 та" {
		t.Errorf("köp yetişmovçilik: %d qator %q", len(got), got)
	}
	p.screenshot("many")

	p.open("/#/document/CashSplit")
	p.click("hammasini belgilaş", `document.querySelector('main thead input[type="checkbox"]')`)
	p.click("ötkaziş", byText(".group-bar button", `t("doc.group_post")`))
	reason := `[...document.querySelectorAll("#group-result .group-reason")].find((x) => x.textContent.includes("Kassa 2") && !x.textContent.includes("Kassa 3"))`
	p.until("guruh sababi alohida qatorlarda", reason+` && getComputedStyle(`+reason+`).whiteSpace.startsWith("pre-line") && `+reason+`.getBoundingClientRect().height > 30`)
	p.screenshot("group")
}
