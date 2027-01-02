package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Dastur nomi (app.yaml `synonyms`) foydalanuvçining tilida ham, inglizça ham yozilmagan bölişi mumkin: oyna oçiladi va bor tildagi
// nomni körsatadi (O207). Ilgari sahifa xatosiz "Yuklanmoqda" da qolib ketardi.
func TestUI_AppNameOtherLang(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "zz_app.yaml"), []byte("kind: app\nsynonyms: {uz-Latn: \"Dökon - savdo\"}\nversion: \"1.2.3\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	p.open("/#/catalog/Items")
	p.until("til", `(i18n.lang === "ru" || (localStorage.setItem("irmoq_lang", "ru"), location.reload(), false))`)
	p.until("sahifa oçildi", `document.querySelector("main h1")`)
	if got := p.str(`document.getElementById("version").textContent`); !strings.HasPrefix(got, "Dökon 1.2.3 ") {
		t.Errorf("yuqoridagi nom: %q, \"Dökon 1.2.3\" kutilgandi", got)
	}
	p.do(`showAbout()`)
	p.until("dastur haqida", `document.querySelector(".about-dialog")?.textContent.includes("Dökon - savdo (1.2.3)")`)
}
