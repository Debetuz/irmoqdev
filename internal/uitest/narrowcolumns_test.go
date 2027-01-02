package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Köp ustunli guruh (columns: 2..4) torayganda ustunlar kamayadi: maydon 100 px dan (sana va havola - öz matnidan) tor bölmaydi va kartadan çiqmaydi. Joy bor bölsa
// eʼlon qilingan ustunlar soni saqlanadi, oyna kengaysa qaytib keladi.
func TestUI_NarrowColumns(t *testing.T) {
	a := watchApp(t, `header:
  - {name: a1, type: string, length: 20, optional: true, `+wname("Номер накладной")+`}
  - {name: a2, type: string, length: 20, optional: true, `+wname("Имя покупателя")+`}
  - {name: a3, type: ref, ref: Catalog.Counterparties, optional: true, `+wname("Адрес доставки")+`}
  - {name: a4, type: timestamp, optional: true, `+wname("Дата отгрузки")+`}
  - {name: b1, type: string, length: 20, optional: true, `+wname("Б1")+`}
  - {name: b2, type: string, length: 20, optional: true, `+wname("Б2")+`}
  - {name: b3, type: string, length: 20, optional: true, `+wname("Б3")+`}
  - {name: b4, type: string, length: 20, optional: true, visible_when: [{field: b1, equals: z}], `+wname("Очень длинное название поля")+`}
form:
  groups:
    - title: Long
      columns: 4
      fields: [a1, a2, a3, a4]
    - title: Short
      columns: 4
      fields: [b1, b2, b3, b4]
`)
	p := newPage(t, a.url)
	p.size(1366, 900)
	p.open("/#/document/Watch/new")
	grids := `[...document.querySelectorAll("main .card .form-grid")]`
	p.until("forma", grids+`.length === 2`)
	state := func(what string) string {
		t.Helper()
		p.settle()
		got := p.str(`(() => { const bad = [], cols = ` + grids + `.map((g) => {
		  const box = g.closest(".card").getBoundingClientRect();
		  for (const i of g.querySelectorAll("input")) { const r = i.getBoundingClientRect(); if (!r.width) continue;
		    if (r.width < (i.type === "datetime-local" ? 194 : 99)) bad.push("maydon " + Math.round(r.width) + " px"); if (r.right > box.right) bad.push("kartadan çiqdi"); }
		  return getComputedStyle(g).gridTemplateColumns.split(" ").length / 2; });
		  return cols.join(",") + (bad.length ? " XATO " + bad.join("; ") : ""); })()`)
		if strings.Contains(got, "XATO") {
			t.Errorf("%s: %s", what, got)
		}
		return got
	}
	if got := state("1366 px"); !strings.HasSuffix(got, ",4") {
		t.Errorf("joy bor, qisqa guruh 4 ustunligiça qolişi kerak: %s", got)
	}
	p.screenshot("1366")
	// Uzun nomli yaşirin maydon körinsa ham boşqalarini siqmaydi.
	p.fill("b1", wfield("b1"), "z")
	p.tab()
	p.until("uzun maydon körindi", `!!`+wfield("b4")+`?.offsetWidth`)
	state("uzun nomli maydon bilan")
	// Siğadigan eng köp ustun tanlanadi (F4). Aniq soni şriftga bog'liq (Linux'da yorliqlar kengroq), şuning uçun kutilgani yorliqlarning
	// özidan hisoblanadi: har ustunda eng uzun yorliq, 100 px maydon va oraliqlar. Çegaradan 2 px beri - ikkalasi ham töğri.
	most := func(what string) {
		t.Helper()
		p.settle()
		if got := p.str(`(() => { const g = ` + grids + `[1], st = getComputedStyle(g), gap = parseFloat(st.columnGap), width = g.clientWidth;
		  const text = (l) => { const r = document.createRange(); r.selectNodeContents(l); return r.getBoundingClientRect().width; };
		  const labels = [...g.children].filter((l) => l.tagName === "LABEL" && l.offsetWidth).map(text), is = st.gridTemplateColumns.split(" ").length / 2;
		  const need = (n) => Array.from({ length: n }, (_, i) => Math.max(...labels.filter((_, k) => k % n === i))).reduce((a, b) => a + b, 0) + (2 * n - 1) * gap + n * 100;
		  let n = 4; while (n > 1 && need(n) > width) n--;
		  return n === is || Math.abs(need(Math.max(n, is)) - width) < 2 ? "" : is + " ustun, siğadigani " + n + " (" + [2, 3, 4].map((k) => Math.round(need(k))).join("/") + " px, joy " + width + " px)"; })()`); got != "" {
			t.Errorf("%s: %s", what, got)
		}
	}
	for _, w := range []int{1200, 1024, 900, 800, 761, 360} { // sahifa qayta yuklanmaydi: oyna torayadi
		p.size(w, 900)
		state(fmt.Sprintf("%d px", w))
		if w > 760 { // telefonda yorliq tepada: doim bitta ustun
			most(fmt.Sprintf("%d px", w))
		}
		if w == 800 {
			p.screenshot("800")
		}
	}
	p.size(1900, 900)
	if got := state("1900 px"); strings.HasPrefix(got, "1,") || !strings.HasSuffix(got, ",4") {
		t.Errorf("oyna kengaydi, ustunlar qaytmadi: %s", got)
	}
}

