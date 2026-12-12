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
			"subsystems/s.yaml": &fstest.MapFile{Data: []byte("kind: subsystem\nname: Sales\ngroups:\n  - {name: g, items: [Document.Sale]}\n")},
			"constants/c.yaml":  &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n" + constants)},
		}
	}
	reg, err := LoadFS(files("  - name: use_chars\n    type: bool\n    default: false\n    feature:\n      section: Sales\n"+
		"      group: {ru: \"Товары\"}\n      help: {ru: \"Учет характеристик\"}\n"+
		"      hides: [Catalog.Chars, Document.Sale.rows.ch, Document.Sale.note]\n  - {name: plain, type: string, length: 5}\n"), ".")
	if err != nil {
		t.Fatal(err)
	}
	fs := reg.Features()
	if len(fs) != 1 || fs[0].Feature.Section != "Sales" || len(fs[0].Feature.Hides) != 3 || fs[0].Feature.Group.Get("ru") != "Товары" {
		t.Fatalf("opsiya: %+v", fs)
	}
	if h := fs[0].Feature.Hides[1]; h.Kind != "Document" || h.Object != "Sale" || h.Section != "rows" || h.Field != "ch" {
		t.Errorf("tabel maydoni: %+v", h)
	}
	for name, c := range map[string]string{
		"bool emas":       "  - name: x\n    type: string\n    length: 5\n    feature: {hides: [Catalog.Chars]}\n",
		"bölim yöq":       "  - name: x\n    type: bool\n    feature: {section: Nope}\n",
		"obyekt yöq":      "  - name: x\n    type: bool\n    feature: {hides: [Catalog.Nope]}\n",
		"majburiy maydon": "  - name: x\n    type: bool\n    feature: {hides: [Document.Sale.total]}\n",
		"maydon yöq":      "  - name: x\n    type: bool\n    feature: {hides: [Document.Sale.rows.nope]}\n",
		"notoğri tur":     "  - name: x\n    type: bool\n    feature: {hides: [Role.X]}\n",
		"register maydon": "  - name: x\n    type: bool\n    feature: {hides: [Register.X.y]}\n",
	} {
		if _, err := LoadFS(files(c), "."); err == nil || !strings.Contains(err.Error(), "Constant.x") {
			t.Errorf("%s: xato kutilgan, olingan: %v", name, err)
		}
	}
}
