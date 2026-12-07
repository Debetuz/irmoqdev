package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

func helpFS(extra map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{
		"catalogs/items.yaml":            &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"documents/sale.yaml":            &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\n")},
		"help/index.ru.md":               &fstest.MapFile{Data: []byte("\ufeff# Руководство\n")},
		"help/index.en.md":               &fstest.MapFile{Data: []byte("# Guide\n")},
		"help/documents/sale.uz-Latn.md": &fstest.MapFile{Data: []byte("# Sotuv\n")},
		"help/catalogs/Items.ru.md":      &fstest.MapFile{Data: []byte("# Товары\n")},
	}
	for p, s := range extra {
		fsys[p] = &fstest.MapFile{Data: []byte(s)}
	}
	return fsys
}

func TestHelp_Collect(t *testing.T) {
	reg, err := LoadFS(helpFS(nil), ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.HelpWarnings) != 0 {
		t.Fatalf("ogohlantirish kutilmagan: %v", reg.HelpWarnings)
	}
	idx := reg.Help[HelpIndexKey]
	if idx["ru"] != "# Руководство\n" {
		t.Errorf("BOM olib tashlanmagan yoki matn noto'g'ri: %q", idx["ru"])
	}
	// Obyekt nomi katta-kichik harfdan qat'i nazar sxemadagi nomga keltiriladi.
	if reg.Help["documents/Sale"]["uz-Latn"] != "# Sotuv\n" {
		t.Errorf("documents/Sale: %v", reg.Help["documents/Sale"])
	}
	if reg.Help["catalogs/Items"] == nil {
		t.Errorf("catalogs/Items yo'q: %v", reg.Help)
	}
}

func TestHelp_LangFallback(t *testing.T) {
	h := HelpText{"ru": "ru", "en": "en", "uz-Cyrl": "cyr"}
	cases := map[string]string{"uz-Cyrl": "uz-Cyrl", "uz-Latn": "en", "de": "en"}
	for lang, want := range cases {
		if got, _ := h.For(lang); got != want {
			t.Errorf("For(%s) = %s, kutilgan %s", lang, got, want)
		}
	}
	if got, _ := (HelpText{"ru": "x"}).For("uz-Latn"); got != "ru" {
		t.Errorf("ru zaxirasi: %s", got)
	}
	if got, _ := (HelpText{"uz-Cyrl": "x", "kk": "y"}).For("en"); got != "kk" {
		t.Errorf("alifbo bo'yicha birinchisi kutilgan: %s", got)
	}
	if got, text := (HelpText{}).For("ru"); got != "" || text != "" {
		t.Errorf("bo'sh yordam: %q %q", got, text)
	}
}

func TestHelp_Warnings(t *testing.T) {
	reg, err := LoadFS(helpFS(map[string]string{
		"help/readme.md":               "x",
		"help/index.RU_x.md":           "x",
		"help/widgets/Sale.ru.md":      "x",
		"help/documents/Missing.ru.md": "x",
		"help/documents/Sale.md":       "x",
		"help/documents/Sale.ru.txt":   "x",
		"help/catalogs/Items.ru.md":    strings.Repeat("a", HelpMaxSize+1),
	}), ".")
	if err != nil {
		t.Fatalf("yordam xatosi sxemani to'xtatmasligi kerak: %v", err)
	}
	all := strings.Join(reg.HelpWarnings, "\n")
	for _, want := range []string{"help/readme.md", "help/index.RU_x.md", "help/widgets", "Missing", "help/documents/Sale.md",
		"help/documents/Sale.ru.txt", "juda katta"} {
		if !strings.Contains(all, want) {
			t.Errorf("ogohlantirishda %q yo'q:\n%s", want, all)
		}
	}
	if reg.Help["catalogs/Items"] != nil {
		t.Errorf("juda katta fayl qabul qilinmasligi kerak")
	}
	if reg.Help["documents/Sale"]["uz-Latn"] == "" {
		t.Errorf("to'g'ri fayllar o'qilishi kerak")
	}
}

func TestHelp_NotInSchemaVersion(t *testing.T) {
	a, err := LoadFS(helpFS(nil), ".")
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadFS(helpFS(map[string]string{"help/index.ru.md": "# Boshqa matn\n", "help/documents/Sale.ru.md": "x"}), ".")
	if err != nil {
		t.Fatal(err)
	}
	if a.Version != b.Version {
		t.Errorf("yordam matni sxema versiyasini o'zgartirmasligi kerak: %s != %s", a.Version, b.Version)
	}
}

func TestHelp_PathAndLang(t *testing.T) {
	if HelpPath(HelpIndexKey, "ru") != "help/index.ru.md" || HelpPath("documents/Sale", "uz-Latn") != "help/documents/Sale.uz-Latn.md" {
		t.Error("HelpPath")
	}
	for _, l := range []string{"ru", "uz-Cyrl", "uz-Latn", "en", "kk"} {
		if !ValidHelpLang(l) {
			t.Errorf("%s yaroqli bo'lishi kerak", l)
		}
	}
	for _, l := range []string{"", "RU", "r", "../x", "uz_Latn"} {
		if ValidHelpLang(l) {
			t.Errorf("%q yaroqsiz bo'lishi kerak", l)
		}
	}
}
