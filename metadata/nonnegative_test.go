package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestNonNegative_Declared(t *testing.T) {
	reg, err := LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nlock_order: [item]\n" +
			"resources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}\n  - {name: amount, type: decimal, precision: 18, scale: 2, non_negative: false}\n  - {name: weight, type: decimal, precision: 18, scale: 3}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	r := reg.Registers["Stock"]
	if got := r.NonNegativeResources(); len(got) != 1 || got[0] != "quantity" {
		t.Fatalf("NonNegativeResources = %v", got)
	}
	if r.Resources[1].NonNegative == nil || *r.Resources[1].NonNegative {
		t.Errorf("amount: false eʼloni saqlanmagan")
	}
	if r.Resources[2].NonNegative != nil {
		t.Errorf("weight: eʼlon qilinmagan bölişi kerak")
	}
}

func TestNonNegative_OnlyBalanceRegisterResources(t *testing.T) {
	cat := "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"
	cases := map[string]string{
		"turnover": "kind: register\nname: Sales\ntype: turnover\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}\n",
		"o'lçov":   "kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items, non_negative: true}\nlock_order: [item]\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3}\n",
		"katalog":  "kind: catalog\nname: Goods\nattributes:\n  - {name: price, type: decimal, precision: 18, scale: 2, non_negative: true}\n",
	}
	for name, y := range cases {
		_, err := LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(cat)}, "x/x.yaml": &fstest.MapFile{Data: []byte(y)}}, ".")
		if err == nil || !strings.Contains(err.Error(), "non_negative") {
			t.Errorf("%s: non_negative rad etilmadi: %v", name, err)
		}
	}
}
