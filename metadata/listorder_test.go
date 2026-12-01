package metadata

import (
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
