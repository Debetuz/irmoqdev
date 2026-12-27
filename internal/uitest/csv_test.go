package uitest

import (
	"strings"
	"testing"
)

// D-L30: CSV fayl Excel'da oçilganda "=", "+", "-", "@" bilan boşlangan matn katagi formula bölib işlardi (nomni
// boşqa foydalanuvçi yoki yuklangan fayl kiritgan bölişi mumkin). Matn oldiga apostrof qöyiladi, sonlar özgarmaydi.
func TestUI_CSVFormulaGuard(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	unit := a.create("/catalogs/Units", map[string]any{"title": "kg"})
	for _, name := range []string{`=HYPERLINK("http://x.example";"bosing")`, "@SUM(1)", "+cmd|x", " =1+1", "-2+A1", "+998 90 123-45-67"} {
		id := a.create("/catalogs/Items", map[string]any{"title": name, "unit": unit, "price": "2.50"})
		a.receipt(refs{item: id, partner: r.partner}, "1")
	}
	p := newPage(t, a.url)
	p.open("/#/query")
	p.until("sahifa", `!!document.querySelector("main textarea")`)
	// Excel özi tekşirilgan: faqat raqam va çiziqçali matn ham hisoblanadi ("+998-90-123-45-67" -> 673). Orasida
	// böş joy yoki raqamdan keyin qavs bölsa - matn bölib qoladi.
	for in, want := range map[string]string{
		"-1-2": "'-1-2", "+998-90-123-45-67": "'+998-90-123-45-67", "-1,5-2": "'-1,5-2", "-(5)": "'-(5)", "-1 -2": "'-1 -2",
		"-2.50": "-2.50", "-1 234,50": "-1 234,50", "-1,000.50": "-1,000.50", "+998901234567": "+998901234567",
		"+998 90 123-45-67": "+998 90 123-45-67", "+998(90)1234567": "+998(90)1234567", "+998 (90) 123-45-67": "+998 (90) 123-45-67", "-": "-", "1-2": "1-2",
	} {
		if got := p.str(`csvCell(` + js(in) + `)`); got != want {
			t.Errorf("csvCell(%q) = %q, kutilgan %q", in, got, want)
		}
	}
	// Yuklangan fayl matni: brauzer faylni diskka yozmaydi, Blob mazmuni uşlab qolinadi.
	capture := `(window.csvText = "", URL.createObjectURL = (b) => { b.text().then((s) => { window.csvText = s; }); return "data:,"; }, true)`
	csv := func(button string) []string {
		t.Helper()
		p.until("uşlagiç", capture)
		p.click("CSV", button)
		p.until("CSV tayyor", `window.csvText !== ""`)
		return strings.Split(strings.TrimPrefix(p.str(`window.csvText`), "\ufeff"), "\r\n")
	}
	has := func(lines []string, want string) {
		t.Helper()
		for _, l := range lines {
			if l == want {
				return
			}
		}
		t.Errorf("qator yöq: %s\nfayl:\n%s", want, strings.Join(lines, "\n"))
	}
	button := byText("main button", `t("report.csv")`)

	p.open("/#/query")
	p.fill("sörov", `document.querySelector("main textarea")`, `SELECT i.title AS title, i.price * -1 AS minus, -5 AS n FROM Catalog.Items AS i WHERE i.price = 2.5`)
	p.click("bajariş", byText("main button", `t("query.run")`))
	lines := csv(button)
	has(lines, `"'=HYPERLINK(""http://x.example"";""bosing"")";-2.50;-5`)
	has(lines, `'@SUM(1);-2.50;-5`)
	has(lines, `'+cmd|x;-2.50;-5`)
	has(lines, `' =1+1;-2.50;-5`)
	has(lines, `'-2+A1;-2.50;-5`)
	has(lines, `+998 90 123-45-67;-2.50;-5`)

	p.open("/#/report/StockByItem")
	p.click("hisobotni tuziş", byText("main button", `t("common.show")`))
	p.until("hisobot", `document.querySelectorAll("main tbody tr").length >= 6`)
	lines = csv(button)
	has(lines, `"'=HYPERLINK(""http://x.example"";""bosing"")";1.000`)
	has(lines, `'@SUM(1);1.000`)
	has(lines, `+998 90 123-45-67;1.000`)
}
