package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

func layoutDoc(layout string) string {
	return `kind: document
name: Bill
header:
  - {name: title, type: string, length: 50}
tabular_sections:
  rows:
    - {name: qty, type: decimal, precision: 15, scale: 3}
print_forms:
  - name: Form
    layout:
` + layout
}

func TestPrintLayout(t *testing.T) {
	ok := `      page: {width: 80, height: 200, margins: [3]}
      columns: [40, 30]
      areas:
        - name: head
          rows:
            - cells: [{text: "{title} {date}", span: 2, bold: true, align: center, border: TB, fill: "#ffeeaa"}]
        - name: row
          each: rows
          rows:
            - cells: [{text: "{n}"}, {text: "{qty}", align: right}]
`
	reg, err := LoadFS(fstest.MapFS{"bill.yaml": &fstest.MapFile{Data: []byte(layoutDoc(ok))}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	l := reg.Documents["Bill"].PrintForms[0].Layout
	if l == nil || l.Page.Width != 80 || l.Page.Margins != [4]float64{3, 3, 3, 3} || l.FontSize != 9 || l.Area("ROW").Each != "rows" || l.Areas[0].Rows[0].Cells[0].Span != 2 {
		t.Fatalf("layout = %+v", l)
	}
	reg, err = LoadFS(fstest.MapFS{"bill.yaml": &fstest.MapFile{Data: []byte(layoutDoc("      page: {size: a5, landscape: true}\n      columns: [100]\n      areas: [{name: a, rows: [{cells: [{text: x}]}]}]\n"))}}, ".")
	if err != nil || reg.Documents["Bill"].PrintForms[0].Layout.Page.Width != 210 {
		t.Fatalf("A5 landscape: %v", err)
	}
	for layout, want := range map[string]string{
		"      page: {size: B9}\n      columns: [10]\n      areas: [{name: a, rows: [{cells: []}]}]\n":             "noma'lum sahifa",
		"      columns: [150, 60]\n      areas: [{name: a, rows: [{cells: []}]}]\n":                                "sig'maydi",
		"      columns: [10]\n      areas: [{name: a, rows: [{cells: [{span: 2}]}]}]\n":                            "ustunlar 1 ta",
		"      columns: [10]\n      areas: [{name: a, rows: [{cells: [{border: X}]}]}]\n":                          "border",
		"      columns: [10]\n      areas: [{name: a, rows: [{cells: [{fill: red}]}]}]\n":                          "fill",
		"      columns: [10]\n      areas: [{name: a, rows: [{cells: [{align: top}]}]}]\n":                         "align",
		"      columns: [10]\n      areas: [{name: a, rows: [{cells: [{text: \"{nope}\"}]}]}]\n":                   "{nope}",
		"      columns: [10]\n      areas: [{name: a, each: lines, rows: [{cells: []}]}]\n":                        "tabel qismi yo'q",
		"      columns: [10]\n      areas: [{name: a, rows: [{cells: []}]}, {name: A, rows: [{cells: []}]}]\n":     "takrorlangan",
		"      columns: []\n      areas: [{name: a, rows: [{cells: []}]}]\n":                                       "columns",
		"      columns: [10]\n      areas: []\n":                                                                   "kamida bitta soha",
		"      page: {width: 10, height: 10}\n      columns: [5]\n      areas: [{name: a, rows: [{cells: []}]}]\n": "page",
	} {
		_, err := LoadFS(fstest.MapFS{"bill.yaml": &fstest.MapFile{Data: []byte(layoutDoc(layout))}}, ".")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v (%q kutilgandi)", layout, err, want)
		}
	}
	// Skript bo'lsa - o'rinbosarlar tekshirilmaydi (parametrlarni skript beradi).
	scripted := "      columns: [10]\n      areas: [{name: a, rows: [{cells: [{text: \"{anything}\"}]}]}]\n      script: |\n        sheet.put(layout.area(\"a\", {anything: 1}))\n"
	if _, err := LoadFS(fstest.MapFS{"bill.yaml": &fstest.MapFile{Data: []byte(layoutDoc(scripted))}}, "."); err != nil {
		t.Fatalf("skriptli maket: %v", err)
	}
}
