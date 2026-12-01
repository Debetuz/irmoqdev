package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// B23 (2026-12-01): list_totals — faqat tabel qismining decimal maydoni.
func listTotalsSchema(lt string) (*SchemaRegistry, error) {
	doc := "kind: document\nname: Sale\nheader:\n  - name: note\n    type: string\n    length: 20\n" + lt +
		"tabular_sections:\n  rows:\n    - name: qty\n      type: int\n    - name: amount\n      type: decimal\n      precision: 15\n      scale: 2\n"
	return LoadFS(fstest.MapFS{"documents/sale.yaml": &fstest.MapFile{Data: []byte(doc)}}, ".")
}

func TestListTotals_OK(t *testing.T) {
	reg, err := listTotalsSchema("list_totals: [rows.amount]\n")
	if err != nil {
		t.Fatal(err)
	}
	lt := reg.Documents["Sale"].ListTotals
	if len(lt) != 1 || lt[0].Key() != "rows.amount" || lt[0].Field.Scale != 2 {
		t.Fatalf("list_totals = %+v", lt)
	}
}

func TestListTotals_Errors(t *testing.T) {
	for key, want := range map[string]string{
		"[rows.missing]":             "qism.maydon",
		"[amount]":                   "qism.maydon",
		"[rows.qty]":                 "faqat decimal",
		"[rows.amount, rows.amount]": "takrorlangan",
	} {
		if _, err := listTotalsSchema("list_totals: " + key + "\n"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: xato = %v, kutilgan %q", key, err, want)
		}
	}
}
