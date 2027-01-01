package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

const flUnits = "kind: catalog\nname: Units\nattributes:\n  - {name: title, type: string, length: 20}\n"

func loadFL(doc string) (*SchemaRegistry, error) {
	return LoadFS(fstest.MapFS{
		"catalogs/units.yaml": {Data: []byte(flUnits)},
		"documents/inv.yaml":  {Data: []byte(doc)},
		"specs.yaml":          {Data: []byte("kind: chart_of_characteristics\nname: Specs\ncharacteristics:\n  - {name: color, type: string}\n")},
	}, ".")
}

const flDoc = `kind: document
name: Inv
header:
  - {name: kind, type: enum, values: [goods, service]}
  - {name: unit, type: ref, ref: Catalog.Units, optional: true, visible_when: [{field: kind, equals: goods}], required_when: [{field: kind, in: [goods]}]}
  - {name: note, type: string, length: 50, optional: true, readonly_when: [{field: unit, empty: true}]}
  - {name: rate, type: decimal, precision: 5, scale: 2}
  - {name: total, type: decimal, precision: 18, scale: 2, formula: "sum(rows.amount)"}
  - {name: vat, type: decimal, precision: 18, scale: 2, formula: "round(total * rate / (100 + rate), 2)"}
tabular_sections:
  rows:
    - {name: quantity, type: decimal, precision: 15, scale: 3}
    - {name: price, type: decimal, precision: 15, scale: 2}
    - {name: amount, type: decimal, precision: 18, scale: 2, formula: "quantity * price"}
`

func TestFieldLogic_Load(t *testing.T) {
	reg, err := loadFL(flDoc)
	if err != nil {
		t.Fatal(err)
	}
	d := reg.Documents["Inv"]
	if d.HeaderFields[4].Formula == nil || d.TabularSections["rows"][2].Formula.Source() != "quantity * price" {
		t.Fatalf("formula: %+v", d.HeaderFields[4])
	}
	u := d.HeaderFields[1]
	if len(u.VisibleWhen) != 1 || u.VisibleWhen[0].Op != CondEquals || u.RequiredWhen[0].Op != CondIn {
		t.Fatalf("shartlar: %+v", u)
	}
	vals := map[string]any{"kind": "goods", "unit": nil}
	if !ConditionsMet(u.VisibleWhen, vals, d.HeaderFields) || ConditionsMet(u.VisibleWhen, map[string]any{"kind": "service"}, d.HeaderFields) {
		t.Error("equals")
	}
	if !ConditionsMet(d.HeaderFields[2].ReadonlyWhen, vals, d.HeaderFields) || ConditionsMet(d.HeaderFields[2].ReadonlyWhen, map[string]any{"unit": "x"}, d.HeaderFields) {
		t.Error("empty")
	}
	// decimal tenglik: "12.0" == 12
	c := FieldCondition{Field: "rate", Op: CondEquals, Values: []string{"12"}}
	if !c.Match(map[string]any{"rate": "12.00"}, d.HeaderFields) {
		t.Error("decimal tenglik")
	}
}

func TestFieldLogic_Errors(t *testing.T) {
	cases := map[string][2]string{
		"keyin e'lon qilingan": {`formula: "total * 2"`, `rate`},
		"string formula":       {`formula: "1"`, `note`},
		"yo'q ustun sum":       {`formula: "sum(rows.nope)"`, `total`},
		"sintaksis":            {`formula: "1 +"`, `total`},
		"shart maydoni yo'q":   {`visible_when: [{field: nope, equals: x}]`, `unit`},
		"enum qiymati yo'q":    {`visible_when: [{field: kind, equals: other}]`, `unit`},
		"ikki operator":        {`visible_when: [{field: kind, equals: goods, empty: true}]`, `unit`},
		"required majburiyda":  {`required_when: [{field: kind, equals: goods}]`, `rate`},
		"visible majburiyda":   {`visible_when: [{field: kind, equals: goods}]`, `rate`},
		"optional + formula":   {`formula: "rate * 2", optional: true`, `total`},
	}
	for name, c := range cases {
		doc := strings.Replace(flDoc, "{name: "+c[1]+",", "{name: "+c[1]+", "+c[0]+",", 1)
		if doc == flDoc {
			t.Fatalf("%s: almashtirish ishlamadi", name)
		}
		if _, err := loadFL(doc); err == nil {
			t.Errorf("%s: xato kutilgan edi", name)
		}
	}
	// Tabel ustunida shart va ma'lumotnomada formula - rad etiladi.
	if _, err := loadFL(strings.Replace(flDoc, "{name: price,", "{name: price, readonly_when: [{field: quantity, empty: true}],", 1)); err == nil {
		t.Error("ustun sharti rad etilishi kerak")
	}
	_, err := LoadFS(fstest.MapFS{"catalogs/u.yaml": {Data: []byte("kind: catalog\nname: U\nattributes:\n  - {name: a, type: decimal, precision: 5, scale: 2}\n  - {name: b, type: decimal, precision: 5, scale: 2, formula: \"a * 2\"}\n")}}, ".")
	if err == nil || !strings.Contains(err.Error(), "faqat hujjat") {
		t.Errorf("ma'lumotnoma formulasi: %v", err)
	}
	_, err = LoadFS(fstest.MapFS{"registers/r.yaml": {Data: []byte("kind: register\nname: R\ntype: balance\nlock_order: [d]\ndimensions:\n  - {name: d, type: string, length: 5}\nresources:\n  - {name: q, type: decimal, precision: 5, scale: 2, formula: \"1\"}\n")}}, ".")
	if err == nil || !strings.Contains(err.Error(), "faqat hujjat va ma'lumotnoma") {
		t.Errorf("registr: %v", err)
	}
}

func TestFieldCondition_Compare(t *testing.T) {
	fields := []FieldDef{{Name: "amount", Type: TypeDecimal, Precision: 15, Scale: 2}}
	cases := []struct {
		op   string
		v    any
		want bool
	}{
		{"gte", "1000.00", true}, {"gte", "999.99", false}, {"gt", "1000", false}, {"gt", "1000.01", true},
		{"lt", "-5", true}, {"lte", "1000.0", true}, {"lt", nil, true}, {"gte", "", false},
	}
	for _, c := range cases {
		cond := FieldCondition{Field: "amount", Op: c.op, Values: []string{"1000"}}
		if c.op == "lt" && c.v == "-5" || c.op == "lt" && c.v == nil {
			cond.Values = []string{"0.5"}
		}
		if got := cond.Match(map[string]any{"amount": c.v}, fields); got != c.want {
			t.Errorf("%s %v: %v, kutilgan %v", c.op, c.v, got, c.want)
		}
	}
}

// Bayroqça va ПВХ maydoni "optional" bölmaydi, lekin yaşirilişi mumkin: böş qolsa ham saqlanadi.
func TestFieldLogic_HiddenBool(t *testing.T) {
	for _, field := range []string{"{name: urgent, type: bool", "{name: specs, type: ref, ref: ChartOfCharacteristics.Specs"} {
		doc := strings.Replace(flDoc, "  - {name: rate,", "  - "+field+", visible_when: [{field: kind, equals: goods}]}\n  - {name: rate,", 1)
		if _, err := loadFL(doc); err != nil {
			t.Error(err)
		}
	}
}
