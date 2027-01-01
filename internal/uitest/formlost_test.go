package uitest

import (
	"fmt"
	"strings"
	"testing"
)

// losing - on-change javobini yöqotadigan brauzer: lose - neçta sörov yiqilsin, tries - yuborilgani, puts - saqlangani.
const losing = `(() => { const real = window.fetch; window.lose = 0; window.tries = 0; window.puts = 0;
	window.fetch = async (u, o) => { if (String(u).endsWith("/on-change")) { tries++; if (lose) { lose--; throw new TypeError("uzildi"); } }
		const r = await real(u, o); if (o && o.method === "PUT") puts++; return r; }; })()`

const repriceDoc = `header:
  - {name: customer, type: string, length: 50, optional: true, synonyms: {ru: Customer, uz-Cyrl: Customer, uz-Latn: Customer, en: Customer}}
  - {name: rate, type: string, length: 50, optional: true, synonyms: {ru: Rate, uz-Cyrl: Rate, uz-Latn: Rate, en: Rate}}
  - {name: note, type: string, length: 50, optional: true, synonyms: {ru: Note, uz-Cyrl: Note, uz-Latn: Note, en: Note}}
tabular_sections:
  rows:
    - {name: title, type: string, length: 50, optional: true}
    - {name: price, type: int, optional: true}
on_change:
  customer: |
    set_header({note: "c"})
    set_rows("rows", [{title: "std " + header.customer, price: 100}])
  rate: |
    set_header({note: "r"})
    out := []
    for r in section_rows("rows") { out = append(out, {title: r.title, price: 50}) }
    set_rows("rows", out)
`

// Javobi yöqolgan on_change saqlaşda qayta söralganda jadval butunlay almaşadigan bölsa: orada qölda yozilgani bosilmaydi, saqlaş
// töxtab sababi aytiladi, keyingi saqlaş foydalanuvçining qatorlarini yozadi. Tahrir bölmasa natija qöyiladi - boşqa qaytarilgan
// skript özgartirgani foydalanuvçi tahriri emas. Uzilişdan keyin qöşilgan qatorning narxi ham joyida qoladi.
func TestUI_FormSaveLostReplace(t *testing.T) {
	a := watchApp(t, repriceDoc)
	rows := []map[string]any{{"title": "a", "price": 1}, {"title": "b", "price": 2}}
	p := newPage(t, a.url)
	p.open("/")
	p.do(losing)
	customer, rate := wfield("customer"), wfield("rate")
	var id string
	open := func() {
		t.Helper()
		id = a.create("/documents/Watch", map[string]any{"header": map[string]any{}, "sections": map[string]any{"rows": rows}})
		p.do(`dirtyGuard = null, tries = 0, puts = 0, location.hash = "#/document/Watch/` + id + `"`)
		p.until("forma", `location.hash.endsWith("`+id+`") && (`+cell(1, 0)+`)?.value === "b" && (`+customer+`)?.value === "" && dirtyGuard?.snap`)
	}
	lost := func(el, v string) {
		t.Helper()
		p.do(`lose = 1, window.was = tries, 0`)
		p.fill("maydon", el, v)
		p.tab()
		p.until("javob yöqoldi", `tries === was + 1 && lose === 0`)
	}
	save := func(n int) string {
		t.Helper()
		p.click("saqlaş", cmd("save"))
		p.until("saqlandi", fmt.Sprintf(`puts === %d`, n))
		var doc struct {
			Header   map[string]any
			Sections map[string][]map[string]any
		}
		a.call("GET", "/documents/Watch/"+id, nil, &doc)
		out := []string{fmt.Sprint(doc.Header["note"])}
		for _, r := range doc.Sections["rows"] {
			out = append(out, fmt.Sprint(r["title"], " ", r["price"]))
		}
		return strings.Join(out, ", ")
	}

	open()
	lost(customer, "B")
	p.fill("narx", cell(0, 1), "120")
	p.tab()
	p.click("saqlaş", cmd("save"))
	p.until("töxtadi", `document.querySelector("main .alert.err")?.textContent.includes(t("doc.on_change_conflict")) || puts > 0`)
	if got := p.str(`puts + " " + (` + cell(0, 1) + `).value + " " + (` + cell(1, 1) + `)?.value`); got != "0 120 2" {
		t.Fatalf("saqlaşlar va narxlar: %s, kutilgan 0 120 2", got)
	}
	if got := save(1); got != ", a 120, b 2" {
		t.Errorf("ikkinçi saqlaş: %s", got)
	}

	// Ikkala javob ham yöqoldi, foydalanuvçi hali tegmagan: skriptlar navbati bilan, oxirgisining natijasi qoladi.
	open()
	lost(rate, "x")
	lost(customer, "C")
	if got := save(1); got != "c, std C 100" {
		t.Errorf("kurs, keyin mijoz: %s, kutilgan c, std C 100", got)
	}
	open()
	lost(customer, "D")
	lost(rate, "y")
	if got := save(1); got != "r, std D 50" {
		t.Errorf("mijoz, keyin kurs: %s, kutilgan r, std D 50", got)
	}

	// Uzilişdan keyin qöşilgan qator foydalanuvçiniki.
	open()
	lost(rate, "z")
	p.click("qator qöşiş", byText("main button", `t("common.add_row")`))
	p.fill("nomi", cell(2, 0), "c")
	p.fill("narxi", cell(2, 1), "120")
	p.tab()
	if got := save(1); got != "r, a 50, b 50, c 120" {
		t.Errorf("yangi qator: %s, kutilgan r, a 50, b 50, c 120", got)
	}
}

