package uitest

import (
	"fmt"
	"strings"
	"testing"
)

// Jurnal sahifalari (Codex 7-qism, 2-topilma): butun va kasr soniyali sanalar aralaş bölganda ham har hujjat aynan bir marta
// çiqadi, tartib serverdagidek (sana, teng bölsa id böyiça kamayiş). Avval sana matn böyiça soliştirilardi: "00Z" > "00.5Z".
func TestUI_JournalPagesFractionalSeconds(t *testing.T) {
	a := startAppWith(t, func(dir string) { writeJournal(t, dir, "AllDocs", "documents: [Receipt, Sale]\nperiod: all\n") })
	r := a.seed()
	rows := map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "10.00"}}}
	doc := func(kind, field, date string) {
		a.create("/documents/"+kind, map[string]any{"header": map[string]any{field: r.partner, "date": date}, "sections": rows})
	}
	doc("Receipt", "supplier", "2026-01-10T12:00:00Z")
	for i := 0; i < 21; i++ {
		doc("Receipt", "supplier", "2026-01-10T12:00:00.500Z")
	}
	doc("Sale", "customer", "2026-01-10T12:00:00.250Z")

	p := newPage(t, a.url)
	p.open("/#/")
	p.until("sahifada 20 qator", `(localStorage.setItem("irmoq_page_size", "20"), location.hash = "#/journal/AllDocs", location.reload(), true)`)
	numbers := `[...document.querySelectorAll("main .journal-grid tbody tr")].map((tr) => tr.cells[3].textContent).join(" ")`
	count := func(n int) string {
		return fmt.Sprintf(`document.querySelectorAll("main .journal-grid tbody tr").length === %d`, n)
	}
	p.until("1-sahifa", count(20))
	got := p.str(numbers)
	p.click("keyingi", byText("main .pager button", `t("pager.next")`))
	p.until("2-sahifada qolgan 3 tasi", count(3))
	got += " " + p.str(numbers)

	list := func(kind string) (out []string) {
		var docs []struct{ Number string }
		a.call("GET", "/documents/"+kind+"?sort=date&order=desc", nil, &docs)
		for _, d := range docs {
			out = append(out, d.Number)
		}
		return out
	}
	rec := list("Receipt")
	want := append(append(append([]string{}, rec[:21]...), list("Sale")...), rec[21:]...)
	if got != strings.Join(want, " ") {
		t.Errorf("ikki sahifadagi hujjatlar:\n  %s\nkutilgan:\n  %s", got, strings.Join(want, " "))
	}
}