// Ustunlar soni faqat körinib turgan maydonlardan hisoblanadi: yaşirin sana boşqa maydonlarni bitta ustunga tuşirmaydi, körinsa esa hisobga
// kiradi. required_when yorliqqa "*" qöşganda ham qayta hisoblanadi. Çegara şriftga bog'liq, şuning uçun testda özi topiladi.
func TestUI_NarrowColumnsLive(t *testing.T) {
	a := watchApp(t, `header:
  - {name: a1, type: string, length: 20, optional: true, `+wname("Поле")+`}
  - {name: a2, type: string, length: 20, optional: true, `+wname("Имя")+`}
  - {name: a3, type: string, length: 20, optional: true, `+wname("Вид")+`}
  - {name: b1, type: string, length: 20, optional: true, `+wname("Поле 1")+`}
  - {name: b2, type: string, length: 20, optional: true, `+wname("Имя 1")+`}
  - {name: b3, type: string, length: 20, optional: true, `+wname("Вид 1")+`}
  - {name: b4, type: timestamp, optional: true, visible_when: [{field: a1, equals: z}], `+wname("Дата")+`}
  - {name: c1, type: string, length: 20, optional: true, `+wname("Поле 2")+`}
  - {name: c2, type: string, length: 20, optional: true, `+wname("Имя 2")+`}
  - {name: c3, type: string, length: 20, optional: true, required_when: [{field: a2, equals: z}], `+wname("Вид 2")+`}
form:
  groups:
    - {title: A, columns: 3, fields: [a1, a2, a3]}
    - {title: B, columns: 3, fields: [b1, b2, b3, b4]}
    - {title: C, columns: 3, fields: [c1, c2, c3]}
`)
	p := newPage(t, a.url)
	p.size(1366, 900)
	p.open("/#/document/Watch/new")
	p.until("forma", `document.querySelectorAll("main .card .form-grid").length === 3`)
	// edge(n) - n-guruhda 3 ustun sig'adigan eng kiçik kenglik: kengligi ikkiga bölib qidiriladi.
	p.do(`(() => { const grids = [...document.querySelectorAll("main .card .form-grid")];
	  window.cols = (n) => getComputedStyle(grids[n]).gridTemplateColumns.split(" ").length / 2;
	  window.wide = async (n, w) => { grids[n].style.width = w + "px"; for (let i = 0; i < 3; i++) await new Promise(requestAnimationFrame); return cols(n); };
	  window.thin = (n) => Math.round(Math.min(...[...grids[n].querySelectorAll("input")].map((i) => i.offsetWidth).filter(Boolean)));
	  window.edge = async (n) => { let lo = 200, hi = 1500; while (hi - lo > 1) { const mid = (lo + hi) >> 1; if (await wide(n, mid) === 3) hi = mid; else lo = mid; } return hi; }; })()`)
	edge := func(n int) int {
		t.Helper()
		var v int
		if err := p.eval(fmt.Sprintf(`edge(%d)`, n), &v); err != nil || v > 1400 {
			t.Fatalf("%d-guruh: 3 ustun çegarasi topilmadi: %d %v", n, v, err)
		}
		return v
	}
	plain, hidden := edge(0), edge(1)
	if d := hidden - plain; d < 0 || d > 120 { // yorliqlar " 1" ga uzunroq, xolos
		t.Errorf("yaşirin sana ustunlarni kamaytirdi: 3 ustun %d px dan, sanasiz guruhda %d px dan", hidden, plain)
	}
	p.fill("a1", wfield("a1"), "z")
	p.tab()
	p.until("sana körindi", `!!`+wfield("b4")+`?.offsetWidth`)
	if shown := edge(1); shown < hidden+200 {
		t.Errorf("körinib turgan sana hisobga kirmadi: çegara %d px, yaşirinligida %d px", shown, hidden)
	}

	c := edge(2)
	p.do(fmt.Sprintf(`wide(2, %d)`, c))
	if got := p.str(`[cols(2), thin(2) >= 99].join()`); got != "3,true" {
		t.Fatalf("çegarada: %s", got)
	}
	p.fill("a2", wfield("a2"), "z")
	p.tab()
	p.until("yulduzça", `!!document.querySelectorAll("main .card .form-grid")[2].querySelector("label.req")`)
	p.settle()
	if got := p.str(`[cols(2), thin(2) >= 99].join()`); got != "2,true" {
		t.Errorf("yulduzça yorliqni kengaytirdi, ustunlar qayta hisoblanmadi: %s (ustunlar, maydon sig'adi)", got)
	}
}

