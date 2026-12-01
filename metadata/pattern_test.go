package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

func loadCatalogYAML(t *testing.T, attrs string) (*SchemaRegistry, error) {
	t.Helper()
	fsys := fstest.MapFS{"catalogs/c.yaml": {Data: []byte("kind: catalog\nname: C\nattributes:\n" + attrs)}}
	return LoadFS(fsys, ".")
}

// B61: pattern - anchorli RE2 ifoda, faqat string; xato matni tillar bo'yicha.
func TestFieldPattern(t *testing.T) {
	reg, err := loadCatalogYAML(t, `  - name: tin
    type: string
    length: 20
    pattern: "^([0-9]{9}|[0-9]{14})?$"
    pattern_message: {ru: "ИНН - 9 цифр", uz-Latn: "STIR - 9 raqam"}
  - name: code
    type: string
    length: 10
    optional: true
    pattern: "^[A-Z]{3}$"
`)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := reg.Catalog("C")
	tin, _ := c.Attr("tin")
	code, _ := c.Attr("code")
	for v, ok := range map[string]bool{"123456789": true, "12345678901234": true, "": true, "1": false, "12345678a": false, "1234567890": false, "123456789\n": false} {
		if err := tin.CheckPattern(v); (err == nil) != ok {
			t.Errorf("tin %q: %v", v, err)
		}
	}
	if err := tin.CheckPattern("1"); err == nil || !strings.Contains(err.Error(), "STIR - 9 raqam") {
		t.Errorf("xato matni: %v", err)
	}
	if code.CheckPattern("") != nil || code.CheckPattern("UZS") != nil || code.CheckPattern("uzs") == nil {
		t.Error("ixtiyoriy maydon: bo'sh o'tadi, format tekshiriladi")
	}

	for name, attrs := range map[string]string{
		"anchorsiz":     "  - {name: a, type: string, length: 9, pattern: \"[0-9]+\"}\n",
		"oxiri yo'q":    "  - {name: a, type: string, length: 9, pattern: \"^[0-9]+\"}\n",
		"qochirilgan $": "  - {name: a, type: string, length: 9, pattern: \"^[0-9]+\\$\"}\n",
		"noto'g'ri":     "  - {name: a, type: string, length: 9, pattern: \"^[0-9+$\"}\n",
		"son maydon":    "  - {name: a, type: int, pattern: \"^1$\"}\n",
		"xabar o'zi":    "  - {name: a, type: string, length: 9, pattern_message: {ru: \"x\"}}\n",
		"orqaga havola": "  - {name: a, type: string, length: 9, pattern: \"^(a)\\1$\"}\n",
	} {
		if _, err := loadCatalogYAML(t, attrs); err == nil {
			t.Errorf("%s: rad etilishi kerak edi", name)
		}
	}
}
