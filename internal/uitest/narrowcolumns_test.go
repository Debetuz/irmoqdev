package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Köp ustunli guruh (columns: 2..4) torayganda ustunlar kamayadi: maydon 100 px dan (sana va havola - öz matnidan) tor bölmaydi va kartadan çiqmaydi. Joy bor bölsa
// eʼlon qilingan ustunlar soni saqlanadi, oyna kengaysa qaytib keladi.
func TestUI_NarrowColumns(t *testing.T) {
	a := watchApp(t, `header:
  - {name: a1, type: string, length: 20, optional: true, `+wname("Номер накладной")+`}
  - {name: a2, type: string, length: 20, optional: true, `+wname("Имя покупателя")+`}
  - {name: a3, type: ref, ref: Catalog.Counterparties, optional: true, `+wname("Адрес доставки")+`}
  - {name: a4, type: timestamp, optional: true, `+wname("Дата отгрузки")+`}
  - {name: b1, type: string, length: 20, optional: true, `+wname("Б1")+`}
  - {name: b2, type: string, length: 20, optional: true, `+wname("Б2")+`}
  - {name: b3, type: string, length: 20, optional: true, `+wname("Б3")+`}
  - {name: b4, type: string, length: 20, optional: true, visible_when: [{field: b1, equals: z}], `+wname("Очень длинное название поля")+`}
form:
  groups:
    - title: Long
      columns: 4
      fields: [a1, a2, a3, a4]
    - title: Short
      columns: 4
      fields: [b1, b2, b3, b4]
`)
	p := newPage(t, a.url)
	p.size(1366, 900)
	p.open("/#/document/Watch/new")
	grids := `[...document.querySelectorAll("main .card .form-grid")]`
	p.until("forma", grids+`.length === 2`)
	state := func(what string) string {
		t.Helper()
		p.settle()
		got := p.str(`(() => { const bad = [], cols = ` + grids + `.map((g) => {
		  const box = g.closest(".card").getBoundingClientRect();
		  for (const i of g.querySelectorAll("input")) { const r = i.getBoundingClientRect(); if (!r.width) continue;
		    if (r.width < (i.type === "datetime-local" ? 194 : 99)) bad.push("maydon " + Math.round(r.width) + " px"); if (r.right > box.right) bad.push("kartadan çiqdi"); }
		  return getComputedStyle(g).gridTemplateColumns.split(" ").length / 2; });
		  return cols.join(",") + (bad.length ? " XATO " + bad.join("; ") : ""); })()`)
		if strings.Contains(got, "XATO") {
			t.Errorf("%s: %s", what, got)
		}
		return got
	}
	if got := state("1366 px"); !strings.HasSuffix(got, ",4") {
		t.Errorf("joy bor, qisqa guruh 4 ustunligiça qolişi kerak: %s", got)
	}
	p.screenshot("1366")
	// Uzun nomli yaşirin maydon körinsa ham boşqalarini siqmaydi.
	p.fill("b1", wfield("b1"), "z")
	p.tab()
	p.until("uzun maydon körindi", `!!`+wfield("b4")+`?.offsetWidth`)
	state("uzun nomli maydon bilan")
	for _, w := range []int{1024, 800, 761, 360} { // sahifa qayta yuklanmaydi: oyna torayadi
		p.size(w, 900)
		state(fmt.Sprintf("%d px", w))
	}
	p.size(800, 900)
	if got := state("800 px"); strings.HasSuffix(got, ",4") { // aniq soni şriftga bog'liq: Linux'da yorliqlar kengroq
		t.Errorf("800 px: ustunlar kamaymadi: %s", got)
	}
	p.screenshot("800")
	p.size(1900, 900)
	if got := state("1900 px"); strings.HasPrefix(got, "1,") || !strings.HasSuffix(got, ",4") {
		t.Errorf("oyna kengaydi, ustunlar qaytmadi: %s", got)
	}
}

// Hisobot filtri: davr butun qatorni egallaydi, uning sanalari qolgan maydonlarning ustunlarini kamaytirmaydi.
func TestUI_NarrowReportFilter(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "reports", "many_filters.yaml"), []byte("kind: report\nname: ManyFilters\nquery: |\n  SELECT d.number AS n FROM Document.Sale AS d\n"+
			"  WHERE d.date >= &From AND d.date < &To AND d.number <> &A1 AND d.number <> &A2 AND d.number <> &A3 AND d.number <> &A4\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	p.size(1366, 900)
	p.open("/#/report/ManyFilters")
	p.until("filtr", `document.querySelectorAll("main .report-filter .form-grid input").length >= 6`)
	for w, want := range map[int]string{1366: "2", 800: "2", 360: "1"} {
		p.size(w, 900)
		p.settle()
		got := p.str(`(() => { const g = document.querySelector("main .report-filter .form-grid"), bad = [...g.querySelectorAll("input")].filter((i) => i.offsetWidth < 99 || i.getBoundingClientRect().right > document.documentElement.clientWidth);
		  return Math.ceil(getComputedStyle(g).gridTemplateColumns.split(" ").length / 2) + (bad.length ? " tor: " + bad.map((i) => i.offsetWidth).join() : ""); })()`)
		if got != want {
			t.Errorf("%d px: ustunlar %s, kutilgan %s", w, got, want)
		}
		p.screenshot(fmt.Sprint(w))
	}
}
