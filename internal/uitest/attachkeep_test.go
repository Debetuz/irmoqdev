package uitest

import "testing"

// Ötkazilgan hujjatda fayl qöşiş tugmasi bor, öçiriş tugmasi yöq; qoralamada ikkalasi ham bor (O135).
func TestUI_PostedAttachmentsKept(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	id := a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner, "date": "2026-01-10T09:00:00Z"},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "4000.00"}}}})
	p := newPage(t, a.url)
	p.open("/#/document/Receipt/" + id)
	p.until("bölim va jonli oqim", `live.connectedOnce && !!document.querySelector(".attachments input[type=file]")`)
	p.eval(`(async () => { const f = new FormData(); f.append("file", new Blob(["x"]), "asos.txt");
		await fetch("/api/v1/documents/Receipt/`+id+`/attachments", { method: "POST", body: f }); })()`, nil)
	const row, del = `document.querySelector(".attachments tbody tr")`, `.querySelector("button.danger")`
	// Fayl boşqa oynada qöşilgan (sörovda şu oynaning belgisi yöq): röyxat özi yangilanadi, forma eskirgan hisoblanmaydi.
	p.until("boşqa oynada qöşilgan fayl", `!!`+row+` && document.querySelector(".attachments-card h2").textContent.includes("(1)")`)
	if p.str(`String(!!document.querySelector(".live-stale"))`) != "false" {
		t.Error("fayl qöşilgani uçun forma eskirgan deb körsatildi")
	}
	p.open("/#/")
	p.open("/#/document/Receipt/" + id)
	p.until("qoralamada öçiriş tugmasi", `!!`+row+` && !!`+row+del)
	a.call("POST", "/documents/Receipt/"+id+"/post", map[string]any{}, nil)
	p.open("/#/")
	p.open("/#/document/Receipt/" + id)
	p.until("ötkazilganda öçiriş tugmasi yöq", `!!`+row+` && !`+row+del+` && !!document.querySelector(".attachments .form-actions button")`)
	p.screenshot("attachkeep")
}
