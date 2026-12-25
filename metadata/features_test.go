package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Funksional opsiyalar (2026-12-12): bool konstantadagi `feature:` bölimi va uning tekşiruvi.
func TestFeatures(t *testing.T) {
	files := func(constants string) fstest.MapFS {
		return fstest.MapFS{
			"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Chars\nattributes:\n  - {name: title, type: string, length: 50}\n")},
			"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n" +
				"  - {name: note, type: string, length: 20, optional: true}\n  - {name: total, type: string, length: 20}\n" +
				"tabular_sections:\n  rows:\n    - {name: ch, type: ref, ref: Catalog.Chars, optional: true}\n    - {name: qty, type: decimal, precision: 10, scale: 2}\n")},
			"subsystems/s.yaml":            &fstest.MapFile{Data: []byte("kind: subsystem\nname: Sales\ngroups:\n  - {name: g, items: [Document.Sale]}\n")},
			"registers/r.yaml":             &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\nlock_order: [ch]\ndimensions:\n  - {name: ch, type: ref, ref: Catalog.Chars}\nresources:\n  - {name: quantity, type: decimal, precision: 10, scale: 2}\n")},
			"reports/r.yaml":               &fstest.MapFile{Data: []byte("kind: report\nname: Left\nsource: Register.Stock\ncolumns: [ch, quantity]\n")},
			"information_registers/a.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: ByDoc\nperiodic: true\nrecorder: true\ndimensions:\n  - {name: ch, type: ref, ref: Catalog.Chars}\nfields:\n  - {name: v, type: string, length: 5}\n")},
			"information_registers/b.yaml": &fstest.MapFile{Data: []byte("kind: information_register\nname: ByHand\nperiodic: true\ndimensions:\n  - {name: ch, type: ref, ref: Catalog.Chars}\nfields:\n  - {name: v, type: string, length: 5}\n")},
			"constants/c.yaml":             &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n" + constants)},
		}
	}
	reg, err := LoadFS(files("  - name: use_chars\n    type: bool\n    default: false\n    feature:\n      section: Sales\n"+
		"      group: {ru: \"Товары\"}\n      help: {ru: \"Учет характеристик\"}\n"+
		"      hides: [Catalog.Chars, Document.Sale.rows.ch, Document.Sale.note, Register.Stock.ch, Report.Left.ch, InformationRegister.ByDoc.ch]\n  - {name: plain, type: string, length: 5}\n"), ".")
	if err != nil {
		t.Fatal(err)
	}
	fs := reg.Features()
	if len(fs) != 1 || fs[0].Feature.Section != "Sales" || len(fs[0].Feature.Hides) != 6 || fs[0].Feature.Group.Get("ru") != "Товары" {
		t.Fatalf("opsiya: %+v", fs)
	}
	if h := fs[0].Feature.Hides[1]; h.Kind != "Document" || h.Object != "Sale" || h.Section != "rows" || h.Field != "ch" {
		t.Errorf("tabel maydoni: %+v", h)
	}
	for name, c := range map[string]string{
		"bool emas":                     "  - name: x\n    type: string\n    length: 5\n    feature: {hides: [Catalog.Chars]}\n",
		"bölim yöq":                     "  - name: x\n    type: bool\n    feature: {section: Nope}\n",
		"obyekt yöq":                    "  - name: x\n    type: bool\n    feature: {hides: [Catalog.Nope]}\n",
		"majburiy maydon":               "  - name: x\n    type: bool\n    feature: {hides: [Document.Sale.total]}\n",
		"maydon yöq":                    "  - name: x\n    type: bool\n    feature: {hides: [Document.Sale.rows.nope]}\n",
		"notoğri tur":                   "  - name: x\n    type: bool\n    feature: {hides: [Role.X]}\n",
		"register yöq":                  "  - name: x\n    type: bool\n    feature: {hides: [Register.X.y]}\n",
		"ölçov yöq":                     "  - name: x\n    type: bool\n    feature: {hides: [Register.Stock.quantity]}\n",
		"ustun yöq":                     "  - name: x\n    type: bool\n    feature: {hides: [Report.Left.nope]}\n",
		"maʼlumot registri maydoni yöq": "  - name: x\n    type: bool\n    feature: {hides: [InformationRegister.ByDoc.nope]}\n",
		"qölda yoziladigan registr":     "  - name: x\n    type: bool\n    feature: {hides: [InformationRegister.ByHand.ch]}\n",
		"işlov maydoni":                 "  - name: x\n    type: bool\n    feature: {hides: [Dashboard.X.y]}\n",
	} {
		if _, err := LoadFS(files(c), "."); err == nil || !strings.Contains(err.Error(), "Constant.x") {
			t.Errorf("%s: xato kutilgan, olingan: %v", name, err)
		}
	}
}
