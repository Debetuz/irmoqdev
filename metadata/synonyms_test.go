package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Sinonimlar (2026-09-19): tilma-til ko'rinadigan nomlar; identifikator o'zgarmaydi.

const synCatalog = `kind: catalog
name: Items
synonyms: {ru: Товары, uz-Latn: Tovarlar, en: Items}
attributes:
  - name: title
    type: string
    length: 100
    synonyms: {ru: Наименование, uz-Latn: Nomi}
`

const synDocument = `kind: document
name: Sale
synonyms:
  ru: Продажа
  uz-Cyrl: Сотув
header:
  - name: customer
    type: string
    length: 50
    synonyms: {ru: Покупатель}
tabular_sections:
  rows:
    - name: item
      type: string
      length: 50
section_synonyms:
  rows: {ru: Товары, uz-Latn: Tovarlar}
`

func synSchema(t *testing.T, doc string) (*SchemaRegistry, error) {
	t.Helper()
	return LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(synCatalog)},
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(doc)},
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(`kind: register
name: Stock
type: balance
synonyms: {ru: Остатки}
dimensions:
  - name: item
    type: string
    length: 50
resources:
  - name: quantity
    type: decimal
    precision: 18
    scale: 3
    synonyms: {ru: Количество, en: Quantity}
lock_order: [item]
`)},
		"reports/r.yaml":    &fstest.MapFile{Data: []byte("kind: report\nname: R\nsource: Register.Stock\nsynonyms: {ru: Остатки по товарам}\n")},
		"dashboards/d.yaml": &fstest.MapFile{Data: []byte("kind: dashboard\nname: D\nsynonyms: {ru: Панель}\nwidgets:\n  - report: R\n")},
	}, ".")
}

func TestLoadFS_Synonyms(t *testing.T) {
	reg, err := synSchema(t, synDocument)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	c := reg.Catalogs["Items"]
	if c.Synonyms["ru"] != "Товары" || c.Synonyms["uz-Latn"] != "Tovarlar" {
		t.Errorf("Catalog.Synonyms: %v", c.Synonyms)
	}
	if f, _ := c.Attr("title"); f.Synonyms["ru"] != "Наименование" {
		t.Errorf("maydon sinonimi: %v", f.Synonyms)
	}
	d := reg.Documents["Sale"]
	if d.Synonyms["uz-Cyrl"] != "Сотув" {
		t.Errorf("Document.Synonyms: %v", d.Synonyms)
	}
	if h, _ := d.Header("customer"); h.Synonyms["ru"] != "Покупатель" {
		t.Errorf("sarlavha maydoni sinonimi: %v", h.Synonyms)
	}
	if d.SectionSynonyms["rows"]["ru"] != "Товары" {
		t.Errorf("SectionSynonyms: %v", d.SectionSynonyms)
	}
	if reg.Registers["Stock"].Synonyms["ru"] != "Остатки" {
		t.Error("Register.Synonyms")
	}
	if f, _ := reg.Registers["Stock"].Res("quantity"); f.Synonyms["en"] != "Quantity" {
		t.Error("resurs sinonimi")
	}
	if reg.Reports["R"].Synonyms["ru"] != "Остатки по товарам" || reg.Dashboards["D"].Synonyms["ru"] != "Панель" {
		t.Error("Report/Dashboard sinonimlari")
	}
}

func TestLocalizedString_GetFallsBackToEnglish(t *testing.T) {
	ls := LocalizedString{"ru": "Товары", "en": "Items"}
	if ls.Get("ru") != "Товары" || ls.Get("uz-Latn") != "Items" {
		t.Errorf("zanjir til -> en: %q %q", ls.Get("ru"), ls.Get("uz-Latn"))
	}
	if (LocalizedString{"ru": "x"}).Get("en") != "" {
		t.Error("en ham yo'q bo'lsa bo'sh qaytishi kerak (chaqiruvchi identifikatorga tushadi)")
	}
}

