package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tabel kunlari (0.67): qisqa matn ustuni tor, şundaylar köp bölsa jadval surilganda birinçi ustun joyida qoladi.
func TestUI_SlimColumnsPinned(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		path := filepath.Join(dir, "documents/sale.yaml")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := strings.ReplaceAll(string(raw), "\r\n", "\n")
		var days strings.Builder
		for i := 1; i <= 31; i++ {
			fmt.Fprintf(&days, "    - {name: d%02d, synonyms: {ru: \"%d\", uz-Cyrl: \"%d\", uz-Latn: \"%d\", en: \"%d\"}, type: string, length: 4, optional: true}\n", i, i, i, i, i)
		}
		at := strings.Index(src, "    - name: quantity\n")
		if at < 0 {
			t.Fatal("sale.yaml: quantity ustuni topilmadi")
		}
		src = src[:at] + days.String() + src[at:]
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	p.open("/#/document/Sale/new")
	p.until("jadval", `document.querySelectorAll("table.pinned tbody td.slim input").length === 31`)
	p.until("kun ustuni tor", `[...document.querySelectorAll("table.pinned tbody td.slim")].every((e) => e.getBoundingClientRect().width < 48)`)
	first := `document.querySelector("table.pinned tbody td:nth-child(2)").getBoundingClientRect().left`
	was := p.str(`String(Math.round(` + first + `))`)
	if err := p.eval(`document.querySelector("table.pinned").closest(".table-wrap").scrollLeft = 500`, nil); err != nil {
		t.Fatal(err)
	}
	p.until("jadval surildi", `document.querySelector("table.pinned").closest(".table-wrap").scrollLeft > 100`)
	if got := p.str(`String(Math.round(` + first + `))`); got != was {
		t.Errorf("birinçi ustun surildi: %s -> %s", was, got)
	}
	p.screenshot("pinned")

	// Yaşirin (auto_single) birinçi ustun: körinadigan birinçisi qotiriladi. Köp qatorli matn tor emas.
	p.until("yaşirin birinçi", `(() => {
	  const f = (name, x) => ({ name, synonyms: {}, type: "string", length: 4, optional: true, ...x });
	  const sec = { name: "z", synonyms: {}, fields: [f("a", { length: 20 }), f("b", { length: 20 }), f("m", { multiline: true }), ...[..."12345678"].map((n) => f("d" + n))] };
	  const ed = sectionEditor(sec, [{ a: "x", b: "y" }], false, null, { single: new Map([["a", "x"]]) });
	  document.querySelector("main").append(ed.el);
	  const td = [...ed.el.querySelectorAll("tbody td")];
	  return td[1].hidden && getComputedStyle(td[2]).position === "sticky" && getComputedStyle(td[2]).left === "36px" && getComputedStyle(td[4]).position !== "sticky" && !td[3].classList.contains("slim"); })()`)
}
