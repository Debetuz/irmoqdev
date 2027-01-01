package uitest

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
)

// Manbali hisobotda oraliq jamilar (O126): har guruh darajasida jami, guruh yiğiladi va yoyiladi, darajalar tartibi sozlaşda
// almaşadi; ekran, CSV va Excel qatorlari bir xil. Şartli rang daraxtda ham turadi.
func TestUI_ReportTree(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		y := "kind: report\nname: TreeDemo\nsource: Catalog.Items\ngroup_by: [unit, title]\ntotals: [price]\ncalculated:\n  - {name: half, expr: price / 2, scale: 2}\n" +
			"format:\n  - {field: price, op: gt, value: \"5\", style: warn}\n"
		if err := os.WriteFile(filepath.Join(dir, "reports", "tree_demo.yaml"), []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	kg, dona := a.create("/catalogs/Units", map[string]any{"title": "kg"}), a.create("/catalogs/Units", map[string]any{"title": "dona"})
	for _, x := range [][3]string{{"A", kg, "1.50"}, {"B", dona, "7.00"}, {"C", kg, "2.25"}, {"D", dona, "3.10"}, {"E", kg, "0.00"}, {"F", dona, "0.00"}} {
		a.create("/catalogs/Items", map[string]any{"title": x[0], "unit": x[1], "price": x[2]})
	}
	p := newPage(t, a.url)
	p.open("/#/report/TreeDemo")
	p.click("tuziş", byText("main button", `t("common.show")`))
	p.until("daraxt", `document.querySelectorAll("main table.tree tbody tr.group-row").length === 2 && document.querySelectorAll("main table.tree tbody tr").length === 8`)

	// CSV: har guruh jamisi, ostida qatorlari, oxirida umumiy jami.
	p.until("uşlagiç", `(window.csvText = "", URL.createObjectURL = (b) => { b.text().then((s) => { window.csvText = s; }); return "data:,"; }, true)`)
	csv := func() string {
		t.Helper()
		p.do(`window.csvText = ""`)
		p.click("CSV", byText("main button", `t("report.csv")`))
		p.until("CSV tayyor", `window.csvText !== ""`)
		return strings.ReplaceAll(strings.TrimPrefix(p.str(`window.csvText`), "\ufeff"), "\r\n", "\n")
	}
	all := csv()
	for _, want := range []string{"kg;;3.75;1.88\nkg;A;1.50;0.75\nkg;C;2.25;1.13\nkg;E;0.00;0.00", "dona;;10.10;5.05\ndona;B;7.00;3.50\ndona;D;3.10;1.55\ndona;F;0.00;0.00", p.str(`t("common.total")`) + ";;13.85;6.93"} {
		if !strings.Contains(all, want) {
			t.Errorf("CSV'da yöq:\n%s\nfayl:\n%s", want, all)
		}
	}
	screen := p.str(`[...document.querySelectorAll("main table.tree tbody tr, main table.tree tfoot tr")].map((r) => [...r.cells].map((c) => c.textContent).join(";")).join("\n")`)
	resp, err := http.Get(a.url + "/api/v1/reports/TreeDemo?format=xlsx&lang=ru")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	sheet, err := xlsx.Read(raw, 100)
	if err != nil {
		t.Fatal(err)
	}
	var excel []string
	for _, r := range sheet[1:] {
		excel = append(excel, strings.Join(r, ";"))
	}
	_, rows, _ := strings.Cut(strings.TrimSpace(all), "\n") // sarlavhasiz
	norm := func(s string) string {                         // ekran sonni tilga qarab yozadi: 7,00 -> 7; nol ham yoziladi
		var out []string
		for _, line := range strings.Split(s, "\n") {
			cells := strings.Split(strings.ReplaceAll(line, ",", "."), ";")
			for i, c := range cells[2:] {
				if whole, frac, ok := strings.Cut(c, "."); ok { // matn sifatida: aniq qiymat solişadi
					cells[i+2] = strings.TrimSuffix(whole+"."+strings.TrimRight(frac, "0"), ".")
				}
			}
			out = append(out, strings.Join(cells, ";"))
		}
		return strings.Join(out, "\n")
	}
	if got := norm(strings.Join(excel, "\n")); got != norm(rows) {
		t.Errorf("Excel:\n%s\nCSV:\n%s", got, rows)
	}
	if got := norm(screen); got != norm(rows) {
		t.Errorf("ekran:\n%s\nCSV:\n%s", got, rows)
	}
	if got := p.str(`[...document.querySelectorAll("main table.tree td.cell-warn")].map((c) => c.textContent).join()`); got != "7" {
		t.Errorf("rang qoidasi daraxtda: %q", got)
	}
	p.screenshot("open")

	// Bitta guruh yiğiladi; CSV töliq qoladi.
	shown := `[...document.querySelectorAll("main table.tree tbody tr")].filter((r) => !r.hidden && r.offsetHeight > 0).length`
	p.click("guruh", `document.querySelector("main tr.group-row .tree-toggle")`)
	p.until("bittasi yiğildi", shown+` === 5 && document.querySelector("main tr.group-row .tree-toggle").getAttribute("aria-expanded") === "false"`)
	if csv() != all {
		t.Error("yiğilgan guruh CSV'dan tuşib qoldi")
	}
	p.click("hammasini yiğ", `document.querySelector('main [data-tree="close"]')`)
	p.until("hammasi yiğildi", shown+` === 2`)
	p.screenshot("closed")
	p.click("yoy", `document.querySelector('main [data-tree="open"]')`)
	p.until("yoyildi", shown+` === 8`)

	// Darajalar tartibi: nom yuqoriga - endi har tovar guruh.
	p.click("sozlaş", `[...document.querySelectorAll("main button")].find((b) => b.textContent.includes(t("report.setup")))`)
	p.click("yuqoriga", `document.querySelector('[data-group-move="title:-1"]')`)
	p.until("tovar böyiça", `document.querySelectorAll("main table.tree tbody tr.group-row").length === 6`)
	p.screenshot("setup")
}
