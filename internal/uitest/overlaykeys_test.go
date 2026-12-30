package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// keyExpr - klaviş hodisasi fokusdagi elementga (extra - ", ctrlKey: true" kabi).
func keyExpr(k, extra string) string {
	return `(document.activeElement.dispatchEvent(new KeyboardEvent("keydown", { key: ` + js(k) + `, bubbles: true, cancelable: true` + extra + ` })), true)`
}

const settle = `new Promise((r) => setTimeout(() => r(true), 400))`

// Tölov oynasi ustida qidiruv oçiq bölsa (Ctrl+K), Enter va Esc qidiruvga tegişli: pul ötkazilmaydi, tölov oynasi qoladi.
func TestUI_PosPayUnderSearch(t *testing.T) {
	a, p := posApp(t)
	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.posAdd("Olma", "1")
	p.posTotal("25000")
	p.click("tölov", posPay)
	p.until("tölov oynasi", `!!`+posDialog)
	p.until("qidiruv", keyExpr("k", ", ctrlKey: true")+` && !!searchPalette`)
	p.fill("yöq narsa", `document.querySelector(".search-overlay input")`, "qqzzqq")
	p.until("natija yöq", settle)
	p.until("Enter", keyExpr("Enter", ""))
	p.until("Ctrl+Enter", keyExpr("Enter", ", ctrlKey: true"))
	p.until("kutildi", settle)
	var docs []map[string]any
	a.call("GET", "/documents/PosReceipt", nil, &docs)
	if len(docs) != 0 {
		t.Fatalf("qidiruvda bosilgan Enter çek ötkazdi: %v", docs)
	}
	p.until("tölov oynasi joyida", `!!`+posDialog+` && !!searchPalette`)
	p.until("Esc", keyExpr("Escape", ""))
	p.until("faqat qidiruv yopildi", `!searchPalette && !!`+posDialog)

	// Qidiruvsiz Enter avvalgidek tölaydi.
	p.until("Enter", `(document.querySelector(".pos-pay-in").focus(), `+keyExpr("Enter", "")+`)`)
	p.until("çek ötdi", `document.querySelector(".pos-status .alert.ok")?.textContent.includes(t("pos.done"))`)
}

// Qidiruvda Ctrl+Enter natijani oçadi, orqadagi hujjatni ötkazmaydi.
func TestUI_SearchCtrlEnterKeepsDocument(t *testing.T) {
	a := startApp(t)
	id := a.receiptID(a.seed(), "3", false)
	p := newPage(t, a.url)
	p.open("/#/document/Receipt/" + id)
	p.until("forma", `!!document.querySelector('main [data-hotkey="post"]')`)
	p.until("yozuvlar kuzatiladi", `(() => { window.writes = []; const f = window.fetch; window.fetch = (u, o) => { if (o && o.method && o.method !== "GET") writes.push(o.method + " " + u); return f(u, o); }; return true; })()`)
	p.until("qidiruv", `(openSearchPalette(), !!searchPalette)`)
	p.fill("menyu", `document.querySelector(".search-overlay input")`, "a")
	p.until("natija", `document.querySelectorAll(".search-overlay .search-item").length > 0`)
	p.until("Ctrl+Enter", keyExpr("Enter", ", ctrlKey: true"))
	p.until("qidiruv yopildi", `!searchPalette`)
	p.until("kutildi", settle)
	if w := p.str(`writes.filter((x) => !x.endsWith("/editing")).join(", ")`); w != "" /* editing - sahifadan çiqişda tahrir belgisi yeçiladi */ {
		t.Fatalf("orqadagi hujjat yozildi: %s", w)
	}

	// Qidiruvsiz Ctrl+Enter avvalgidek yozadi va ötkazadi.
	p.until("formaga qaytiş", `(location.hash = "#/document/Receipt/`+id+`", true)`)
	p.until("forma", `!!document.querySelector('main [data-hotkey="post"]')`)
	p.until("Ctrl+Enter", keyExpr("Enter", ", ctrlKey: true"))
	p.until("ötdi", `writes.some((x) => x.endsWith("/post"))`)
}