// Javob yöqolgandan keyin foydalanuvçi öçirgan yoki tozalagan qatorni saqlaşdagi qayta sörov jimgina qaytarmaydi: saqlaş töxtab
// sababi aytiladi, keyingi saqlaş formadagi qatorlarni yozadi. Qatorni skriptning özi olib taşlagan bölsa tösiq yöq.
func TestUI_FormSaveLostDeleted(t *testing.T) {
	a := watchApp(t, `header:
  - {name: customer, type: string, length: 50, optional: true, `+wname("Customer")+`}
  - {name: cut, type: string, length: 50, optional: true, `+wname("Cut")+`}
  - {name: more, type: string, length: 50, optional: true, `+wname("More")+`}
tabular_sections:
  rows:
    - {name: title, type: string, length: 50, optional: true}
    - {name: price, type: int, optional: true}
on_change:
  customer: |
    set_rows("rows", [{title: "x", price: 10}, {title: "y", price: 50}, {title: "fee", price: 5}])
  cut: |
    rows := section_rows("rows")
    set_rows("rows", [{title: rows[0].title, price: int(rows[0].price)}])
  more: |
    add_row("rows", {title: "n", price: 1})
`)
	p := newPage(t, a.url)
	p.open("/")
	p.do(losing)
	customer, cut := wfield("customer"), wfield("cut")
	rows := `[...document.querySelectorAll("main tbody tr")].map((r) => [...r.querySelectorAll("input")].map((e) => e.value).join(" ")).join()`
	stopped := `document.querySelector("main .alert.err:not([hidden])")?.textContent.includes(t("doc.on_change_conflict"))`
	var id string
	open := func() {
		t.Helper()
		id = a.create("/documents/Watch", map[string]any{"header": map[string]any{}, "sections": map[string]any{
			"rows": []map[string]any{{"title": "a", "price": 10}, {"title": "b", "price": 50}}}})
		p.do(`dirtyGuard = null, tries = 0, puts = 0, location.hash = "#/document/Watch/` + id + `"`)
		p.until("forma", `location.hash.endsWith("`+id+`") && (`+cell(1, 0)+`)?.value === "b" && dirtyGuard?.snap`)
	}
	lost := func(el string) {
		t.Helper()
		p.do(`lose = 1, window.was = tries, 0`)
		p.fill("maydon", el, "B")
		p.tab()
		p.until("javob yöqoldi", `tries === was + 1 && lose === 0`)
	}
	saved := func() string {
		t.Helper()
		var doc struct{ Sections map[string][]map[string]any }
		a.call("GET", "/documents/Watch/"+id, nil, &doc)
		out := []string{}
		for _, r := range doc.Sections["rows"] {
			out = append(out, fmt.Sprint(r["title"], " ", r["price"]))
		}
		return strings.Join(out, ",")
	}
	stops := func(what, want string) {
		t.Helper()
		p.click("saqlaş", cmd("save"))
		p.until("töxtadi", stopped+` || puts > 0`)
		if got := p.str(`puts + "|" + ` + rows); got != "0|"+want {
			t.Errorf("%s: saqlaş töxtamadi yoki qatorlar özgardi: %s, kutilgan 0|%s", what, got, want)
		}
		p.click("saqlaş", cmd("save"))
		p.until("saqlandi", `puts === 1`)
		if got := saved(); got != strings.Trim(strings.ReplaceAll(want, " ,", ","), " ,") {
			t.Errorf("%s: yozilgani %s, kutilgan %s", what, got, want)
		}
	}

	open()
	lost(customer)
	p.click("ikkinçi qatorni öçiriş", `document.querySelectorAll("main tbody tr")[1].querySelector(".icon-btn")`)
	stops("öçirilgan qator", "a 10")

	open()
	lost(customer)
	p.fill("nomi", cell(1, 0), "")
	p.fill("narxi", cell(1, 1), "")
	p.tab()
	stops("tozalangan qator", "a 10, ")

	// Tozalangan böş qatorni skriptning yangi qatori bosdi - u baribir foydalanuvçi öçirgani.
	open()
	lost(customer)
	p.fill("nomi", cell(1, 0), "")
	p.fill("narxi", cell(1, 1), "")
	p.fill("qöşiş", wfield("more"), "1")
	p.tab()
	p.until("qöşildi", rows+` === "a 10,n 1"`)
	stops("bosilgan böş qator", "a 10,n 1")

	// Qatorni foydalanuvçi emas, keyingi skript olib taşladi.
	open()
	lost(customer)
	p.fill("qisqartiriş", cut, "1")
	p.tab()
	p.until("qisqardi", rows+` === "a 10"`)
	p.click("saqlaş", cmd("save"))
	p.until("saqlandi", `puts === 1 || `+stopped)
	if got := saved(); got != "x 10,y 50,fee 5" {
		t.Errorf("skript olib taşlagan qator: %s, kutilgan x 10,y 50,fee 5", got)
	}
}

