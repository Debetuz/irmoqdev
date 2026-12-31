package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// B30: Excel blank - fayl va o'rinbosarlar yuklashda tekshiriladi.
func TestPrintFormTemplate_Validation(t *testing.T) {
	doc := `kind: document
name: Bill
header:
  - {name: customer, type: string, length: 40}
tabular_sections:
  rows:
    - {name: title, type: string, length: 40}
    - {name: amount, type: decimal, precision: 15, scale: 2}
print_forms:
  - name: X
    template: templates/x.xlsx
`
	if _, err := LoadFS(fstest.MapFS{"documents/bill.yaml": {Data: []byte(doc)}}, "."); err == nil || !strings.Contains(err.Error(), "template fayli topilmadi") {
		t.Fatalf("yo'q fayl: %v", err)
	}
	if _, err := LoadFS(fstest.MapFS{"documents/bill.yaml": {Data: []byte(doc)}, "templates/x.xlsx": {Data: []byte("not a zip")}}, "."); err == nil || !strings.Contains(err.Error(), "o'qilmadi") {
		t.Fatalf("buzilgan fayl: %v", err)
	}
	bad := strings.Replace(doc, "templates/x.xlsx", "../x.xlsx", 1)
	if _, err := LoadFS(fstest.MapFS{"documents/bill.yaml": {Data: []byte(bad)}}, "."); err == nil || !strings.Contains(err.Error(), "nisbiy .xlsx") {
		t.Fatalf("yo'l: %v", err)
	}

	d := &DocumentDef{Name: "Bill", HeaderFields: []FieldDef{{Name: "customer", Type: TypeString}},
		TabularSections: map[string][]FieldDef{"rows": {{Name: "title", Type: TypeString}, {Name: "amount", Type: TypeDecimal}}}}
	d.headerMap = map[string]FieldDef{"customer": d.HeaderFields[0]}
	for ph, ok := range map[string]bool{
		"customer": true, "today": true, "rows.title": true, "rows.#": true, "sum:rows.amount": true,
		"number": false, "nope": false, "rows.nope": false, "other.#": false, "sum:rows.title": false, "sum:rows": false,
	} {
		if msg := checkTemplatePlaceholder(d.PrintOwner(), ph); (msg == "") != ok {
			t.Errorf("{%s}: %q", ph, msg)
		}
	}
}
