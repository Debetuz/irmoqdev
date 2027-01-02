package metadata

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

func loadOne(t *testing.T, yml string) (*SchemaRegistry, error) {
	t.Helper()
	return LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(yml)}}, ".")
}

const listorderHead = "kind: catalog\nname: Items\nattributes:\n" +
	"  - {name: title, type: string, length: 50}\n" +
	"  - {name: rank, type: int}\n" +
	"  - {name: price, type: decimal, precision: 18, scale: 2}\n" +
	"  - {name: flag, type: bool}\n"

func TestOrderByAndIndexes(t *testing.T) {
	reg, err := loadOne(t, listorderHead+"order_by: [rank, price desc, created_at asc]\nindexes:\n  - {fields: [title], unique: true}\n  - {fields: [rank, price]}\n")
	if err != nil {
		t.Fatal(err)
	}
	c := reg.Catalogs["Items"]
	if len(c.OrderBy) != 3 || c.OrderBy[0] != (OrderKey{Field: "rank"}) || c.OrderBy[1] != (OrderKey{Field: "price", Desc: true}) || c.OrderBy[2] != (OrderKey{Field: "created_at"}) {
		t.Fatalf("order_by: %+v", c.OrderBy)
	}
	if len(c.Indexes) != 2 || !c.Indexes[0].Unique || c.Indexes[1].Unique || len(c.Indexes[1].Fields) != 2 {
		t.Fatalf("indexes: %+v", c.Indexes)
	}
	// Bitta qator ko'rinishi ham qabul qilinadi.
	reg, err = loadOne(t, listorderHead+"order_by: title desc\n")
	if err != nil || len(reg.Catalogs["Items"].OrderBy) != 1 || !reg.Catalogs["Items"].OrderBy[0].Desc {
		t.Fatalf("bitta qator: %v", err)
	}
}

func TestOrderByAndIndexes_Errors(t *testing.T) {
	cases := map[string]string{
		"order_by: [nope]\n":                                                     "noma'lum maydon",
		"order_by: [title down]\n":                                               "asc yoki desc",
		"order_by: [title, title desc]\n":                                        "ikki marta",
		"indexes:\n  - {fields: []}\n":                                           "bo'sh",
		"indexes:\n  - {fields: [nope]}\n":                                       "noma'lum maydon",
		"indexes:\n  - {fields: [flag]}\n":                                       "indekslab bo'lmaydi",
		"indexes:\n  - {fields: [title, title]}\n":                               "ikki marta",
		"indexes:\n  - {fields: [title]}\n  - {fields: [title], unique: true}\n": "ikki marta",
		"indexes:\n  - {field: title}\n":                                         "YAML xatosi",
	}
	for yml, want := range cases {
		_, err := loadOne(t, listorderHead+yml)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v (kutilgan: %s)", yml, err, want)
		}
	}
}

const indexDoc = "kind: document\nname: Sale\nheader:\n" +
	"  - {name: buyer, type: string, length: 50}\n" +
	"tabular_sections:\n" +
	"  rows:\n    - {name: item, type: string, length: 50}\n    - {name: price, type: decimal, precision: 18, scale: 2}\n" +
	"  extra:\n    - {name: item, type: string, length: 50}\n"

// O171: hujjat indeksida sana va jadval qismi maydoni ("rows.item").
func TestDocumentIndexes_DateAndSection(t *testing.T) {
	load := func(yml string) (*SchemaRegistry, error) {
		return LoadFS(fstest.MapFS{"documents/sale.yaml": &fstest.MapFile{Data: []byte(indexDoc + yml)}}, ".")
	}
	reg, err := load("indexes:\n  - {fields: [buyer, date]}\n  - {fields: [rows.item, rows.price]}\n  - {fields: [extra.item]}\n")
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprintf("%+v", reg.Documents["Sale"].Indexes)
	want := "[{Section: Fields:[buyer date] Unique:false} {Section:rows Fields:[item price] Unique:false} {Section:extra Fields:[item] Unique:false}]"
	if got != want {
		t.Fatalf("indexes:\n%s\nkutilgan:\n%s", got, want)
	}
	for yml, want := range map[string]string{
		"indexes:\n  - {fields: [rows.nope]}\n":                            "noma'lum maydon",
		"indexes:\n  - {fields: [nope.item]}\n":                            "noma'lum maydon",
		"indexes:\n  - {fields: [item]}\n":                                 "noma'lum maydon",
		"indexes:\n  - {fields: [buyer, rows.item]}\n":                     "bitta jadvalning maydonlari",
		"indexes:\n  - {fields: [rows.item, extra.item]}\n":                "bitta jadvalning maydonlari",
		"indexes:\n  - {fields: [rows.item], unique: true}\n":              "unique yöq",
		"indexes:\n  - {fields: [rows.item]}\n  - {fields: [rows.item]}\n": "ikki marta",
	} {
		if _, err := load(yml); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v (kutilgan: %s)", yml, err, want)
		}
	}
}
