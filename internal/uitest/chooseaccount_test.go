package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Hisob maydoni bosilganda hisoblar rejasi oynasi oçiladi (2026-12-31, 1C "План счетов" tanlaş oynasi): guruhlar
// daraxtda, tanlanmaydi; faqat maydon şarti ruxsat bergan hisoblar; kod yoki nom böyiça qidiruv.
func TestUI_ChooseAccount(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		y := `kind: document
name: Policy
synonyms: {ru: "Политика", uz-Cyrl: "Сиёсат", uz-Latn: "Siyosat", en: "Policy"}
header:
  - {name: note, type: string, length: 60, optional: true}
  - name: account
    type: ref
    ref: ChartOfAccounts.Main
    optional: true
    choice_filter: [{in_hierarchy: ["9400"], except: ["9420"]}]
tabular_sections:
  rows:
    - {name: account, type: ref, ref: ChartOfAccounts.Main, optional: true}
`
		if err := os.WriteFile(filepath.Join(dir, "documents", "policy.yaml"), []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	p.open("/#/document/Policy/new")
	acc := `(() => { const l = [...document.querySelectorAll("main label")].find((e) => e.textContent.trim().startsWith(lbl(metaOf("documents", "Policy").header.find((f) => f.name === "account")))); return l && (l.querySelector("select") || l.nextElementSibling?.matches("select") && l.nextElementSibling || l.nextElementSibling?.querySelector("select")); })()`
	const dlg = `document.querySelector(".overlay .choose-account")`
	press := func(el string) string {
		return `(() => { const e = ` + el + `; return !!e && !e.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, cancelable: true, button: 0 })); })()`
	}
	codes := `[...` + dlg + `.querySelectorAll("tbody tr")].map((r) => r.cells[0].textContent.trim() + (r.classList.contains("clickable") ? "" : "*")).join()`

	p.until("röyxat yuklandi", acc+`?.options.length > 1`)
	p.until("bosildi", press(acc))
	p.until("oyna", `!!`+dlg+` && `+dlg+`.querySelector("h2").textContent === metaLbl("charts", "Main") && document.activeElement === `+dlg+`.querySelector("input")`)
	if got := p.str(codes); got != "9400*,9410" && got != "9400*,9410,9430" {
		t.Errorf("9400 guruhi, 9420 siz kutilgandi: %s", got)
	}
	p.until("çeklov aytilgan", dlg+`.textContent.includes(t("chart.only_allowed"))`)
	p.screenshot("dialog")
	p.click("guruh tanlanmaydi", dlg+`.querySelector("tbody tr:not(.clickable) td")`)
	p.until("oyna joyida", `!!`+dlg)
	p.click("9410", dlg+`.querySelector("tbody tr.clickable td")`)
	p.until("tanlandi, fokus maydonda", `!`+dlg+` && `+acc+`.selectedOptions[0].textContent.startsWith("9410 ") && document.activeElement === `+acc)

	// F4 bilan oçiş, tozalaş; Esc faqat oynani yopadi.
	p.until("F4", keyExpr("F4", ""))
	p.click("tozalaş", byText(".choose-account button", `t("sec.clear")`))
	p.until("böş", `!`+dlg+` && `+acc+`.value === ""`)
	p.until("F4", keyExpr("F4", ""))
	p.until("oyna", `!!`+dlg)
	p.until("Esc", keyExpr("Escape", ""))
	p.until("yopildi, qiymat böş", `!`+dlg+` && `+acc+`.value === ""`)

	// Jadval qatorida ham; şartsiz maydonda butun reja, kod yozib Enter.
	p.click("qator qöşiş", `[...document.querySelectorAll("main .card button, main section button")].find((b) => b.offsetParent && /^\+/.test(b.textContent.trim()))`)
	cellSel := `document.querySelector("main .grid.edit tbody select")`
	p.until("katak", cellSel+`?.options.length > 1`)
	p.until("bosildi", press(cellSel))
	p.until("butun reja, çeklov yozuvi yöq", `!!`+dlg+` && `+dlg+`.querySelectorAll("tbody tr.clickable").length > 3 && !`+dlg+`.textContent.includes(t("chart.only_allowed"))`)
	p.fill("kod", dlg+`.querySelector("input")`, "9420")
	p.until("topildi", codes+`.endsWith("9420") && `+dlg+`.querySelectorAll("tbody tr.clickable").length === 1`)
	p.until("Enter", keyExpr("Enter", ""))
	p.until("tanlandi", `!`+dlg+` && `+cellSel+`.selectedOptions[0].textContent.startsWith("9420 ")`)
}
