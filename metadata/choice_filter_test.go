package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

const choiceBase = `kind: catalog
name: Units
attributes:
  - name: title
    type: string
    length: 50
`

func choiceSchema(t *testing.T, itemsExtra, docField string) (*SchemaRegistry, error) {
	t.Helper()
	items := "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n  - name: unit\n    type: ref\n    ref: Catalog.Units\n" + itemsExtra
	doc := "kind: document\nname: Sale\nheader:\n  - name: unit\n    type: ref\n    ref: Catalog.Units\n" + docField +
		"tabular_sections:\n  rows:\n    - name: qty\n      type: int\n"
	return LoadFS(fstest.MapFS{
		"catalogs/units.yaml": &fstest.MapFile{Data: []byte(choiceBase)},
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(items)},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(doc)},
	}, ".")
}

func TestChoiceFilter_OK(t *testing.T) {
	reg, err := choiceSchema(t, "", "  - name: item\n    type: ref\n    ref: Catalog.Items\n    choice_filter:\n      - {field: unit, equals_field: unit}\n")
	if err != nil {
		t.Fatalf("yuklanmadi: %v", err)
	}
	var f FieldDef
	for _, h := range reg.Documents["Sale"].HeaderFields {
		if h.Name == "item" {
			f = h
		}
	}
	if len(f.ChoiceFilter) != 1 || f.ChoiceFilter[0].Field != "unit" || f.ChoiceFilter[0].EqualsField != "unit" {
		t.Fatalf("choice_filter o'qilmadi: %+v", f.ChoiceFilter)
	}
}

func TestChoiceFilter_LiteralValue(t *testing.T) {
	reg, err := choiceSchema(t, "", "  - name: item\n    type: ref\n    ref: Catalog.Items\n    choice_filter:\n      - {field: title, value: \"true\"}\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range reg.Documents["Sale"].HeaderFields {
		if h.Name == "item" && (!h.ChoiceFilter[0].HasValue || h.ChoiceFilter[0].Value != "true") {
			t.Errorf("value o'qilmadi: %+v", h.ChoiceFilter)
		}
	}
}

func TestChoiceFilter_Errors(t *testing.T) {
	cases := map[string]struct{ field, want string }{
		"nishonda rekvizit yo'q": {"    choice_filter:\n      - {field: nope, equals_field: unit}\n", "rekviziti yo'q"},
		"equals_field begona":    {"    choice_filter:\n      - {field: unit, equals_field: nope}\n", "boshqa maydoni"},
		"ikkalasi yo'q":          {"    choice_filter:\n      - {field: unit}\n", "AYNAN bittasi"},
		"ikkalasi bor":           {"    choice_filter:\n      - {field: unit, equals_field: unit, value: x}\n", "AYNAN bittasi"},
		"o'ziga":                 {"    choice_filter:\n      - {field: unit, equals_field: item}\n", "boshqa maydoni"},
	}
	for name, c := range cases {
		_, err := choiceSchema(t, "", "  - name: item\n    type: ref\n    ref: Catalog.Items\n"+c.field)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q kutilgan, olingan: %v", name, c.want, err)
		}
	}
	// ref bo'lmagan maydonda
	_, err := choiceSchema(t, "", "  - name: note\n    type: string\n    length: 5\n    choice_filter:\n      - {field: unit, value: x}\n")
	if err == nil || !strings.Contains(err.Error(), "faqat type: ref") {
		t.Errorf("ref bo'lmagan maydon: %v", err)
	}
}
