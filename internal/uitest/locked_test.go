package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Foydalanuvçi maydonni köradi, lekin yoza olmaydi (O115): bir roli öqiydi, ikkinçisi yozadi va maydonni yaşiradi. Forma uni
// öçirib körsatadi va yubormaydi - aks holda har saqlaş 403 bölardi.
func TestUI_LockedField(t *testing.T) {
	const fields = `  - {name: title, type: string, length: 50}
  - {name: cost, type: int64}
  - {name: kind, type: enum, values: [a, b]}
  - {name: about, type: string, length: 200, format: richtext, optional: true}
`
	a := startAppWith(t, func(dir string) {
		for name, text := range map[string]string{
			"catalogs/locked.yaml": "kind: catalog\nname: LockCat\nattributes:\n" + fields,
			"documents/lockdoc.yaml": "kind: document\nname: LockDoc\nheader:\n" + strings.ReplaceAll(fields, "cost, type: int64", "cost, type: int64, optional: true") + "  - {name: total, type: int64, formula: \"cost * 2\", optional: true}\n" + "form:\n  layout:\n    - group: main\n      items: [{field: title}, {field: cost}, {field: kind, view: radio}, {field: about}, {field: total}]\n" +
				"on_open: |\n  if is_new { set_header({cost: 7}) }\non_change:\n  title: |\n    set_header({cost: 8})\n",
			"roles/lockreader.yaml":    "kind: role\nname: LockReader\npermissions:\n  catalogs: {LockCat: [read]}\n  documents: {LockDoc: [read]}\n",
			"roles/lockmaskclerk.yaml": "kind: role\nname: LockClerk\npermissions:\n  catalogs: {LockCat: [read, write]}\n  documents: {LockDoc: [read, write]}\nhidden_fields:\n  catalogs: {LockCat: [cost, kind, about]}\n  documents: {LockDoc: [cost, kind, about]}\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	rec := map[string]any{"title": "eski", "cost": 777, "kind": "a", "about": "<b>matn</b>"}
	cat := "/catalogs/LockCat/" + a.create("/catalogs/LockCat", rec)
	doc := "/documents/LockDoc/" + a.create("/documents/LockDoc", map[string]any{"header": rec})
	tokens := a.users([][2]string{{"boss", "admin"}, {"clerk", "LockReader,LockClerk"}})

	p := newPage(t, a.url)
	p.expectError("401")
	p.open("/")
	if err := p.eval(fmt.Sprintf(`(localStorage.setItem("irmoq_token", %s), localStorage.setItem("irmoq_lang", "uz-Cyrl"))`, js(tokens["clerk"])), nil); err != nil {
		t.Fatal(err)
	}
	p.open("/#/")
	for _, c := range []struct{ kind, obj, hash string }{
		{"catalogs", "LockCat", "/#/catalog/LockCat/" + filepath.Base(cat)},
		{"documents", "LockDoc", "/#/document/LockDoc/" + filepath.Base(doc)},
	} {
		p.open(c.hash)
		title := field(c.kind, c.obj, "title")
		p.until(c.obj+" formasi", title+`?.value === "eski"`)
		open := p.str(`String([...document.querySelectorAll("main form input, main form select, main form textarea, main .card input, main .card select, main .card [contenteditable=true], main .rich-btn")]
		  .filter((e) => e.offsetParent && !e.disabled && e.type !== "datetime-local").length)`)
		if cost := p.str(`String(` + field(c.kind, c.obj, "cost") + `?.value)`); open != "1" || cost != "777" {
			t.Errorf("%s: oçiq maydonlar %s ta (kutilgan 1 - title), cost=%s", c.obj, open, cost)
		}
		p.screenshot(c.obj)
		p.fill("nomi", title, "yangi")
		p.do(`(document.querySelector("#toast").textContent = "")`)
		p.click("saqlaş", `[...document.querySelectorAll("main button")].find((b) => b.offsetParent && b.textContent.trim().startsWith(t("common.save")))`)
		p.until(c.obj+" saqlandi", `document.querySelector("#toast").textContent.includes(t("common.saved"))`)
	}
	// Yangi hujjat va nusxa: skript qöygan qiymat yuborilmaydi, şuning uçun formada ham körinmaydi va formulaga kirmaydi.
	cost, total := "String("+field("documents", "LockDoc", "cost")+"?.value)", "String("+field("documents", "LockDoc", "total")+"?.value)"
	p.open("/#/document/LockDoc/new")
	p.until("yangi forma", field("documents", "LockDoc", "title"))
	p.fill("nomi", field("documents", "LockDoc", "title"), "a")
	p.tab()
	p.settle()
	p.settle()
	if c, s := p.str(cost), p.str(total); c != "" || s != "" && s != "0" {
		t.Errorf("yangi hujjat: cost=%q total=%q", c, s)
	}
	var m map[string]any
	a.as(tokens["boss"], cat, &m)
	var d struct{ Header map[string]any }
	a.as(tokens["boss"], doc, &d)
	for what, got := range map[string]map[string]any{"element": m, "hujjat": d.Header} {
		if s := fmt.Sprint(got["title"], got["cost"], got["kind"], got["about"]); s != fmt.Sprint("yangi", 777, "a", "<b>matn</b>") {
			t.Errorf("%s: %s", what, s)
		}
	}
}
