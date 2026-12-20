package main

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

func TestNonNegativeHint(t *testing.T) {
	load := func(res string) *metadata.SchemaRegistry {
		t.Helper()
		reg, err := metadata.LoadFS(fstest.MapFS{
			"catalogs/items.yaml":  &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
			"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nlock_order: [item]\nresources:\n" + res)},
			"registers/sales.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Sales\ntype: turnover\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")},
		}, ".")
		if err != nil {
			t.Fatal(err)
		}
		return reg
	}
	var b bytes.Buffer
	nonNegativeHint(&b, load("  - {name: quantity, type: decimal, precision: 18, scale: 3}\n"))
	if out := b.String(); !strings.Contains(out, "Stock.quantity") || strings.Contains(out, "Sales") {
		t.Fatalf("eʼlonsiz qoldiq resursi körsatilmadi (yoki aylanma registr körsatildi): %q", out)
	}
	for _, v := range []string{"true", "false"} {
		b.Reset()
		nonNegativeHint(&b, load("  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: "+v+"}\n"))
		if b.Len() != 0 {
			t.Errorf("non_negative: %s eʼlon qilingan, maslahat çiqmasligi kerak: %q", v, b.String())
		}
	}
}
