package uitest

import (
	"fmt"
	"os"
	"path/filepath"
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

// Sörov hisobotidagi TOTALS qatorlari ekranda qanday bölsa CSV faylida ham şunday. Guruh ustuni yaşirilgan bölsa guruh nomi
// jami yöq birinçi ustunda turadi va öz turida (havola - nomi bilan) çiqadi.
func TestUI_CSVQueryTotals(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		y := "kind: report\nname: PriceTotals\nquery: |\n  SELECT i.unit AS unit, i.title AS title, i.price AS price FROM Catalog.Items AS i ORDER BY i.title\n  TOTALS SUM(price) AS price BY OVERALL, unit\n"
		many := "kind: report\nname: ManyTotals\nquery: |\n  SELECT i.unit AS unit, i.title AS title, i.price AS price FROM Catalog.Items AS i ORDER BY i.title\n  TOTALS COUNT(*) AS n, MAX(price) AS top, SUM(price) AS price, COUNT(unit) AS units BY OVERALL, unit\n"
		alias := "kind: report\nname: AliasTotals\nquery: |\n  SELECT i.title AS title, i.unit AS unit, i.price AS price FROM Catalog.Items AS i ORDER BY i.title\n  TOTALS MAX(price) AS title, MIN(price) AS price, COUNT(title) AS n BY OVERALL, unit\n"
		none := "kind: report\nname: NoneTotals\nquery: |\n  SELECT i.title AS title FROM Catalog.Items AS i WHERE i.price < 0\n  TOTALS COUNT(*) AS n BY OVERALL\n"
		// Guruh ustuni öçiq opsiya bilan yaşirilgan (hamma qatorda qiymati bir xil).
		hidden := "kind: report\nname: HiddenTotals\nquery: |\n  SELECT i.unit AS unit, i.title AS title, i.price AS price FROM Catalog.Items AS i WHERE i.price < 3 ORDER BY i.title\n  TOTALS SUM(price) AS price BY OVERALL, unit\n"
		option := "kind: constants\nconstants:\n  - name: zz_units\n    type: bool\n    default: false\n    feature:\n      hides: [Report.HiddenTotals.unit]\n"
		if err := os.MkdirAll(filepath.Join(dir, "constants"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "constants", "zz_units.yaml"), []byte(option), 0o644); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{"price_totals": y, "many_totals": many, "alias_totals": alias, "none_totals": none, "hidden_totals": hidden} {
			if err := os.WriteFile(filepath.Join(dir, "reports", name+".yaml"), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	kg, dona := a.create("/catalogs/Units", map[string]any{"title": "kg"}), a.create("/catalogs/Units", map[string]any{"title": "dona"})
	for _, x := range [][3]string{{"A", kg, "1.50"}, {"B", dona, "7.00"}, {"C", kg, "2.25"}} {
		a.create("/catalogs/Items", map[string]any{"title": x[0], "unit": x[1], "price": x[2]})
	}
	p := newPage(t, a.url)
	p.open("/#/report/PriceTotals")
	p.click("tuziş", byText("main button", `t("common.show")`))
	p.until("hisobot", `document.querySelectorAll("main table.tree tbody tr").length === 5 && !!document.querySelector("main tfoot")`)
	total := p.str(`t("common.total")`)
	csv := func(what, want string) {
		t.Helper()
		p.until("uşlagiç", `(window.csvText = "", URL.createObjectURL = (b) => { b.text().then((s) => { window.csvText = s; }); return "data:,"; }, true)`)
		p.click("CSV", byText("main button", `t("report.csv")`))
		p.until("CSV tayyor", `window.csvText !== ""`)
		lines := strings.Split(strings.TrimPrefix(p.str(`window.csvText`), "\ufeff"), "\r\n")
		if got := strings.Join(lines[1:], "\n"); got != want {
			t.Errorf("%s:\n%s\nkutilgan:\n%s", what, got, want)
		}
	}
	csv("guruhli", "kg;;3.75\nkg;A;1.50\nkg;C;2.25\ndona;;7.00\ndona;B;7.00\n"+total+";;10.75")
	screen := func(report, columns, want string) {
		t.Helper()
		p.until("ekran", `(async () => {
		  const res = await api("GET", "/api/v1/reports/`+report+`"), refs = await preloadRefs(res.columns, res.rows);
		  const box = renderReport(res, refs, { tree: res.query_totals, columns: `+columns+` });
		  window.shown = [...box.querySelectorAll("tr")].map((r) => [...r.cells].map((c) => c.textContent).join(";")).join("\n");
		  return true;
		})()`)
		if got := p.str(`window.shown`); got != want {
			t.Errorf("ekran, %s:\n%s\nkutilgan:\n%s", columns, got, want)
		}
	}
	// Guruh ustuni yaşirilgan.
	screen("PriceTotals", `res.columns.filter((c) => c.name !== "unit").reverse()`, "price;title\n3,75;kg\n1,50;A\n2,25;C\n7;dona\n7;B\n10,75;"+total)
	// Körinadigan yagona ustunda jami: guruh nomi uni bosib ketmaydi.
	screen("PriceTotals", `res.columns.filter((c) => c.name === "price")`, "unit;price\nkg;3,75\n;1,50\n;2,25\ndona;7\n;7\n"+total+";10,75")

	// Jamlanma turgan ustun (title) yaşirilgan, u hisoblangan ustun (price) körinadi, lekin band: öz ustuni oçiladi. price ham
	// yaşirilgan bölsa, ikkala jamlanma ham körinmaydi.
	screen("AliasTotals", `allColumns(res).filter((c) => c.name !== "title")`, "unit;price;n;title_total\nkg;1,50;2;2,25\nkg;1,50;;\nkg;2,25;;\ndona;7;1;7\ndona;7;;\n"+total+";1,50;3;7")
	screen("AliasTotals", `res.columns.filter((c) => c.name === "unit")`, "unit\nkg\nkg\nkg\ndona\ndona\n"+total)

	// COUNT(*), bir ustunning ikkinçi jamlanmasi va guruh ustunidagi COUNT öz ustunida, son bölib turadi.
	many := "kg;;%s;2;%s;2\n"
	screen("ManyTotals", `allColumns(res)`, "unit;title;price;n;top;units\nkg;;3,75;2;2,25;2\nkg;A;1,50;;;\nkg;C;2,25;;;\ndona;;7;1;7;1\ndona;B;7;;;\n"+total+";;10,75;3;7;3")
	p.open("/#/report/ManyTotals")
	p.click("tuziş", byText("main button", `t("common.show")`))
	p.until("hisobot", `document.querySelectorAll("main table.tree tbody tr").length === 5`)
	csv("köp jamlanma", fmt.Sprintf(many, "3.75", "2.25")+"kg;A;1.50;;;\nkg;C;2.25;;;\ndona;;7.00;1;7.00;1\ndona;B;7.00;;;\n"+total+";;10.75;3;7.00;3")

	// Guruh ustuni natijada yöq: guruh nomi baribir havolaning nomi bilan çiqadi.
	p.open("/#/report/HiddenTotals")
	p.click("tuziş", byText("main button", `t("common.show")`))
	p.until("hisobot", `document.querySelectorAll("main table.tree tbody tr").length === 3`)
	if got := p.str(`[...document.querySelectorAll("main table.tree tbody tr")].map((r) => r.cells[0].textContent).join()`); got != "kg,A,C" {
		t.Errorf("yaşirilgan guruh ekranda: %s", got)
	}
	csv("yaşirilgan guruh", "kg;3.75\nA;1.50\nC;2.25\n"+total+";3.75")

	// Qator yöq, umumiy jami bor.
	p.open("/#/report/NoneTotals")
	p.click("tuziş", byText("main button", `t("common.show")`))
	p.until("maʼlumot yöq", `document.querySelector("main .empty")?.textContent === t("common.no_data")`)
	csv("böş hisobot", total+";0")

	// Batafsil qator faqat yuqorida uçragan guruhlar ustunida çekinadi: birinçi hududda hisob guruhi yöq.
	p.until("çekiniş", `(() => {
	  const f = (name) => ({ name, type: "string" }), root = { level: "", children: [
	    { level: "region", key: "R1", first: 0, totals: ["1"], rows: [["R1", "a", "1"]], row_idx: [0] },
	    { level: "region", key: "R2", first: 1, totals: ["2"], children: [{ level: "account", key: "G", group: true, first: 1, totals: ["2"], rows: [["R2", "b", "2"]], row_idx: [1] }] }] };
	  const columns = [f("region"), f("account"), f("sum")], tree = { columns, totals_levels: ["region", "account"], totals_groups: [f("region"), f("account")], totals_fields: [f("sum")], totals_source: [2], root };
	  window.pads = [...renderReport({ columns, rows: [{ cells: {} }], query_totals: tree }, {}, { tree }).querySelectorAll("tbody tr:not(.group-row)")].map((r) => [...r.cells].map((c) => (c.style.paddingLeft ? 1 : 0)).join("")).join();
	  return true;
	})()`)
	if got := p.str(`window.pads`); got != "100,110" {
		t.Errorf("çekiniş: %s, kutilgan 100,110", got)
	}
}