// Ikkita javob yöqolgan: birinçi qayta sörov jadvalni butunlay almaştiradi (qöşimça qator), lekin foydalanuvçi yozgan narxni
// joyida qoldiradi. Ikkinçi qayta sörov ham uni bosmaydi.
func TestUI_FormSaveLostTwice(t *testing.T) {
	a := watchApp(t, `header:
  - {name: fee, type: string, length: 50, optional: true, `+wname("Fee")+`}
  - {name: level, type: string, length: 50, optional: true, `+wname("Level")+`}
tabular_sections:
  rows:
    - {name: title, type: string, length: 50, optional: true}
    - {name: price, type: int, optional: true}
on_change:
  fee: |
    out := []
    for r in section_rows("rows") { out = append(out, {title: r.title, price: int(r.price)}) }
    set_rows("rows", append(out, {title: "fee", price: 5}))
  level: |
    out := []
    for r in section_rows("rows") { out = append(out, {title: r.title, price: 70}) }
    set_rows("rows", out)
`)
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{}, "sections": map[string]any{
		"rows": []map[string]any{{"title": "a", "price": 100}, {"title": "b", "price": 100}}}})
	p := newPage(t, a.url)
	p.open("/")
	p.do(losing)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	p.until("forma", `(`+cell(1, 0)+`)?.value === "b" && dirtyGuard?.snap`)
	p.do(`lose = 2, 0`)
	for i, f := range []string{"fee", "level"} {
		p.fill(f, wfield(f), "B")
		p.tab()
		p.until("javob yöqoldi", fmt.Sprintf(`tries === %d`, i+1))
	}
	p.fill("narx", cell(0, 1), "120")
	p.tab()
	p.click("saqlaş", cmd("save"))
	p.until("saqlandi", `puts === 1 || !!document.querySelector("main .alert.err:not([hidden])")`)
	var doc struct{ Sections map[string][]map[string]any }
	a.call("GET", "/documents/Watch/"+id, nil, &doc)
	out := []string{}
	for _, r := range doc.Sections["rows"] {
		out = append(out, fmt.Sprint(r["title"], " ", r["price"]))
	}
	if got := strings.Join(out, ","); got != "a 120,b 70,fee 70" {
		t.Errorf("qatorlar: %s, kutilgan a 120,b 70,fee 70", got)
	}
}