// Hisobot filtri: davr butun qatorni egallaydi, uning sanalari qolgan maydonlarning ustunlarini kamaytirmaydi.
func TestUI_NarrowReportFilter(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "reports", "many_filters.yaml"), []byte("kind: report\nname: ManyFilters\nquery: |\n  SELECT d.number AS n FROM Document.Sale AS d\n"+
			"  WHERE d.date >= &From AND d.date < &To AND d.number <> &A1 AND d.number <> &A2 AND d.number <> &A3 AND d.number <> &A4\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	p.size(1366, 900)
	p.open("/#/report/ManyFilters")
	p.until("filtr", `document.querySelectorAll("main .report-filter .form-grid input").length >= 6`)
	for w, want := range map[int]string{1366: "2", 800: "2", 360: "1"} {
		p.size(w, 900)
		p.settle()
		got := p.str(`(() => { const g = document.querySelector("main .report-filter .form-grid"), bad = [...g.querySelectorAll("input")].filter((i) => i.offsetWidth < 99 || i.getBoundingClientRect().right > document.documentElement.clientWidth);
		  return Math.ceil(getComputedStyle(g).gridTemplateColumns.split(" ").length / 2) + (bad.length ? " tor: " + bad.map((i) => i.offsetWidth).join() : ""); })()`)
		if got != want {
			t.Errorf("%d px: ustunlar %s, kutilgan %s", w, got, want)
		}
		p.screenshot(fmt.Sprint(w))
	}
}

