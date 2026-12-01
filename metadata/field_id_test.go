package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// FieldDef.ID (`id:`, 2026-09-26) — ustuvor identifikator, storage
// migratsiyasi uchun. Bu yerda faqat sintaksis/validatsiya tekshiriladi.

func TestLoadFS_FieldID(t *testing.T) {
	reg, err := LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(`kind: catalog
name: Items
attributes:
  - name: title
    id: title-2026
    type: string
    length: 50
  - name: price
    type: decimal
    precision: 18
    scale: 2
`)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	f, ok := reg.Catalogs["Items"].Attr("title")
	if !ok || f.ID != "title-2026" {
		t.Errorf("title.ID = %q", f.ID)
	}
	f2, _ := reg.Catalogs["Items"].Attr("price")
	if f2.ID != "" {
		t.Errorf("price.ID bo'sh bo'lishi kerak (id berilmagan): %q", f2.ID)
	}
}

func TestLoadFS_FieldID_Validation(t *testing.T) {
	schema := func(idA, idB string) string {
		return "kind: catalog\nname: Items\nattributes:\n" +
			"  - name: a\n    id: \"" + idA + "\"\n    type: string\n    length: 10\n" +
			"  - name: b\n    id: \"" + idB + "\"\n    type: string\n    length: 10\n"
	}
	for _, c := range []struct{ a, b, want string }{
		{"bad id", "y", "faqat lotin harf/raqam/tire"},
		{"x", "x", "takrorlanmoqda"},
		{strings.Repeat("a", 200), "y", "juda uzun"},
	} {
		_, err := LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(schema(c.a, c.b))}}, ".")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("a=%q b=%q: xato %v, %q kutilgandi", c.a, c.b, err, c.want)
		}
	}
	// ID'siz maydonlar (bo'sh) cheksiz ko'p bo'lishi mumkin — takrorlanish tekshirilmaydi.
	if _, err := LoadFS(fstest.MapFS{"catalogs/items.yaml": &fstest.MapFile{Data: []byte(
		"kind: catalog\nname: Items\nattributes:\n  - name: a\n    type: string\n    length: 10\n  - name: b\n    type: string\n    length: 10\n")}}, "."); err != nil {
		t.Errorf("id'siz maydonlar xato bermasligi kerak: %v", err)
	}
}
