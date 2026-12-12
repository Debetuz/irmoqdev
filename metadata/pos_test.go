package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

const posItems = "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"
const posBarcodes = "kind: information_register\nname: Barcodes\nperiodic: false\ndimensions:\n  - {name: barcode, type: string, length: 40}\nfields:\n  - {name: item, type: ref, ref: Catalog.Items}\n"

func posDoc(pos string) string {
	return `kind: document
name: Receipt
header:
  - {name: cash, type: decimal, precision: 15, scale: 2}
  - {name: total, type: decimal, precision: 15, scale: 2}
  - {name: note, type: string, length: 20, optional: true}
tabular_sections:
  rows:
    - {name: item, type: ref, ref: Catalog.Items}
    - {name: quantity, type: decimal, precision: 15, scale: 3}
    - {name: price, type: decimal, precision: 15, scale: 2}
    - {name: amount, type: decimal, precision: 15, scale: 2}
print_forms:
  - {name: receipt, title: Чек, fields: [cash]}
` + pos + "\n"
}

func loadPos(t *testing.T, pos string) (*SchemaRegistry, error) {
	t.Helper()
	return LoadFS(fstest.MapFS{
		"catalogs/items.yaml":                 &fstest.MapFile{Data: []byte(posItems)},
		"information_registers/barcodes.yaml": &fstest.MapFile{Data: []byte(posBarcodes)},
		"documents/receipt.yaml":              &fstest.MapFile{Data: []byte(posDoc(pos))},
	}, ".")
}

func TestPos_OK(t *testing.T) {
	reg, err := loadPos(t, `pos:
  section: rows
  item: item
  quantity: quantity
  price: price
  amount: amount
  total: total
  payments: [cash]
  head: [note]
  barcode: {register: Barcodes, code: barcode, item: item}
  print: receipt`)
	if err != nil {
		t.Fatal(err)
	}
	p := reg.Documents["Receipt"].Pos
	if p == nil || p.Barcode == nil || p.Barcode.Register != "Barcodes" || p.Print != "receipt" || len(p.Payments) != 1 {
		t.Fatalf("pos: %+v", p)
	}
}

func TestPos_Validation(t *testing.T) {
	cases := []struct{ pos, want string }{
		{"pos: {section: lines, item: item, quantity: quantity, payments: [cash]}", "tabel qismi"},
		{"pos: {section: rows, quantity: quantity, payments: [cash]}", "pos.item majburiy"},
		{"pos: {section: rows, item: price, quantity: quantity, payments: [cash]}", "turi ref"},
		{"pos: {section: rows, item: item, quantity: item, payments: [cash]}", "turi decimal"},
		{"pos: {section: rows, item: item, quantity: quantity}", "tölov maydoni"},
		{"pos: {section: rows, item: item, quantity: quantity, payments: [note]}", "decimal maydon"},
		{"pos: {section: rows, item: item, quantity: quantity, payments: [cash], total: note}", "pos.total"},
		{"pos: {section: rows, item: item, quantity: quantity, payments: [cash], head: [nope]}", "sarlavha maydoni emas"},
		{"pos: {section: rows, item: item, quantity: quantity, payments: [cash], print: nope}", "bosma şakl"},
		{"pos: {section: rows, item: item, quantity: quantity, payments: [cash], barcode: {register: Nope, code: barcode, item: item}}", "registri \"Nope\" yo'q"},
		{"pos: {section: rows, item: item, quantity: quantity, payments: [cash], barcode: {register: Barcodes, code: item, item: item}}", "matn maydon"},
		{"pos: {section: rows, item: item, quantity: quantity, payments: [cash], barcode: {register: Barcodes, code: barcode}}", "hammasi kerak"},
	}
	for _, c := range cases {
		_, err := loadPos(t, c.pos)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s:\n  xato %v\n  (%q kutilgan)", c.pos, err, c.want)
		}
	}
}
