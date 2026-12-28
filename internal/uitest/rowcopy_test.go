package uitest

import "testing"

// Qator menyusidagi «Nusxa» (Codex 7-qism, 1-topilma): forma bir marta çiziladi va töldirilgan holda oçiladi. Avval ikki
// marta çizilardi: birinçisi nusxani olib, ikkinçisi böş forma körsatardi. Hujjat röyxati va jurnal bir xil.
func TestUI_RowMenuCopy(t *testing.T) {
	a := startAppWith(t, func(dir string) { writeJournal(t, dir, "AllDocs", "documents: [Sale, Receipt]\nperiod: all\n") })
	r := a.seed()
	a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner, "date": "2026-01-10T09:00:00Z"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "7", "price": "4000.00"}}}})
	p := newPage(t, a.url)
	for _, path := range []string{"/#/document/Receipt", "/#/journal/AllDocs"} {
		p.open(path)
		p.click(path+": qator menyusi", `document.querySelector("main .grid tbody .row-act-btn")`)
		p.until("formalar sanaladi", `(() => { window.formOrig ||= documentForm; window.forms = 0; documentForm = (...x) => { window.forms++; return formOrig(...x); }; return true; })()`)
		p.click(path+": nusxa", byText(`[role=menuitem]`, `t("doc.copy")`))
		p.until(path+": nusxa töldirilgan holda oçildi", `location.hash === "#/document/Receipt/new" && (() => {
		  const v = [...document.querySelectorAll("main .doc-form input")].map((e) => e.value); return ["Bozor MCHJ", "Olma", "7"].every((x) => v.includes(x)); })()`)
		p.until(path+": forma bir marta çizildi", `window.forms === 1`)
	}
}
