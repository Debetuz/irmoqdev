package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Ötkazilmaydigan hujjat (0.59, A4): ötkaziş tugmalari ham, "Qoralama" belgisi ham yöq; boşqa hujjatlar avvalgidek.
func TestUI_NotPostable(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		files := map[string]string{"documents/memo.yaml": "kind: document\nname: Memo\nsynonyms: {uz-Cyrl: \"Хизмат хати\"}\nnumbering: {prefix: \"M-\", length: 4}\n" +
			"header:\n  - {name: note, type: string, length: 50, synonyms: {uz-Cyrl: \"Мазмун\"}}\n"}
		for name, text := range errSchema {
			files[name] = text
		}
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	memo := a.create("/documents/Memo", map[string]any{"header": map[string]any{"note": "Birinçi", "date": "2026-01-01T10:00:00Z"}})
	a.create("/documents/Memo", map[string]any{"header": map[string]any{"note": "Ikkinçi", "date": "2026-01-02T10:00:00Z"}})
	p := newPage(t, a.url)
	p.open("/")
	if err := p.eval(`localStorage.setItem("irmoq_lang", "uz-Cyrl")`, nil); err != nil {
		t.Fatal(err)
	}
	const (
		cmds     = `[...document.querySelectorAll("main [data-cmd]")].filter((e) => e.offsetParent).map((e) => e.dataset.cmd).filter((c) => ["save", "post", "post_close", "unpost", "mark"].includes(c)).join(" ")`
		draft    = `String(document.querySelector("main").innerText.includes(t("status.draft")))`
		counters = `[...document.querySelectorAll("main .doc-counter-label")].map((e) => e.textContent).join("|")`
		boxes    = `String(document.querySelectorAll('main table input[type="checkbox"]').length)`
	)
	check := func(what, expr, want string) {
		t.Helper()
		if got := p.str(expr); got != want {
			t.Errorf("%s: %q, kutilgan %q", what, got, want)
		}
	}

	p.open("/#/")
	p.open("/")
	p.open("/#/document/Memo")
	p.until("röyxat", `i18n.lang === "uz-Cyrl" && document.querySelectorAll("main tbody tr .row-act-btn").length === 2`)
	check("röyxatda qoralama", draft, "false")
	check("sanagiçlar", counters, p.str(`t("doc.filter_all")`))
	check("belgilaş ustuni", boxes, "0")
	p.click("qator menyusi", `document.querySelector("main tbody tr .row-act-btn")`)
	p.until("menyu", `document.querySelector("[role=menu] button, .row-menu button")`)
	check("menyuda ötkaziş", `String([...document.querySelectorAll("[role=menu] button, .row-menu button")].some((e) => e.textContent.trim() === t("doc.post_action")))`, "false")
	p.screenshot("list")

	p.open("/#/document/Memo/" + memo)
	p.until("forma", `document.querySelector("main input[type=datetime-local]")`)
	check("forma tugmalari", cmds, "save mark")
	check("formada qoralama", draft, "false")
	p.screenshot("form")
	p.click("saqlaş", cmd("save"))
	p.toast("common.saved")

	// API bilan ötkazilgan eski hujjat: holati körinadi va bekor qilsa böladi.
	a.call("POST", "/documents/Memo/"+memo+"/post", map[string]any{}, nil)
	p.open("/#/document/Memo")
	p.until("ötkazilgan körinadi", `document.querySelector("main tbody").innerText.includes(t("status.posted"))`)
	check("qoralama hali ham yöq", `String(document.querySelector("main tbody").innerText.includes(t("status.draft")))`, "false")
	p.open("/#/document/Memo/" + memo)
	p.until("ötkazilgan forma", cmd("unpost"))
	p.click("bekor qiliş", cmd("unpost"))
	p.until("bekor qilindi", `!document.querySelector('main [data-cmd="unpost"]') && document.querySelector("main input[type=datetime-local]")`)

	// Harakat yozadigan hujjat avvalgidek.
	p.open("/#/document/CashOut/new")
	p.until("yangi forma", cmd("post"))
}
