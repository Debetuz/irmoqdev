package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// 6.5 № 8: diagramma markazidagi jami, «Boşqalar» bölagi va nuqta yozuvi jadvaldagi jami bilan bir xil aniqlikda
// (jadvalda 30,50 bölsa, diagrammada 30,5 emas).
func TestUI_ChartTotalSameAsTable(t *testing.T) {
	report := func(name, chart string) string {
		return "kind: report\nname: " + name + "\nquery: |\n  SELECT i.title AS title, i.price AS price FROM Catalog.Items AS i\n  ORDER BY i.title\n  TOTALS SUM(price) BY OVERALL\n" + chart
	}
	a := startAppWith(t, func(dir string) {
		for file, text := range map[string]string{
			"pie_test.yaml":    report("PieTest", "chart: {type: pie, label: title, value: price}\n"),
			"series_test.yaml": report("AreaTest", "chart: {type: area, label: title, value: price}\n"),
		} {
			if err := os.WriteFile(filepath.Join(dir, "reports", file), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	for i := range 31 { // 29 tasi alohida bölak, oxirgi ikkitasi (1.25 + 1.25) - «Boşqalar»
		price := "2.00"
		switch {
		case i == 0:
			price = "2.50"
		case i == 1:
			price = "1.50"
		case i >= 29:
			price = "1.25"
		}
		a.create("/catalogs/Items", map[string]any{"title": fmt.Sprintf("T%02d", i), "unit": unit, "price": price})
	}
	p := newPage(t, a.url)
	p.open("/#/report/PieTest")
	p.until("diagramma", `document.querySelector("main .chart-pie-total") && document.querySelector("main table.report tfoot td.num")`)
	table := p.str(`document.querySelector("main table.report tfoot td.num").textContent`)
	if want := p.str(`fmtDec("60.50")`); table != want {
		t.Fatalf("jadval jami %q, kutilgan %q", table, want)
	}
	if got := p.str(`document.querySelector("main .chart-pie-total").textContent`); got != table {
		t.Errorf("diagramma jami %q, jadvalda %q", got, table)
	}
	if got, want := p.str(`[...document.querySelectorAll("main .chart-leg-value")].pop().textContent`), p.str(`fmtDec("2.50")`); got != want {
		t.Errorf("«Boşqalar» %q, kutilgan %q", got, want)
	}

	p.open("/#/report/AreaTest")
	p.until("maydonli diagramma", `document.querySelector("main .series-dot title")`)
	if got, want := p.str(`document.querySelector("main .series-dot title").textContent.split(": ").pop()`), p.str(`document.querySelector("main table.report tbody td.num").textContent`); got != want {
		t.Errorf("nuqta yozuvi %q, jadvalda %q", got, want)
	}
}