// Sana çala yozilayotgani uçun kutib turgan natijaning örnini yangi özgariş bosgan bölsa, sana tugagaç u qayta söralmaydi: qator
// ikki marta qöşilmaydi.
func TestUI_FormHeldReplaced(t *testing.T) {
	a := watchApp(t, `header:
  - {name: item, type: string, length: 50, optional: true, `+wname("Item")+`}
tabular_sections:
  plan:
    - {name: due, type: timestamp, optional: true}
  lines:
    - {name: title, type: string, length: 50, optional: true}
on_change:
  item: |
    if header.item == "B" { clear_rows("plan") } else { add_row("lines", {title: header.item}) }
`)
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{}, "sections": map[string]any{
		"plan": []map[string]any{{"due": "2026-03-01T10:00:00Z"}}, "lines": []map[string]any{{"title": "a"}}}})
	p := newPage(t, a.url)
	p.open("/")
	p.do(losing)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	item, due := wfield("item"), `document.querySelectorAll("main tbody")[1].querySelector("input:not([type=hidden])")` // jadvallar nomi tartibida: lines, plan
	titles := `[...document.querySelectorAll("main tbody input")].map((e) => e.value).filter((v) => v.length === 1).join()`
	p.until("forma", `(`+cell(0, 0)+`)?.value === "a" && dirtyGuard?.snap`)
	p.halfDate("sana", due)
	p.fill("tovar", item, "B")
	p.tab()
	p.until("javob kutib turibdi", `tries === 1`)
	p.settle()
	p.fill("tovar", item, "C")
	p.tab()
	p.until("qator qöşildi", titles+` === "a,C"`)
	p.do(`(() => { const e = ` + due + `; e.focus(); e.value = ""; e.blur(); })()`)
	p.do(`new Promise((r) => setTimeout(r, 700))`)
	if got := p.str(`tries + " " + ` + titles); got != "2 a,C" {
		t.Errorf("sörovlar va qatorlar: %s, kutilgan 2 a,C", got)
	}
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Aloqa uzilganda buyruq (masalan tozalaş) saqlaşdagi kabi töxtamaydi: yöqolgan on_change uni kutdirmaydi. Saqlaş esa qayta söraydi.
func TestUI_FormCommandAfterLost(t *testing.T) {
	a := watchApp(t, `header:
  - {name: item, type: string, length: 50, optional: true, `+wname("Item")+`}
on_change:
  item: |
    user_message("x")
form_commands:
  - name: reset
    `+wname("Reset")+`
    script: |
      set_header({item: ""})
`)
	p := newPage(t, a.url)
	p.open("/")
	p.do(losing)
	p.do(`location.hash = "#/document/Watch/new"`)
	item := wfield("item")
	p.until("forma", `!!`+item+` && !!`+cmd("cmd:reset"))
	p.do(`lose = 100, 0`)
	p.fill("tovar", item, "B")
	p.tab()
	p.until("javob yöqoldi", `tries === 1`)
	p.click("tozalaş", cmd("cmd:reset"))
	p.until("tozalandi", item+`.value === "" || !!document.querySelector("main .alert.err:not([hidden])")`)
	if got := p.str(`tries + " " + ` + item + `.value`); got != "1 " {
		t.Errorf("urinişlar va tovar: %q, kutilgan \"1 \"", got)
	}
	p.click("saqlaş", cmd("save"))
	p.until("saqlaş qayta söradi", `tries === 2 && !!document.querySelector("main .alert.err:not([hidden])")`)
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Hisob yiqilganda jadvalda eski yiğindi körinib turadi, buyruqqa esa u böş boradi: qatorlarni tozalaydigan buyruqning natijasi
// şu farq uçun eskirgan hisoblanmaydi.
func TestUI_FormClearAfterComputeFailed(t *testing.T) {
	a := watchApp(t, `header:
  - {name: note, type: string, length: 50, optional: true, `+wname("Note")+`}
tabular_sections:
  rows:
    - {name: price, type: int, optional: true}
    - {name: sum, type: decimal, precision: 15, scale: 0, optional: true, formula: "price * 2"}
form_commands:
  - name: clear
    `+wname("Clear")+`
    script: |
      clear_rows("rows")
`)
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{}, "sections": map[string]any{
		"rows": []map[string]any{{"price": 10}, {"price": 20}}}})
	p := newPage(t, a.url)
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.off = false; window.failed = 0;
		window.fetch = async (u, o) => { if (off && String(u).includes("/compute")) { failed++; throw new TypeError("uzildi"); } return real(u, o); }; })()`)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	p.until("forma", `(`+cell(1, 1)+`)?.value === "40" && dirtyGuard?.snap`)
	p.do(`off = true, 0`)
	p.fill("narx", cell(0, 0), "15")
	p.tab()
	p.until("hisob yiqildi", `failed > 0`)
	p.click("tozalaş", cmd("cmd:clear"))
	p.until("javob", `document.querySelectorAll("main tbody tr").length === 1 || !!document.querySelector("main .alert.err:not([hidden])")`)
	if got := p.str(`document.querySelectorAll("main tbody tr").length + " " + (document.querySelector("main .alert.err:not([hidden])")?.textContent || "")`); got != "1 " {
		t.Errorf("qatorlar va xato: %q, kutilgan \"1 \"", got)
	}
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Rad etilgan qiymat tuzatilgaç hisob javobsiz osilib qolsa ham buyruq va taymer uni oxirigaça kutmaydi.
func TestUI_FormComputeHungAfterFix(t *testing.T) {
	a := watchApp(t, calcDoc)
	p := newPage(t, a.url)
	p.expectError("400")
	seen, n := wfield("seen"), wfield("n")
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.hang = false; window.hung = 0; window.all = [];
		window.fetch = (u, o) => { if (hang && String(u).includes("/compute")) { hung++; return new Promise((_, no) => o.signal.addEventListener("abort", () => no(new DOMException("x", "TimeoutError")))); } return real(u, o); };
		setInterval(() => { const e = state.meta && ` + seen + `; if (e && all.at(-1) !== e.value) all.push(e.value); }, 20); })()`)
	p.do(`typeof computeSlow === "undefined" ? 0 : (computeSlow = 1500, 0)`)
	p.do(`location.hash = "#/document/Watch/new"`)
	p.until("forma", `!!`+n)
	p.fill("n", n, "abc")
	p.tab()
	p.until("rad etildi, taymer yiğindisiz", seen+`.value === "abc/"`)
	p.do(`hang = true, 0`)
	p.fill("n", n, "5")
	p.tab()
	p.until("osildi", `hung === 1`)
	p.click("buyruq", cmd("cmd:hand"))
	p.until("buyruq işladi", `all.includes("q5/")`)
	p.until("taymer ham", seen+`.value === "5/"`)
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Formula hisobining fondagi qayta urinişi osilib qolsa ham buyruq va taymer işlayveradi (yiğindi böş boradi). Buyruq yölda turganda
// hisob tiklansa, natijasi eskirgan hisoblanmaydi: foydalanuvçi heç narsa özgartirmagan.
func TestUI_FormComputeHungRetry(t *testing.T) {
	a := watchApp(t, calcDoc)
	p := newPage(t, a.url)
	seen, n := wfield("seen"), wfield("n")
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.mode = ""; window.hung = 0; window.gate = null; window.hands = 0; window.all = [];
		window.fetch = async (u, o) => { u = String(u);
			if (mode && u.includes("/compute")) { if (mode === "off") throw new TypeError("uzildi");
				hung++; return new Promise((_, no) => o.signal.addEventListener("abort", () => no(new DOMException("x", "TimeoutError")))); }
			const r = await real(u, o);
			if (u.includes("/command") && JSON.parse(o.body).command === "hand") { hands++; if (gate) await gate; }
			return r; };
		setInterval(() => { const e = state.meta && ` + seen + `; if (e && all.at(-1) !== e.value) all.push(e.value); }, 20); })()`)
	p.do(`location.hash = "#/document/Watch/new"`)
	p.until("forma", `!!`+n)
	p.fill("n", n, "1")
	p.tab()
	p.until("taymer", seen+`.value === "1/2"`)
	p.do(`mode = "off", 0`)
	p.fill("n", n, "3")
	p.tab()
	p.until("yiqildi, taymer yiğindisiz", seen+`.value === "3/"`)
	p.do(`mode = "hang", 0`)
	p.until("fondagi uriniş osildi", `hung === 1`)
	p.do(`window.t0 = Date.now(), all.length = 0, 0`)
	p.click("buyruq", cmd("cmd:hand"))
	p.until("buyruq işladi", `all.includes("q3/")`)
	if got := p.str(`Date.now() - t0 < 6000`); got != "true" {
		t.Errorf("osilgan hisob buyruqni kuttirdi: %s ms", p.str(`Date.now() - t0`))
	}
	p.until("taymer ham", seen+`.value === "3/"`)

	p.do(`mode = "off", 0`)
	p.fill("n", n, "4")
	p.tab()
	p.until("yiqildi", seen+`.value === "4/"`)
	p.do(`window.gate = new Promise((ok) => { window.free = ok; }), hands = 0, all.length = 0, 0`)
	p.click("buyruq", cmd("cmd:hand"))
	p.until("buyruq yölda", `hands === 1`)
	p.do(`mode = "", 0`)
	p.until("hisob tiklandi", wfield("twice")+`.value === "8"`)
	p.do(`free()`)
	p.until("natija qöyildi", `all.includes("q4/") || !!document.querySelector("main .alert.err:not([hidden])")`)
	if got := p.str(`document.querySelector("main .alert.err:not([hidden])")?.textContent || ""`); got != "" {
		t.Errorf("özgarmagan formada natija rad etildi: %s", got)
	}
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}
