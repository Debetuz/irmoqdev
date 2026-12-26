package uitest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Röyxat tepasi 1C kabi (0.59): yaratiş çapda birinçi, ötkaziş tugmalari doim körinadi, kam işlatiladigani "Yana" da,
// holat faqat sanagiçlarda, filtr özi qöllanadi.
func TestUI_ListHead(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		y := "kind: journal\nname: AllDocs\ndocuments: [Sale, Receipt]\nperiod: month\n"
		if err := os.WriteFile(filepath.Join(dir, "zz_journal.yaml"), []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	for _, date := range []string{"2026-01-10T09:00:00Z", "2026-02-10T09:00:00Z"} {
		a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner, "date": date},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "5", "price": "6000.00"}}}})
	}
	p := newPage(t, a.url)
	rows := func(n string) string {
		return `document.querySelectorAll("main tbody input[type=checkbox]").length === ` + n
	}
	p.open("/#/document/Receipt")
	p.until("röyxat", rows("2"))
	p.until("yaratiş birinçi", `(() => { const b = document.querySelector("main .list-cmd").firstElementChild;
	  return b.matches('a.btn.primary[href="#/document/Receipt/new"]') && b.getBoundingClientRect().left === document.querySelector("main h1").getBoundingClientRect().left; })()`)
	p.until("belgilanmagan - ötkaziş faol emas", `[...document.querySelectorAll(".group-bar button")].length === 2 && [...document.querySelectorAll(".group-bar button")].every((b) => b.disabled && b.offsetHeight)`)
	p.until("holat takrorlanmaydi", `!document.querySelector(".list-filter select") && document.querySelectorAll(".list-filter .doc-counter").length === 3`)
	p.until("kam işlatiladigani yaşirin", `!document.querySelector(".list-cmd .toggle").checkVisibility()`)
	p.screenshot("doc")
	p.click("yana", `document.querySelector(".list-cmd .cmd-more summary")`)
	p.until("menyu", `document.querySelector(".list-cmd .toggle").checkVisibility()`)
	p.until("menyu ekran içida", `(() => { const r = document.querySelector(".list-cmd .cmd-more-list").getBoundingClientRect(); return r.left >= 0 && r.right <= innerWidth; })()`)
	p.screenshot("more")

	// Sana yozilayotganda (yarim qiymat) röyxat yangilanmaydi, maydondan çiqilganda qöllanadi.
	const from = `document.querySelector(".list-filter input[type=date]")`
	p.until("yozilmoqda", `(() => { const e = `+from+`; e.focus(); e.dispatchEvent(new KeyboardEvent("keydown", { key: "2", bubbles: true }));
	  e.value = "2026-02-01"; e.dispatchEvent(new Event("change", { bubbles: true })); return !state.listF.has("document/Receipt"); })()`)
	p.until("çiqildi", `(`+from+`.blur(), true)`)
	p.until("filtr qöllandi", rows("1")+` && `+from+`.value === "2026-02-01"`)
	p.click("tozalaş", byText(".list-filter button", `t("doc.filter_reset")`))
	p.until("hammasi", rows("2"))
	p.until("taqvimdan tanlaş darhol", `(() => { const e = `+from+`; e.value = "2026-02-01"; e.dispatchEvent(new Event("change", { bubbles: true })); return true; })()`)
	p.until("filtr qöllandi (taqvim)", rows("1"))
	p.click("qoralamalar", `document.querySelectorAll(".doc-counter")[2]`)
	p.until("holat va sana birga", rows("1")+` && document.querySelector(".doc-counter.active") === document.querySelectorAll(".doc-counter")[2] && `+from+`.value === "2026-02-01"`)

	p.click("qatorni belgilaş", `document.querySelector("main tbody input[type=checkbox]")`)
	p.click("ötkaziş", byText(".group-bar button", `t("doc.group_post")`))
	p.until("ötkazildi", `!document.getElementById("toast").hidden && document.getElementById("toast").textContent === t("doc.group_ok_post", { n: 1 }) && !document.getElementById("group-result")`)

	first := func(href string) string {
		return `document.querySelector("main .list-cmd").firstElementChild.matches('a.btn[href="` + href + `"]')`
	}
	p.open("/#/catalog/Items")
	p.until("maʼlumotnoma", first("#/catalog/Items/new"))
	p.screenshot("catalog")
	p.open("/#/task/FollowUp")
	p.until("topşiriq", first("#/task/FollowUp/new")+` && document.querySelector(".list-cmd .cmd-more .toggle")`)
	p.screenshot("task")
	p.open("/#/journal/AllDocs")
	p.until("jurnal", first("#/document/Sale/new"))
	p.screenshot("journal")

	// Tor ekranda buyruqlar qatori siğadi (gorizontal aylantiriş yöq), menyu ekrandan çiqib ketmaydi.
	for _, w := range []int{800, 400} {
		if err := p.b.call(context.Background(), p.session, "Emulation.setDeviceMetricsOverride",
			map[string]any{"width": w, "height": 900, "deviceScaleFactor": 1, "mobile": false}, nil); err != nil {
			t.Fatal(err)
		}
		p.open("/#/document/Receipt")
		p.until("röyxat", rows("2")+` || `+rows("1"))
		p.click("yana", `document.querySelector(".list-cmd .cmd-more summary")`)
		p.until(fmt.Sprintf("%d px: menyu va buyruqlar ekranda", w), `[...document.querySelectorAll(".list-cmd > *, .list-cmd .cmd-more-list, .list-filter > *, .list-filter input")].filter((e) => e.offsetWidth).every((e) => {
		  const r = e.getBoundingClientRect(), box = e.closest(".list-filter")?.getBoundingClientRect(); return r.left >= 0 && r.right <= (box ? box.right : innerWidth); })`)
		p.screenshot(fmt.Sprint(w))
	}
}