// Tarix va tobelik oynalari: boşqa sahifada qolmaydi, keç kelgan javob u yerda oyna oçmaydi, ustidagi qidiruvning Esc'i ularni yopmaydi.
func TestUI_HistoryWindowLeavesPage(t *testing.T) {
	a := startApp(t)
	id := a.receiptID(a.seed(), "3", false)
	p := newPage(t, a.url)
	const overlays = `document.querySelectorAll(".overlay").length`
	form := func() {
		t.Helper()
		p.open("/#/document/Receipt/" + id)
		p.until("forma", `!!document.querySelector('main [data-hotkey="post"]')`)
	}
	leave := func() {
		t.Helper()
		p.until("röyxatga", `(location.hash = "#/document/Receipt", true)`)
		p.until("röyxat", `document.querySelectorAll("main tbody tr").length === 1`)
	}
	open := map[string]string{
		"tarix":   `(historyButton("document", "Receipt", ` + js(id) + `).click(), true)`,
		"tobelik": `(showStructure("Receipt", ` + js(id) + `), true)`,
	}
	for _, what := range []string{"tarix", "tobelik"} {
		form()
		p.until(what, open[what])
		p.until(what+" oçildi", overlays+` === 1`)
		p.until("qidiruv", `(openSearchPalette(), !!searchPalette)`)
		p.until("Esc", keyExpr("Escape", ""))
		p.until("kutildi", settle)
		if got := p.str(`[!searchPalette, ` + overlays + `].join()`); got != "true,1" {
			t.Errorf("%s: Esc qidiruv bilan birga oynani ham yopdi: %s", what, got)
		}
		form()
		p.until(what, open[what])
		p.until(what+" oçildi", overlays+` === 1`)
		leave()
		if got := p.str(overlays); got != "0" {
			t.Errorf("%s: oyna boşqa sahifada qoldi", what)
		}

		form()
		p.until("javob uşlandi", `(() => { const f = window.fetch; window.fetch = async (u, o) => { if (/history|structure/.test(String(u))) { window.asked = true; await new Promise((ok) => { window.release = ok; }); } return f(u, o); }; return true; })()`)
		p.until(what, open[what])
		p.until("söraldi", `!!window.asked`)
		leave()
		p.until("keç javob", `(release(), true)`)
		p.until("kutildi", settle)
		if got := p.str(overlays); got != "0" {
			t.Errorf("%s: keç javob boşqa sahifada oyna oçdi", what)
		}
	}
}

// «Yana» menyusi: ikki joyli tugmalarda buyruq bir marta, oynadan keyin fokus menyuga qaytadi, masştabda ham ekran içida.
func TestUI_MoreMenu(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		formActions(t, "both")(dir)
		f := filepath.Join(dir, "documents", "receipt.yaml")
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		b = append(b, []byte("\ncommand_panel: {more: [post_close, moves, history]}\n")...)
		if err := os.WriteFile(f, b, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	draft, posted := a.receiptID(r, "3", false), a.receiptID(r, "10", true)
	const menu = `[...document.querySelectorAll("main details.cmd-more")].find((e) => e.querySelector('[data-cmd="history"]'))`
	p := newPage(t, a.url)
	p.open("/#/document/Receipt/" + draft)
	p.until("menyu", `!!`+menu)
	if n := p.str(menu + `.querySelectorAll('[data-cmd="post_close"]').length`); n != "1" {
		t.Errorf("«Ötkaziş va yopiş» menyuda %s marta", n)
	}

	p.open("/#/document/Receipt/" + posted)
	p.until("menyu", `!!`+menu+`?.querySelector('[data-cmd="moves"]')`)
	p.click("Yana", menu+`.querySelector("summary")`)
	p.click("Дт/Кт", menu+`.querySelector('[data-cmd="moves"]')`)
	p.until("oyna", `document.querySelectorAll(".moves-dialog [role=tab]").length === 2`)
	p.until("Esc", keyExpr("Escape", ""))
	p.until("yopildi", `!document.querySelector(".moves-dialog")`)
	if got := p.str(`document.activeElement === ` + menu + `.querySelector("summary")`); got != "true" {
		t.Errorf("fokus menyuga qaytmadi: %s", p.str(`document.activeElement.outerHTML.slice(0, 80)`))
	}

	// Menyu çap çetda: masştab 70, 100 va 150% da röyxatning çap çeti ekranda.
	for _, zoom := range []string{"70", "100", "150"} {
		p.until("masştab", `(setZoom(`+zoom+`), true)`)
		p.until("çapga", `(() => { const m = `+menu+`; m.open = false; m.style.cssText = "position:fixed;left:0;top:200px"; return true; })()`)
		p.until("yopildi", settle)
		p.until("oçildi", `(`+menu+`.open = true)`)
		p.until("joylaşdi", settle)
		if left := p.str(`Math.round(` + menu + `.querySelector(".cmd-more-list").getBoundingClientRect().left)`); left != "8" {
			t.Errorf("masştab %s%%: menyuning çap çeti %s, 8 bölişi kerak", zoom, left)
		}
	}
	p.do(`setZoom(100)`)
}

// Harakatlar oynasida Tab yiğilgan bölimga (summary) ham yetadi.
func TestUI_MovementsTabStops(t *testing.T) {
	a := startApp(t)
	id := a.receiptID(a.seed(), "10", true)
	p := newPage(t, a.url)
	p.open("/#/document/Receipt/" + id)
	p.click("Дт/Кт", `document.querySelector('main [data-cmd="moves"]')`)
	p.until("oyna", `document.querySelectorAll(".moves-dialog [role=tab]").length === 2`)
	p.until("oxirida yiğilgan bölim", `(() => { document.querySelector(".moves-body").append(h("details", null, h("summary", null, "x"))); return true; })()`)
	p.until("Shift+Tab birinçidan oxirgiga", `(document.querySelector(".moves-dialog .icon-btn").focus(), `+keyExpr("Tab", ", shiftKey: true")+`)`)
	if got := p.str(`document.activeElement.tagName`); got != "SUMMARY" {
		t.Errorf("fokus: %s, SUMMARY bölişi kerak", got)
	}
}
