package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// P10 cheklovlari (2026-12-06, ko'rib chiqishda): "Document.*" faqat jamg'aruvchi registrda; `<nom>_type` to'qnashuvi.
func TestAnyDocRef_Rules(t *testing.T) {
	doc := &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - {name: title, type: string, length: 20}\n")}
	reg := func(extra string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("kind: register\nname: Debts\ntype: balance\nlock_order: [doc]\ndimensions:\n" +
			"  - {name: doc, type: ref, ref: Document.*}\n" + extra + "resources:\n  - {name: amount, type: decimal, precision: 15, scale: 2}\n")}
	}
	if _, err := LoadFS(fstest.MapFS{"documents/sale.yaml": doc, "registers/debts.yaml": reg("")}, "."); err != nil {
		t.Fatalf("registrda Document.* ruxsat etilgan bo'lishi kerak: %v", err)
	}
	bad := map[string]fstest.MapFS{
		"doc_type": {"documents/sale.yaml": doc, "registers/debts.yaml": reg("  - {name: doc_type, type: string, length: 20}\n")},
		"faqat jamg'aruvchi registr": {"documents/sale.yaml": doc, "catalogs/c.yaml": &fstest.MapFile{Data: []byte(
			"kind: catalog\nname: C\nattributes:\n  - {name: src, type: ref, ref: Document.*}\n")}},
	}
	for want, fs := range bad {
		if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgan edi, olindi %v", want, err)
		}
	}
}