func TestLoadFS_Synonyms_Validation(t *testing.T) {
	cases := []struct{ name, extra, want string }{
		{"noto'g'ri til", "synonyms: {\"ru RU\": x}\n", "til belgisi noto'g'ri"},
		{"bo'sh matn", "synonyms: {ru: \"\"}\n", "bo'sh"},
		{"uzun matn", "synonyms: {ru: \"" + strings.Repeat("я", 201) + "\"}\n", "juda uzun"},
		{"noma'lum tabel qismi", "section_synonyms:\n  zzz: {ru: Х}\n", "bunday tabel qismi yo'q"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// `synonyms:` kaliti ustki qatlamda takrorlanmasligi uchun oddiy hujjatga qo'shiladi.
			doc := "kind: document\nname: Sale\n" + c.extra + "header:\n  - name: customer\n    type: string\n    length: 50\ntabular_sections:\n  rows:\n    - name: item\n      type: string\n      length: 50\n"
			_, err := synSchema(t, doc)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("xato %q kutilgandi, olingani: %v", c.want, err)
			}
		})
	}
}

func TestLoadFS_Synonyms_NoneDeclared(t *testing.T) {
	reg, err := LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 10\n")}}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	c := reg.Catalogs["Items"]
	f, _ := c.Attr("title")
	if c.Synonyms != nil || f.Synonyms != nil {
		t.Error("sinonimsiz obyektda Synonyms nil bo'lishi kerak (pay-as-you-go)")
	}
}

const synEnumDoc = `kind: document
name: Sale
states: [draft, approved]
state_synonyms:
  draft: {ru: Черновик, en: Draft}
header:
  - name: kind
    type: enum
    values: [retail, wholesale]
    value_synonyms:
      retail: {ru: Розница, uz-Latn: Chakana, en: Retail}
`

func TestLoadFS_ValueAndStateSynonyms(t *testing.T) {
	reg, err := synSchema(t, synEnumDoc)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	d := reg.Documents["Sale"]
	if d.StateSynonyms["draft"].Get("ru") != "Черновик" || d.StateSynonyms["draft"].Get("uz-Latn") != "Draft" {
		t.Errorf("StateSynonyms: %v", d.StateSynonyms)
	}
	if _, ok := d.StateSynonyms["approved"]; ok {
		t.Error("e'lon qilinmagan holat sinonimi paydo bo'lmasligi kerak")
	}
	f, _ := d.Header("kind")
	if f.ValueSynonyms["retail"].Get("uz-Latn") != "Chakana" {
		t.Errorf("ValueSynonyms: %v", f.ValueSynonyms)
	}
}

func TestLoadFS_ValueAndStateSynonyms_Validation(t *testing.T) {
	cases := []struct{ name, doc, want string }{
		{"noma'lum holat", "kind: document\nname: Sale\nstates: [draft]\nstate_synonyms:\n  zzz: {ru: Х}\nheader:\n  - name: c\n    type: string\n    length: 5\n", "bunday holat yo'q"},
		{"holatlarsiz", "kind: document\nname: Sale\nstate_synonyms:\n  draft: {ru: Х}\nheader:\n  - name: c\n    type: string\n    length: 5\n", "bunday holat yo'q"},
		{"noma'lum qiymat", "kind: document\nname: Sale\nheader:\n  - name: k\n    type: enum\n    values: [a]\n    value_synonyms:\n      b: {ru: Х}\n", "bunday enum qiymati yo'q"},
		{"enum emas", "kind: document\nname: Sale\nheader:\n  - name: k\n    type: string\n    length: 5\n    value_synonyms:\n      b: {ru: Х}\n", "faqat type: enum uchun"},
		{"noto'g'ri til", "kind: document\nname: Sale\nstates: [draft]\nstate_synonyms:\n  draft: {\"ru RU\": Х}\nheader:\n  - name: c\n    type: string\n    length: 5\n", "til belgisi noto'g'ri"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := synSchema(t, c.doc)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("xato %q kutilgandi, olingani: %v", c.want, err)
			}
		})
	}
}
