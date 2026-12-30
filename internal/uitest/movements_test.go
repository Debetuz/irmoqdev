package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// "Дт/Кт" tugmasi (2026-12-30): röyxatda bitta belgilangan hujjat, qator menyusi va ötkazilgan hujjat formasidan harakatlar
// oynasi oçiladi, provodkalar birinçi vkladkada. Provodkani öqiş huquqi yöq odamda tugma "Harakatlar", provodka esa oynada yöq.
func TestUI_MovementsWindow(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		for name, perms := range map[string]string{
			"stock": "  registers:\n    Stock: [read]\n",
			"blind": "",
		} {
			y := "kind: role\nname: " + name + "\npermissions:\n  documents:\n    Receipt: [read]\n  catalogs:\n    \"*\": [read]\n" + perms
			if err := os.WriteFile(filepath.Join(dir, "roles", "zz_"+name+".yaml"), []byte(y), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	r := a.seed()
	receipt := func(qty string, post bool) string {
		id := a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": qty, "price": "4000.00"}}}})
		if post {
			a.call("POST", "/documents/Receipt/"+id+"/post", map[string]any{}, nil)
		}
		return id
	}
	posted, draft := receipt("10", true), receipt("3", false)
	const (
		btn    = `document.querySelector('main [data-cmd="moves"]')`
		dialog = `document.querySelector(".moves-dialog")`
		tabs   = `[...document.querySelectorAll(".moves-dialog [role=tab]")]`
		pane   = `[...document.querySelectorAll(".moves-dialog [role=tabpanel]")].filter((e) => !e.hidden)`
	)
	tick := func(id string) string { // belgilaş katakçasi: qatorni hujjat raqamidan topadi
		return fmt.Sprintf(`(() => { const n = window.__num[%s]; return [...document.querySelectorAll("main tbody tr")].find((e) => e.textContent.includes(n))?.querySelector("input[type=checkbox]"); })()`, js(id))
	}
	p := newPage(t, a.url)
	list := func() {
		t.Helper()
		p.open("/#/document/Receipt")
		p.until("röyxat", `document.querySelectorAll("main tbody tr").length === 2`)
		p.until("raqamlar", `(async () => { const l = await api("GET", "/api/v1/documents/Receipt"); window.__num = Object.fromEntries(l.map((d) => [d.id, d.number])); return l.length === 2; })()`)
	}

	// 1. Röyxat: belgilanmaguniça faol emas; bitta - oçiladi; ikkita - yana faol emas.
	list()
	p.until("belgisiz faol emas", btn+`.disabled && `+btn+`.title === t("doc.moves_hint") && `+btn+`.textContent === t("doc.dt") + t("doc.kt")`)
	p.click("ötkazilgani", tick(posted))
	p.until("faol", `!`+btn+`.disabled`)
	p.screenshot("list")
	p.click("Дт/Кт", btn)
	p.until("oynada provodka birinçi", tabs+`.length === 2 && `+tabs+`[0].textContent === lbl(metaOf("ledgers", "Journal")) + " (1)" && `+tabs+`[0].classList.contains("active")`)
	p.until("provodka summasi va raqam", pane+`.length === 1 && `+pane+`[0].textContent.replace(/\s/g, "").includes("40000") && `+dialog+`.querySelector("h2").textContent.includes(window.__num[`+js(posted)+`])`)
	p.screenshot("dialog")
	p.click("registr", tabs+`[1]`)
	p.until("registr harakati", pane+`.length === 1 && `+pane+`[0].textContent.includes("Olma")`)
	p.until("Esc yopadi", `(document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })), !`+dialog+`)`)
	p.click("ikkinçisi", tick(draft))
	p.until("ikkitada faol emas", btn+`.disabled`)

	// 2. Qoralama: oyna oçiladi, "harakat yöq".
	p.click("ötkazilganini olib taşlaş", tick(posted))
	p.click("Дт/Кт", btn)
	p.until("harakat yöq", dialog+`?.textContent.includes(t("doc.no_movements")) && !`+tabs+`.length`)
	p.click("yopiş", `document.querySelector(".moves-dialog .icon-btn")`)
	p.until("yopildi", `!`+dialog)

	// 3. Qator menyusi: faqat ötkazilganda.
	item := func(key string) string { return byText("[role=menuitem]", `t(`+js(key)+`)`) }
	p.click("qoralama ⋯", tick(draft)+`.closest("tr").querySelector(".row-act-btn")`)
	p.until("qoralamada yöq", `!!`+item("history.title")+` && !`+item("doc.effects"))
	p.until("menyu yopildi", `(document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })), !openRowMenu)`)
	p.click("ötkazilgani ⋯", tick(posted)+`.closest("tr").querySelector(".row-act-btn")`)
	p.click("menyu bandi", item("doc.effects"))
	p.until("menyudan oçildi", tabs+`.length === 2`)

	// 4. Forma: ötkazilganda bor, qoralamada yöq. Belgilar (effect-chip) ham joyida.
	p.open("/#/document/Receipt/" + posted)
	p.until("formada", `!!`+btn+` && document.querySelectorAll("main .effect-chip").length === 2`)
	p.click("Дт/Кт", btn)
	p.until("formadan oçildi", tabs+`.length === 2`)
	p.open("/#/document/Receipt/" + draft)
	p.until("qoralama formasi", `!!`+cmd("list")+` && !`+btn)

	p.open("/#/document/Receipt/" + posted)
	p.until("forma qayta", `!!`+btn)
	p.screenshot("form")

	// 5. Huquq: provodkasiz odam va heç narsa körmaydigan odam.
	tokens := a.users([][2]string{{"boss", "admin"}, {"omborçi", "stock"}, {"kuzatuvçi", "blind"}})
	p.expectError("401", "403")
	as := func(name string) {
		t.Helper()
		if err := p.eval(`(localStorage.setItem("irmoq_token", `+js(tokens[name])+`), null)`, nil); err != nil {
			t.Fatal(err)
		}
		p.open("/?" + tokens[name][:6] + "#/document/Receipt/" + posted)
	}
	as("omborçi")
	p.until("söz bilan", btn+`?.textContent === t("reg.movements")`)
	p.click("Harakatlar", btn)
	p.until("faqat registr", tabs+`.length === 1 && `+tabs+`[0].textContent.includes(lbl(metaOf("registers", "Stock")))`)
	as("kuzatuvçi")
	p.until("tugma yöq", `!!`+cmd("list")+` && !`+btn)
}

// Provodkani öqiydigan, lekin hisoblar rejasiga huquqi yöq odam: harakat körinadi, hisob örnida qisqa ID, forma ham oçiladi.
func TestUI_MovementsWithoutChart(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		y := "kind: role\nname: ledger_only\npermissions:\n  documents:\n    Receipt: [read]\n  accounting_registers:\n    Journal: [read]\n"
		if err := os.WriteFile(filepath.Join(dir, "roles", "zz_ledger.yaml"), []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	id := a.receiptID(a.seed(), "10", true)
	tokens := a.users([][2]string{{"boss", "admin"}, {"auditor", "ledger_only"}})
	p := newPage(t, a.url)
	p.expectError("401", "403")
	p.open("/")
	if err := p.eval(`(localStorage.setItem("irmoq_token", `+js(tokens["auditor"])+`), null)`, nil); err != nil {
		t.Fatal(err)
	}
	p.open("/?a#/document/Receipt")
	p.until("röyxat", `document.querySelectorAll("main tbody tr").length === 1`)
	p.until("oyna", `(showMovements(metaOf("documents", "Receipt"), `+js(id)+`, "x"), true)`)
	p.until("provodka", `document.querySelectorAll(".moves-dialog [role=tab]").length === 1 && document.querySelector(".moves-dialog").textContent.replace(/\s/g, "").includes("40000")`)
}

// Buyruqlar paneli dizayneri jonli formadagi hamma tugmani röyxatga qöşadi: sxema ularning kalitini taniydi, saqlaş xatosiz.
func TestUI_CommandPanelDesignerSave(t *testing.T) {
	a := startApp(t)
	a.receiptID(a.seed(), "10", true)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt", `document.querySelectorAll("#tree .tl").length > 5`)
	p.until("dizayner", `(openCmdPanelDesigner("document", "Receipt"), true)`)
	p.until("jonli forma", `!!(cp && cp.frame && cp.frame.contentDocument?.querySelector('main [data-cmd="moves"]'))`)
	p.until("nomlar", `cp.cmds.every((c) => c.label && !c.label.startsWith("cfg.")) && cp.cmds.some((c) => c.key === "moves") && cp.cmds.some((c) => c.key === "post_close")`)
	p.until("yaşiriş va saqlaş", `(async () => { cp.hidden.add("moves"); await cpSave(); return !cp.dirty; })()`)
	a.fileHas("documents/receipt.yaml", "moves")
	if len(p.dialog) > 0 {
		t.Fatalf("saqlaş rad etildi: %v", p.dialog)
	}
}
