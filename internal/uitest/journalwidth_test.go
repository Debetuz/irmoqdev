package uitest

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Noutbuk ekrani (2026-12-28): köp ustunli jurnal 1366 px da yonga surmasdan töliq körinadi - uzun matn keyingi qatorga ötadi,
// sana, raqam va summa bölinmaydi, oxirgi summa ustuni "⋯" ostida qolmaydi.
func TestUI_JournalFitsLaptop(t *testing.T) {
	const texts = "  - {name: account, type: string, optional: true}\n  - {name: flow, type: string, optional: true}\n  - {name: amount, type: decimal, precision: 18, scale: 2, optional: true}\n"
	a := startAppWith(t, func(dir string) {
		for _, f := range []string{"receipt.yaml", "sale.yaml"} {
			path := filepath.Join(dir, "documents", f)
			b, err := os.ReadFile(path)
			if err == nil {
				s := strings.Replace(strings.ReplaceAll(string(b), "\r\n", "\n"), "\ntabular_sections:\n", "\n"+texts+"tabular_sections:\n", 1)
				err = os.WriteFile(path, []byte(s), 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		writeJournal(t, dir, "Money", `documents: [Receipt, Sale]
period: all
columns:
  - account
  - {name: partner, synonyms: {ru: Контрагент}, from: {Receipt: supplier, Sale: customer}}
  - flow
  - {name: income, synonyms: {ru: Поступление}, from: {Receipt: amount}}
  - {name: expense, synonyms: {ru: Списание}, from: {Sale: amount}}
`)
	})
	r := a.seed()
	long := a.create("/catalogs/Counterparties", map[string]any{"title": "Общество с ограниченной ответственностью Строительные материалы", "tin": "987654321"})
	rows := map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "10.00"}}}
	for kind, partner := range map[string]string{"Receipt": "supplier", "Sale": "customer"} {
		a.create("/documents/"+kind, map[string]any{"sections": rows, "header": map[string]any{partner: long, "date": "2026-01-10T09:00:00Z",
			"account": "Основной расчётный счёт в национальной валюте", "flow": "Оплата от покупателей за готовую продукцию", "amount": "1234567890.55"}})
	}
	const measure = `(() => {
		  const box = document.querySelector("main .journal-grid"), trs = [...box.querySelectorAll("tr")];
		  const oneLine = (td) => { const r = document.createRange(); r.selectNodeContents(td); return new Set([...r.getClientRects()].filter((x) => x.width).map((x) => Math.round(x.top))).size <= 1; };
		  const cells = trs.flatMap((tr) => [...tr.cells].slice(0, -1).map((td) => [td, tr.cells[tr.cells.length - 1]]));
		  return JSON.stringify({ yon: box.scrollWidth - box.clientWidth, ostida: cells.filter(([td, act]) => td.getBoundingClientRect().right > act.getBoundingClientRect().left + 1).length,
		    kesilgan: cells.filter(([td]) => td.scrollWidth > td.clientWidth + 1).length,
		    bölingan: [...box.querySelectorAll("tbody td.num, tbody td:nth-child(2), tbody td:nth-child(4)")].filter((td) => !oneLine(td)).length }); })()`
	for _, font := range []string{"oddiy", "keng"} {
		p := newPage(t, a.url)
		if font == "keng" && os.Getenv("IRMOQ_UITEST_FONT") != "wide" { // Segoe UI yöq kompyuter; "wide" da newPage özi qöyadi
			p.wideFont()
		}
		for _, width := range []int{1366, 1440, 1441} { // 1440 - tor ekran uslubining çegarasi
			p.size(width, 768)
			p.open("/#/journal/Money")
			p.until("qatorlar", `document.querySelectorAll("main .journal-grid tbody tr").length === 2`)
			if font == "keng" {
				p.until("keng şrift", `(() => { const f = [...document.fonts].filter((x) => x.family.includes("Segoe UI")); return f.length === 2 && f.every((x) => x.status === "loaded"); })()`)
			}
			if got, want := p.str(measure), `{"yon":0,"ostida":0,"kesilgan":0,"bölingan":0}`; got != want {
				t.Errorf("%s şrift, %d px: %s, kutilgan %s", font, width, got, want)
			}
			p.screenshot(font, strconv.Itoa(width))
		}
	}
}
