package uitest

import "testing"

// «Gaça» sanasining oxirgi soniyasi (Codex 7-qism, 3-topilma): 23:59:59.5 dagi hujjat ham şu kunniki - jurnal qatori, pastdagi
// jami va hujjat röyxatida bor; keyingi kunning 00:00:00 i esa yöq.
func TestUI_JournalLastSecondOfDay(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		writeJournal(t, dir, "AllDocs", "documents: [Receipt, Sale]\nperiod: all\nsummary: {register: Stock, resource: quantity}\n")
	})
	r := a.seed()
	for _, date := range []string{"2026-01-10T23:59:59Z", "2026-01-10T23:59:59.500Z", "2026-01-11T00:00:00Z"} {
		id := a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner, "date": date},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "10.00"}}}})
		a.call("POST", "/documents/Receipt/"+id+"/post", map[string]any{}, nil)
	}
	p := newPage(t, a.url)
	rows := func(n string) string { return `document.querySelectorAll("main .grid tbody tr").length === ` + n }
	setTo := func(day string) string {
		return `(() => { const e = document.querySelectorAll("main .list-filter input[type=date]")[1]; if (!e) return false;
		  e.value = ` + js(day) + `; e.dispatchEvent(new Event("change", { bubbles: true })); return true; })()`
	}
	p.open("/#/journal/AllDocs")
	p.until("hammasi", rows("3"))
	p.until("gaça 10-yanvar", setTo("2026-01-10"))
	p.until("jurnalda ikki hujjat va jami 2", rows("2")+` && [...document.querySelectorAll("main .jsum-cell b")].map((e) => e.textContent.trim()).join() === "0,2,0,2"`)

	p.open("/#/document/Receipt")
	p.until("hammasi (röyxat)", rows("3"))
	p.until("gaça 10-yanvar (röyxat)", setTo("2026-01-10"))
	p.until("röyxatda ikki hujjat", rows("2"))
}
