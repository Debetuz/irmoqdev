package uitest

import "testing"

// Ekran öqigiç uçun har maydonning nomi bor (O193): yorliq yonidagi katakda turgani uçun brauzer uni maydonga bog'lamasdi, sotuv
// hujjatida sakkizta maydon "tahrirlaş" deb öqilardi. Qidiruv örnak matni (placeholder) nom hisoblanmaydi.
func TestUI_FieldNames(t *testing.T) {
	a, _ := savdoApp(t)
	p := savdoPage(t, a)
	unnamed := `[...document.querySelectorAll("main input:not([type=hidden]), main select, main textarea, main [contenteditable=true]")]
	  .filter((e) => e.offsetParent && !e.getAttribute("aria-label") && !e.getAttribute("aria-labelledby") && !(e.labels && e.labels.length && e.labels[0].textContent.trim()) && !e.title)
	  .map((e) => e.outerHTML.slice(0, 120)).join("\n")`
	for _, path := range []string{"/#/document/Sale/new", "/#/catalog/Items/new", "/#/catalog/Counterparties/new"} {
		p.open(path)
		p.until("forma: "+path, `document.querySelector("main form, main .doc-form")`)
		if bad := p.str(unnamed); bad != "" {
			t.Errorf("%s: nomsiz maydonlar:\n%s", path, bad)
		}
	}
}