// Şartli otbor (O127): katakda şart tanlovi ham turadi, qiymatga qolgan joy oddiy maydondagidan tor bölmaydi.
func TestUI_NarrowConditions(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		for f, s := range map[string]string{
			"catalogs/goods.yaml": "kind: catalog\nname: Goods\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: price, type: decimal, precision: 15, scale: 2, optional: true}\n" +
				"  - {name: owner, type: ref, ref: Catalog.Counterparties, optional: true}\n  - {name: kind, type: enum, values: [a, b], optional: true}\n",
			"reports/goods_list.yaml": "kind: report\nname: GoodsList\nsource: Catalog.Goods\ncolumns: [title, price, kind]\nfilter_form: {columns: 3}\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(f)), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	p := newPage(t, a.url)
	p.size(1366, 900)
	p.open("/#/report/GoodsList")
	p.until("filtr", `document.querySelectorAll("main .report-filter .filter-cond").length >= 4`)
	cols := `getComputedStyle(document.querySelector("main .report-filter .form-grid")).gridTemplateColumns.split(" ").length / 2`
	for _, w := range []int{1900, 1366, 1200, 1024, 900, 800, 761, 360} {
		p.size(w, 900)
		p.settle()
		got := p.str(`(() => { const g = document.querySelector("main .report-filter .form-grid"), bad = [], tracks = getComputedStyle(g).gridTemplateColumns.split(" ").length; // telefonda yorliq tepada: bitta ustun
		  for (const v of g.querySelectorAll(".cond-value")) { const r = v.getBoundingClientRect();
		    if (r.width < (v.querySelector(".ref-field") && tracks > 1 ? 159 : 99)) bad.push(v.parentElement.dataset.cond + " " + Math.round(r.width) + " px");
		    if (r.right > g.getBoundingClientRect().right + 1) bad.push(v.parentElement.dataset.cond + " çiqib ketdi"); }
		  return ` + cols + ` + " ustun" + (bad.length ? ", XATO " + bad.join("; ") : ""); })()`)
		if strings.Contains(got, "XATO") {
			t.Errorf("%d px: %s", w, got)
		}
		p.screenshot(fmt.Sprint(w))
	}
	// Şart özgarganda (qiymat yaşirinadi) ustunlar sakramaydi.
	p.size(1366, 900)
	p.settle()
	before := p.str(cols)
	p.do(`for (const s of document.querySelectorAll("main .report-filter .cond-op")) { s.value = "empty"; s.dispatchEvent(new Event("change", { bubbles: true })); }`)
	p.settle()
	if got := p.str(cols); got != before {
		t.Errorf("«böş» şartida ustunlar %s dan %s ga özgardi", before, got)
	}
}

// Hisobotda eʼlon qilingan ustunlar keng oynada haqiqatan çiqadi (F1): şartli maydon oddiysidan keng, ustun çegarasi esa undan tor edi, şuning uçun törtinçi
// (havolada uçinçi) ustun heç qaçon körinmasdi. Oddiy sana bilan şartli matn bir otborda bölsa, ikkalasining kengligi qöşilmaydi.
func TestUI_ConditionColumns(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		ref := func(n string) string {
			return "  - {name: " + n + ", type: ref, ref: Catalog.Counterparties, optional: true}\n"
		}
		for f, s := range map[string]string{
			"catalogs/goods.yaml": "kind: catalog\nname: Goods\nattributes:\n  - {name: title, type: string, length: 50}\n" +
				"  - {name: a1, type: string, length: 9, optional: true}\n  - {name: a2, type: string, length: 9, optional: true}\n  - {name: a3, type: int, optional: true}\n" +
				"  - {name: a4, type: string, length: 9, optional: true}\n" + ref("r1") + ref("r2") + ref("r3"),
			"reports/four.yaml":  "kind: report\nname: Four\nsource: Catalog.Goods\ncolumns: [title]\nfilter_form: {columns: 4, hidden: [title, r1, r2, r3]}\n",
			"reports/three.yaml": "kind: report\nname: Three\nsource: Catalog.Goods\ncolumns: [title]\nfilter_form: {columns: 3, hidden: [title, a1, a2, a3, a4]}\n",
			"reports/one.yaml": "kind: report\nname: One\nsource: Catalog.Goods\ncolumns: [title]\nfilter_form: {columns: 1, hidden: [title, r2, r3, a4]}\n" +
				"column_synonyms: {a1: {ru: \"Очень длинное название поля, которое не помещается в одну строку\"}}\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(f)), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	p := newPage(t, a.url)
	p.size(1900, 900)
	cols := `getComputedStyle(document.querySelector("main .report-filter .form-grid")).gridTemplateColumns.split(" ").length / 2`
	for rep, want := range map[string]string{"Four": "4", "Three": "3"} {
		p.open("/#/report/" + rep)
		p.until("filtr", `document.querySelectorAll("main .report-filter .filter-cond").length >= 3`)
		p.settle()
		if got := p.str(cols); got != want {
			t.Errorf("%s, 1900 px: %s ustun, kutilgan %s", rep, got, want)
		}
		p.screenshot(rep)
	}

	// «Röyxatda» şartida qiymat yozadigan maydon ham tor bölmaydi: yonidagi «+» tugmasi siğmasa pastga tuşadi (F3).
	p.open("/#/report/Four")
	p.until("filtr", `document.querySelectorAll("main .report-filter .filter-cond").length >= 3`)
	p.do(`for (const s of document.querySelectorAll("main .report-filter .cond-op")) { s.value = "in"; s.dispatchEvent(new Event("change", { bubbles: true })); }`)
	thin := `(() => { const g = document.querySelector("main .report-filter .form-grid"), box = g.closest(".report-filter").getBoundingClientRect();
	  return [...g.querySelectorAll(".filter-cond")].map((c) => [c.dataset.cond, [...c.querySelectorAll(".cond-value input")].find((i) => i.offsetWidth)]).filter(([, i]) => i)
	    .filter(([, i]) => { const r = i.getBoundingClientRect(); return r.width < 99 || r.right > box.right; }).map(([n, i]) => n + " " + i.offsetWidth + " px").join("; "); })()`
	for w := 1900; w >= 340; w -= 40 {
		p.size(w, 900)
		p.do(`new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))`)
		if got := p.str(thin); got != "" {
			t.Errorf("röyxatda, %d px: %s", w, got)
		}
	}
	p.screenshot("list")

	// Bitta ustunli otborda uzun nom telefonda qiymatni siqib qöymaydi (F2), keng oynada esa nomning özi köçadi.
	p.open("/#/report/One")
	p.until("filtr", `document.querySelectorAll("main .report-filter .filter-cond").length >= 3`)
	for _, w := range []int{360, 740, 761, 900} {
		p.size(w, 900)
		p.settle()
		if got := p.str(thin); got != "" {
			t.Errorf("bitta ustun, %d px: %s", w, got)
		}
		p.screenshot(fmt.Sprint("one", w))
	}
}
