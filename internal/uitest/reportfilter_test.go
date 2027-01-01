package uitest

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hisobot otborida maydon şarti (O127): şart va qiymat tanlanadi, sozlamada, havolada va Excel'da saqlanadi; guruh tanlansa
// içidagilar olinadi; eski saqlangan qiymat eski körinişda ketadi.
func TestUI_ReportFilterConditions(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		for f, s := range map[string]string{
			"catalogs/goods.yaml": "kind: catalog\nname: Goods\nhierarchical: true\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: price, type: decimal, precision: 15, scale: 2, optional: true}\n" +
				"  - {name: kind, type: enum, values: [a, b], optional: true}\n  - {name: since, type: timestamp, optional: true}\n",
			"reports/goods_list.yaml": "kind: report\nname: GoodsList\nsource: Catalog.Goods\ncolumns: [title, price, kind]\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(f)), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	type m = map[string]any
	top := a.create("/catalogs/Goods", m{"title": "Ichimlik", "is_group": true})
	sub := a.create("/catalogs/Goods", m{"title": "Sharbat", "is_group": true, "parent": top})
	a.create("/catalogs/Goods", m{"title": "Olma sharbati", "parent": sub, "price": "9.50", "kind": "a", "since": "2026-01-01T00:00:00Z"})
	a.create("/catalogs/Goods", m{"title": "Suv", "parent": top, "price": "10.00", "kind": "b"})
	a.create("/catalogs/Goods", m{"title": "Non", "price": "3.00"})

	p := newPage(t, a.url)
	rows := `[...document.querySelectorAll("main section.flush table tbody tr")].map((r) => r.cells[0].textContent).sort().join()`
	cond := func(f string) string { return `document.querySelector('main [data-cond="` + f + `"]')` }
	op := func(f, v string) {
		t.Helper()
		p.do(`((s) => { s.value = ` + js(v) + `; s.dispatchEvent(new Event("change", { bubbles: true })); })(` + cond(f) + `.querySelector(".cond-op"))`)
	}
	show := func(what, want string) {
		t.Helper()
		p.do(`window.sent = []`)
		p.click(what, byText("main button", `t("common.show")`))
		p.until(what+": sörov", `window.sent.length > 0`)
		p.until(what+": "+want, rows+` === `+js(want))
	}
	watch := func() {
		t.Helper()
		p.do(`(() => { if (window.sent) return; window.sent = []; const f = window.fetch; window.fetch = (u, o) => { if (String(u).includes("/reports/GoodsList")) window.sent.push(decodeURIComponent(String(u))); return f(u, o); }; })()`)
	}
	sent := func() string { t.Helper(); return p.str(`window.sent[window.sent.length - 1]`) }

	p.open("/#/report/GoodsList")
	watch()
	p.until("hammasi", rows+` === "Ichimlik,Non,Olma sharbati,Sharbat,Suv"`)

	// Guruh tanlovda körinadi va tanlansa içidagilar (iççi guruhdagilar ham) çiqadi.
	p.fill("guruh", cond("parent")+`.querySelector(".ref-text")`, "Ichim")
	p.until("guruh topildi", `[...document.querySelectorAll("main .ref-item.ref-group")].some((x) => x.textContent === "Ichimlik")`)
	p.do(`document.querySelector("main .ref-item.ref-group").dispatchEvent(new MouseEvent("mousedown", { bubbles: true }))`)
	show("guruh içidagilar", "Olma sharbati,Sharbat,Suv")
	if got := sent(); !strings.Contains(got, "parent__eq="+top) {
		t.Errorf("guruh şarti: %s", got)
	}
	// Ikkinçi şart: narx.
	op("price", "gt")
	p.fill("narx", cond("price")+`.querySelector(".cond-value input")`, "9.6")
	show("narx ham", "Suv")
	p.screenshot("two")

	// Röyxat: birinçisi Enter bilan, oxirgisi qöşilmasdan ham olinadi.
	p.do(`location.hash = "#/report/SalesByCustomer"`)
	p.until("boşqa hisobot", `!document.querySelector('main [data-cond="price"]')`)
	p.do(`location.hash = "#/report/GoodsList"`)
	p.until("yana", rows+` === "Ichimlik,Non,Olma sharbati,Sharbat,Suv"`)
	op("title", "in")
	in := cond("title") + `.querySelector(".cond-add input")`
	p.fill("birinçi", in, "Non")
	p.do(in + `.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }))`)
	p.until("belgi", cond("title")+`.querySelectorAll(".cond-chip").length === 1 && `+in+`.value === ""`)
	p.fill("ikkinçi", in, "Suv")
	show("röyxat", "Non,Suv")
	op("kind", "ne")
	p.do(`((s) => { s.value = "b"; s.dispatchEvent(new Event("change", { bubbles: true })); })(` + cond("kind") + `.querySelector(".cond-value select"))`)
	show("teng emas: böşi ham bor", "Non")
	p.screenshot("list")

	// Sozlama saqlanadi va sahifa qayta oçilganda şartlar joyida; Excel ham şu şart bilan.
	p.click("sozlaş", `[...document.querySelectorAll("main button")].find((b) => b.textContent.includes(t("report.setup")))`)
	p.click("saqlaş", byText("main button", `t("report.setup_save")`))
	p.until("saqlandi", `document.body.textContent.includes(t("common.saved"))`)
	p.open("/#/report/SalesByCustomer")
	p.open("/#/report/GoodsList")
	p.until("qayta", rows+` === "Non" && `+cond("title")+`.querySelectorAll(".cond-chip").length === 2 && `+cond("kind")+`.querySelector(".cond-op").value === "ne"`)
	watch()
	p.do(`URL.createObjectURL = () => "data:,"`)
	p.click("Excel", byText("main button", `t("report.xlsx")`))
	p.until("Excel sörovi", `window.sent.some((u) => u.includes("format=xlsx") && u.includes("title__in=Non\nSuv") && u.includes("kind__ne=b"))`)

	// Havoladagi şart saqlangan sozlamaning şu maydondagi şartini almaştiradi; bitta maydonga ikki şart ham sig'adi.
	p.open("/#/report/SalesByCustomer")
	p.open("/#/report/GoodsList?title__has=s&title__ne=Suv&kind__filled=true")
	p.until("havola", rows+` === "Olma sharbati" && document.querySelectorAll('main [data-cond="title"]').length === 2`)

	// Eski saqlangan sozlama: qiymat eski körinişda ketadi; özgartirilsa - yangiça.
	req, _ := http.NewRequest(http.MethodPut, a.url+"/api/v1/settings/user/report/GoodsList", strings.NewReader(`{"filters":{"parent":"`+top+`","price":"10"}}`))
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode >= 300 {
		t.Fatalf("sozlama: %v %v", resp, err)
	}
	p.open("/#/report/SalesByCustomer")
	p.open("/#/report/GoodsList")
	p.until("eski", rows+` === "Suv"`)
	watch()
	show("eski", "Suv")
	if got := sent(); !strings.Contains(got, "parent="+top) || !strings.Contains(got, "price=10") {
		t.Errorf("eski şart: %s", got)
	}
	p.fill("narx", cond("price")+`.querySelector(".cond-value input")`, "3")
	op("parent", "empty")
	show("özgardi", "Non")
	if got := sent(); !strings.Contains(got, "parent__empty=true") || !strings.Contains(got, "price__eq=3") {
		t.Errorf("özgargan şart: %s", got)
	}
	// Ixtiyoriy sana: böş.
	op("parent", "filled")
	op("price", "filled")
	p.do(`((s) => { s.value = "empty"; s.dispatchEvent(new Event("change", { bubbles: true })); })(document.querySelector("main .filter-range .cond-op"))`)
	show("sanasi böş", "Suv")
	p.screenshot("empty")
}
