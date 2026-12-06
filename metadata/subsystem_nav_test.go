package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Menyu, "А" va "Б" variantlari (2026-12-06): important va bir xil nomlar ogohlantirishi.
func TestSubsystem_ImportantAndNameClashes(t *testing.T) {
	fs := fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nsynonyms: {ru: \"Товары\"}\nattributes:\n  - name: title\n    type: string\n")},
		"catalogs/goods.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Goods\nsynonyms: {ru: \"товары \", en: \"Goods\"}\nattributes:\n  - name: title\n    type: string\n")},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\nlock_order: [item]\nsynonyms: {ru: \"Остатки\", en: \"Items\"}\n" +
			"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nresources:\n  - name: qty\n    type: decimal\n    precision: 15\n    scale: 3\n")},
		"subsystems/a.yaml": &fstest.MapFile{Data: []byte("kind: subsystem\nname: A\nimportant: [Register.Stock]\ngroups:\n" +
			"  - name: g\n    items: [Catalog.Items, Catalog.Goods, Register.Stock]\n  - name: h\n    items: [Catalog.Items]\n")},
		"subsystems/b.yaml": &fstest.MapFile{Data: []byte("kind: subsystem\nname: B\ngroups:\n  - name: g\n    items: [Catalog.Items]\n")},
	}
	reg, err := LoadFS(fs, ".")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	a := reg.Subsystems["A"]
	if !a.IsImportant("Register", "Stock") || a.IsImportant("Catalog", "Items") {
		t.Errorf("important = %v", a.Important)
	}
	got := reg.SubsystemNameClashes()
	// Items (ru "Товары") va Goods (ru "товары ") - katta-kichik harf va bo'sh joy farqlanmaydi;
	// Items (en zaxira - identifikator "Items") va Stock (en "Items"). Bir obyekt ikki guruhda - xato emas.
	// B bo'limida bitta element - ogohlantirish yo'q.
	if len(got) != 2 {
		t.Fatalf("clashes = %q", got)
	}
	if !strings.Contains(got[0], "Catalog.Items va Catalog.Goods") || !strings.Contains(got[0], "ru") {
		t.Errorf("1: %q", got[0])
	}
	if !strings.Contains(got[1], "Catalog.Items va Register.Stock") || !strings.Contains(got[1], "(en, uz-Cyrl, uz-Latn)") {
		t.Errorf("2: %q", got[1])
	}

	bad := map[string]string{
		"kind: subsystem\nname: X\nimportant: [Stock]\ngroups:\n  - name: g\n    items: [Catalog.Items]\n":          "Tur.Nom",
		"kind: subsystem\nname: X\nimportant: [Register.Stock]\ngroups:\n  - name: g\n    items: [Catalog.Items]\n": "birorta guruhida yo'q",
	}
	for yaml, want := range bad {
		f := fstest.MapFS{"catalogs/items.yaml": fs["catalogs/items.yaml"], "subsystems/x.yaml": &fstest.MapFile{Data: []byte(yaml)}}
		if _, err := LoadFS(f, "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgandi, olingani %v", want, err)
		}
	}
}

// hide_create (2026-12-07): hujjat "Создать" blokida chiqmaydi; faqat bo'limdagi hujjat, takrorsiz.
func TestSubsystem_HideCreate(t *testing.T) {
	cat := &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")}
	doc := func(n string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("kind: document\nname: " + n + "\nheader:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n")}
	}
	load := func(sub string) (*SchemaRegistry, error) {
		return LoadFS(fstest.MapFS{"catalogs/items.yaml": cat, "documents/sale.yaml": doc("Sale"), "documents/ret.yaml": doc("Ret"),
			"subsystems/s.yaml": &fstest.MapFile{Data: []byte(sub)}}, ".")
	}
	reg, err := load("kind: subsystem\nname: S\nhide_create: [Document.Ret]\ngroups:\n  - name: g\n    items: [Document.Sale, Document.Ret, Catalog.Items]\n")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	if got := reg.Subsystems["S"].HideCreate; len(got) != 1 || got[0] != "Ret" {
		t.Errorf("hide_create = %v", got)
	}
	for sub, want := range map[string]string{
		"kind: subsystem\nname: S\nhide_create: [Catalog.Items]\ngroups:\n  - name: g\n    items: [Catalog.Items]\n":                "Document.Nom",
		"kind: subsystem\nname: S\nhide_create: [Sale]\ngroups:\n  - name: g\n    items: [Document.Sale]\n":                         "Document.Nom",
		"kind: subsystem\nname: S\nhide_create: [Document.Ret]\ngroups:\n  - name: g\n    items: [Document.Sale]\n":                 "birorta guruhida yo'q",
		"kind: subsystem\nname: S\nhide_create: [Document.Sale, Document.Sale]\ngroups:\n  - name: g\n    items: [Document.Sale]\n": "takrorlangan",
	} {
		if _, err := load(sub); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgandi, olingani %v", want, err)
		}
	}
}
