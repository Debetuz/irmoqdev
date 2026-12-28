package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Jurnal hujjat röyxati kabi (2026-12-28): `period: all` da oçilganda hamma hujjat körinadi, qatorda öng tugma va "⋯"
// hujjat röyxatidagi menyuni oçadi - amal qatorning öz hujjat turiga bajariladi.
func TestUI_JournalRowMenu(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		y := "kind: journal\nname: AllDocs\ndocuments: [Sale, Receipt]\nperiod: all\n"
		if err := os.WriteFile(filepath.Join(dir, "zz_journal.yaml"), []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	rows := map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "5", "price": "6000.00"}}}
	rec := a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner, "date": "2026-01-10T09:00:00Z"}, "sections": rows})
	a.call("POST", "/documents/Receipt/"+rec+"/post", map[string]any{}, nil)
	a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner, "date": "2026-02-10T09:00:00Z"}, "sections": rows})

	p := newPage(t, a.url)
	row := func(doc string) string {
		return `[...document.querySelectorAll("main .journal-grid tbody tr")].find((x) => x.textContent.includes(lbl(metaOf("documents", ` + js(doc) + `))))`
	}
	rightClick := func(el string) string {
		return `(() => { const e = ` + el + `; if (!e) return false; const b = e.getBoundingClientRect();
		  return !e.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: b.left + 200, clientY: b.top + 5 })); })()`
	}
	item := func(key string) string { return byText(`[role=menuitem]`, `t(`+js(key)+`)`) }

	p.open("/#/journal/AllDocs")
	p.until("eski sanali hujjatlar körinadi", `document.querySelectorAll("main .journal-grid tbody tr").length === 2`)
	p.until("davr maydonlari bor va böş", `(() => { const d = [...document.querySelectorAll("main .list-filter input[type=date]")]; return d.length === 2 && d.every((x) => !x.value); })()`)
	p.until("öng tugma", rightClick(row("Receipt")+`?.children[2]`))
	p.until("menyu", item("view.open")+` && `+item("doc.unpost")+` && `+item("doc.copy")+` && `+item("history.title")+` && `+item("deletion.mark"))
	p.screenshot("menu")
	p.click("ötkazişni bekor qiliş", item("doc.unpost"))
	p.until("kirim qoralamada", `(async () => !(await api("GET", "/api/v1/documents/Receipt/`+rec+`")).posted)()`)

	p.until("jurnal yangilandi", `!openRowMenu && !!`+row("Receipt"))
	p.click("uç nuqta", row("Sale")+`.querySelector(".row-act-btn")`)
	p.until("qoralama menyusi", item("doc.post_action")+` && !`+item("doc.unpost"))
	p.click("oçiş", item("view.open"))
	p.until("sotuv oçildi", `location.hash.startsWith("#/document/Sale/")`)
}
