package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Bosma şakl tugmasi (0.66): nom joriy tilda, tarjima bölmasa `title` ning özi.
func TestUI_PrintTitleTranslated(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		path := filepath.Join(dir, "documents/sale.yaml")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		const title = "    title: Hisob-faktura\n"
		src := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if !strings.Contains(src, title) {
			t.Fatal("sale.yaml: Hisob-faktura topilmadi")
		}
		src = strings.Replace(src, title, title+"    translations: {uz-Cyrl: {title: Чиқим варақаси}}\n", 1)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	sale := a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner, "date": "2026-01-10T09:00:00Z"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "2", "price": "6000.00"}}}})
	p := newPage(t, a.url)
	p.open("/")
	if err := p.eval(`localStorage.setItem("irmoq_lang", "uz-Cyrl")`, nil); err != nil {
		t.Fatal(err)
	}
	p.open("/#/document/Sale/" + sale)
	const text = `[...document.querySelectorAll("a[href*='#/print/Sale/']")].map((e) => e.textContent).join("|")`
	p.until("bosma tugmalar", text+` !== ""`)
	if got := p.str(text); !strings.HasPrefix(got, "Чоп этиш: Чиқим варақаси|Чоп этиш: Nakladnoy|") {
		t.Errorf("bosma tugmalar: %q", got)
	}
}
