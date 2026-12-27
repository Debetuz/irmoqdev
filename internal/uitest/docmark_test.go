package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// «Пометить на удаление» (0.60.1): savolsiz, ötkaziş özi bekor böladi va hujjat röyxatda çizilgan holda qoladi.
func TestUI_DocumentMark(t *testing.T) {
	// Namuna registrida `non_negative` yozilmagan - unda eski tösiq qoladi (AGENTS 57).
	a := startAppWith(t, func(dir string) {
		path := filepath.Join(dir, "registers", "stock.yaml")
		b, err := os.ReadFile(path)
		if err == nil {
			err = os.WriteFile(path, []byte(strings.Replace(string(b), "  - name: quantity", "  - name: quantity\n    non_negative: true", 1)), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	receipt := func(at string) string {
		id := a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner, "date": at},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "10", "price": "4000.00"}}}})
		a.call("POST", "/documents/Receipt/"+id+"/post", map[string]any{}, nil)
		return id
	}
	id := receipt("2026-01-10T09:00:00Z")
	receipt("2026-01-11T09:00:00Z")

	p := newPage(t, a.url)
	p.open("/#/document/Receipt")
	row := func(cls string) string { return `document.querySelectorAll("main tbody tr` + cls + `").length` }
	p.until("röyxat", row("")+` === 2`)
	first := `[...document.querySelectorAll("main tbody tr")].find((e) => e.textContent.includes("10.01.2026"))`
	p.click("qator menyusi", first+`.querySelector(".row-act-btn")`)
	p.click("belgilaş", byText("[role=menu] button, .row-menu button", `t("deletion.mark")`))
	p.until("belgilandi va röyxatda qoldi", row("")+` === 2 && `+row(".deleted")+` === 1`)
	p.until("xabar", `document.body.textContent.includes(t("doc.marked_unposted_toast"))`)
	if len(p.dialog) != 0 {
		t.Errorf("savol çiqdi: %q", p.dialog)
	}
	var h struct {
		Header struct{ Posted, Deleted bool }
	}
	a.call("GET", "/documents/Receipt/"+id, nil, &h)
	if h.Header.Posted || !h.Header.Deleted {
		t.Errorf("hujjat holati: %+v", h.Header)
	}
	counter := func(i string) string {
		return p.str(`document.querySelectorAll(".doc-counter-n")[` + i + `]?.textContent || ""`)
	}
	if got := []string{counter("0"), counter("1"), counter("2"), counter("3")}; got[0] != "2" || got[1] != "1" || got[2] != "0" || got[3] != "1" {
		t.Errorf("sanagiçlar (hammasi, ötkazilgan, qoralama, belgilangan) = %v", got)
	}
	p.screenshot("marked")

	// Yaşiriş tanlovi sahifa qayta oçilganda ham eslanadi.
	menu := `document.querySelector("main .cmd-more summary")`
	p.click("yana", menu)
	p.click("belgilanganlarni yaşiriş", `document.querySelector("main .toggle input")`)
	p.until("yaşirildi", row("")+` === 1`)
	if err := p.eval(`location.reload()`, nil); err != nil {
		t.Fatal(err)
	}
	p.until("qayta oçilganda ham yaşirin", `document.querySelectorAll(".doc-counter-n")[0]?.textContent === "1" && `+row("")+` === 1`)

	// Hujjat formasida ham savolsiz.
	p.open("/#/document/Receipt")
	p.click("ikkinçi hujjat", `document.querySelector("main tbody tr td:nth-child(2)")`)
	mark := byText("main button", `t("deletion.mark")`)
	p.until("forma", mark)
	p.click("formada belgilaş", mark)
	p.until("belgi olib taşlaş tugmasi", byText("main button", `t("deletion.unmark")`))
	if len(p.dialog) != 0 {
		t.Errorf("formada savol çiqdi: %q", p.dialog)
	}
}

// Hujjat tugmalari tartibi (0.60.1): ötkaziş, saqlaş, ötkazib yopiş - hammasi çapda, belgi öngda.
func TestUI_DocumentButtonOrder(t *testing.T) {
	a := startAppWith(t, formActions(t, "top"))
	r := a.seed()
	id := a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner, "date": "2026-01-10T09:00:00Z"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "2", "price": "6000.00"}}}})
	p := newPage(t, a.url)
	p.open("/#/document/Sale/" + id)
	bar := `document.querySelector("main .top-actions")`
	p.until("tugmalar", bar+`?.children.length > 3`)
	got := p.str(`[...` + bar + `.children].map((e) => e.classList.contains("spacer") ? "|" : e.textContent).join(", ")`)
	want := p.str(`[t("doc.save_and_post"), t("common.save"), t("doc.post_and_close"), ...metaOf("documents", "Sale").form_commands.map(lbl), "|", t("deletion.mark")].join(", ")`)
	if got != want {
		t.Errorf("tartib = %q, kutilgan %q", got, want)
	}
	p.screenshot("order")
}
