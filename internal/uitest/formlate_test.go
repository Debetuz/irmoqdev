package uitest

import (
	"fmt"
	"strings"
	"testing"
)

// refID - havola maydonining haqiqiy qiymati (ekrandagi matn emas, yaşirin maydondagi ID).
func refID(el string) string {
	return `(` + el + `)?.closest(".ref-field")?.querySelector("input[type=hidden]")?.value`
}

// Havolaning nomi sekin kelayotganda taymer qöygan qiymat keyin tanlangan qiymatni bosib ketmaydi, nomi ham fonda söraladi.
func TestUI_FormTimerLateRef(t *testing.T) {
	a := watchApp(t, `header:
  - {name: item, type: ref, ref: Catalog.Items, optional: true, `+wname("Item")+`}
  - {name: alt, type: ref, ref: Catalog.Items, optional: true, `+wname("Alt")+`}
  - {name: go, type: string, length: 10, optional: true, `+wname("Go")+`}
form_commands:
  - name: live
    every: 1s
    button: false
    script: |
      if header.go == "y" { set_header({item: header.alt, go: "z"}) }
`)
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	item := func(title string) string {
		return a.create("/catalogs/Items", map[string]any{"title": title, "unit": unit, "price": "1.00"})
	}
	olma, nok, uzum := item("Olma"), item("Nok"), item("Uzum")
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{"item": olma, "alt": nok}})
	p := newPage(t, a.url)
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.gates = {}; window.fg = 0;
		window.fetch = async (u, o) => { const m = /catalogs\/Items\/([0-9a-f-]{36})$/.exec(String(u));
			if (m) { if (window.timed && !o.headers["X-Irmoq-Background"]) fg++; if (!gates[m[1]]) await new Promise((ok) => { gates[m[1]] = ok; }); }
			return real(u, o); }; })()`)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	p.until("nomi hali kelmagan", refID(wfield("item"))+` === `+js(olma)+` && !!gates[`+js(olma)+`]`)
	p.do(`window.timed = true`)
	p.fill("go", wfield("go"), "y")
	p.tab()
	p.until("taymer darhol qöydi", refID(wfield("item"))+` === `+js(nok))
	p.pickRef("tovar", wfield("item"), "Uzum")
	p.do(`(Object.values(gates).forEach((ok) => ok()), new Promise((r) => setTimeout(r, 500)))`)
	if got := p.str(refID(wfield("item")) + ` + " " + (` + wfield("item") + `).value + " " + fg`); got != uzum+" Uzum 0" {
		t.Errorf("tanlangan tovar, nomi va foydalanuvçi nomidan ketgan sörovlar: %s, kutilgan %s Uzum 0", got, uzum)
	}
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Xususiyatlar: "yöq" deb berilgan belgi berilmaganidan farq qiladi; skript jadval qatoriga JSON matn qöysa ham köçadi.
func TestUI_FormCharsRoundTrip(t *testing.T) {
	a := watchApp(t, `header:
  - {name: specs, type: ref, ref: ChartOfCharacteristics.Flags, `+wname("Specs")+`}
  - {name: status, type: string, length: 100, optional: true, `+wname("Status")+`}
tabular_sections:
  rows:
    - {name: title, type: string, length: 50, optional: true}
    - {name: specs, type: ref, ref: ChartOfCharacteristics.Flags}
form_commands:
  - name: look
    `+wname("Look")+`
    script: |
      set_header({status: "[" + header.specs + "]"})
  - name: fill
    `+wname("Fill")+`
    script: |
      set_rows("rows", [{title: "a", specs: header.specs}])
`)
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{"specs": map[string]any{"color": "a&b", "taxable": false}}})
	p := newPage(t, a.url)
	p.open("/#/document/Watch/" + id)
	status := wfield("status")
	look := func(what, want string) {
		t.Helper()
		p.do(`((e) => { e.value = ""; })(` + status + `)`)
		p.click(what, cmd("cmd:look"))
		p.until(what+": "+want, status+`?.value === `+js(want))
	}
	p.until("forma", `!!`+cmd("cmd:look"))
	look("saqlangani", `[{"color":"a\u0026b","taxable":false}]`)
	box := `document.querySelector("main .doc-form input[type=checkbox]")`
	p.click("belgi", box)
	look("ha", `[{"color":"a\u0026b","taxable":true}]`)
	p.click("belgi", box)
	look("yana yöq", `[{"color":"a\u0026b","taxable":false}]`)
	p.click("töldiriş", cmd("cmd:fill"))
	p.until("qatorga tuşdi", `[...document.querySelectorAll("main tbody input")].some((e) => e.value === "a&b")`)
	p.click("saqlaş", cmd("save"))
	p.toast("common.saved")
	var doc struct {
		Header   map[string]any
		Sections map[string][]map[string]any
	}
	a.call("GET", "/documents/Watch/"+id, nil, &doc)
	row := strings.ReplaceAll(fmt.Sprint(doc.Sections["rows"][0]["specs"]), `\u0026`, "&") // qatordagisi - JSON matn
	if got := fmt.Sprint(doc.Header["specs"], " ", row); got != `map[color:a&b taxable:false] {"color":"a&b","taxable":false}` {
		t.Errorf("saqlangani: %s", got)
	}
	p.open("/?2#/document/Watch/" + id)
	p.until("qayta oçilganda ham bor", `[...document.querySelectorAll("main tbody input")].some((e) => e.value === "a&b")`)
}

const calcDoc = `header:
  - {name: n, type: int, optional: true, synonyms: {ru: N, uz-Cyrl: N, uz-Latn: N, en: N}}
  - {name: twice, type: decimal, precision: 15, scale: 0, formula: "n * 2", optional: true, synonyms: {ru: Twice, uz-Cyrl: Twice, uz-Latn: Twice, en: Twice}}
  - {name: seen, type: string, length: 40, optional: true, synonyms: {ru: Seen, uz-Cyrl: Seen, uz-Latn: Seen, en: Seen}}
form_commands:
  - name: live
    every: 1s
    button: false
    script: |
      set_header({seen: string(header.n) + "/" + string(header.twice)})
  - name: hand
    synonyms: {ru: Hand, uz-Cyrl: Hand, uz-Latn: Hand, en: Hand}
    script: |
      set_header({seen: "q" + string(header.n) + "/" + string(header.twice)})
`

// Formula hisobi yiqilsa formada eski yiğindi qoladi: taymer ham, buyruq ham uni yangi son bilan birga öqimaydi, böş
// yiğindi bilan işlayveradi. Aloqa tiklangaç hisob özi qayta söraladi.
func TestUI_FormComputeFailed(t *testing.T) {
	a := watchApp(t, calcDoc)
	p := newPage(t, a.url)
	seen, n := wfield("seen"), wfield("n")
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.off = false; window.tries = 0; window.all = [];
		window.fetch = async (u, o) => { if (off && String(u).includes("/compute")) { tries++; throw new TypeError("uzildi"); } return real(u, o); };
		setInterval(() => { const e = state.meta && ` + seen + `; if (e && all.at(-1) !== e.value) all.push(e.value); }, 20); })()`)
	p.do(`location.hash = "#/document/Watch/new"`)
	p.until("forma", `!!`+n)
	p.fill("n", n, "1")
	p.tab()
	p.until("taymer", seen+`.value === "1/2"`)
	p.do(`window.off = true, window.all = [], 0`)
	p.fill("n", n, "3")
	p.tab()
	p.until("hisob yiqildi va qayta urinyapti", `tries >= 2`)
	p.click("buyruq", cmd("cmd:hand"))
	p.until("buyruq yiğindisiz işladi", seen+`.value === "q3/" || document.querySelector("main .alert.err")?.textContent`)
	if got := p.str(`document.querySelector("main .alert.err:not([hidden])")?.textContent || ""`); got != "" {
		t.Errorf("hisob kelmagani uçun mustaqil buyruq bajarilmadi: %s", got)
	}
	p.until("taymer ham", seen+`.value === "3/"`)
	if got := p.str(`all.filter((s) => /3.2$/.test(s)).join()`); got != "" {
		t.Errorf("yangi son eski yiğindi bilan öqildi: %s", got)
	}
	p.do(`window.off = false`)
	p.until("özi tiklandi", seen+`.value === "3/6"`)
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Javobi kelmagan on_change muddat tugagaç uziladi: xatosi aytiladi, taymerlar davom etadi.
func TestUI_FormTimerAfterHungOnChange(t *testing.T) {
	a := watchApp(t, `header:
  - {name: item, type: string, length: 50, optional: true, `+wname("Item")+`}
  - {name: n, type: int, optional: true, `+wname("N")+`}
on_change:
  item: |
    set_header({n: 5})
form_commands:
  - name: live
    every: 1s
    button: false
    script: |
      user_message("x")
`)
	p := newPage(t, a.url)
	p.open("/")
	p.do(holdCommands)
	p.do(`(() => { const real = window.fetch; window.fetch = (u, o) => (String(u).endsWith("/on-change") ? new Promise((_, no) => { if (o.signal) o.signal.addEventListener("abort", () => no(new DOMException("x", "TimeoutError"))); }) : real(u, o)); })(), timerLimit = 1500, 0`)
	p.do(`location.hash = "#/document/Watch/new"`)
	p.until("taymer yurdi", `sent.length >= 1`)
	p.fill("item", wfield("item"), "A")
	p.tab()
	p.toast("errors.no_connection")
	p.do(`window.k = sent.length, 0`)
	p.until("taymer davom etdi", `sent.length > k`)
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Taymerning özgarişi "kim tahrirlayapti" xabarida ham fon belgisi bilan ketadi; yaşirin yorliqda çiqqan xato qaytilganda aytiladi.
func TestUI_FormTimerQuietEditing(t *testing.T) {
	a := watchApp(t, `header:
  - {name: note, type: string, length: 50, optional: true, `+wname("Note")+`}
  - {name: mode, type: string, length: 50, optional: true, `+wname("Mode")+`}
form_commands:
  - name: live
    every: 1s
    button: false
    script: |
      if header.mode == "xato" { reject("Tarozi yöq") }
      set_header({note: header.note == "a" ? "b" : "a"})
`)
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{"note": "a"}})
	p := newPage(t, a.url)
	p.expectError("422", "400")
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.ed = []; window.cmds = 0; window.stopAt = null;
		window.fetch = async (u, o) => { u = String(u);
			if (u.endsWith("/editing")) ed.push(JSON.parse(o.body).state + (o.headers["X-Irmoq-Background"] ? "-fon" : ""));
			if (u.includes("/command")) { cmds++; if (stopAt) await stopAt; }
			return real(u, o); }; })()`)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	p.until("almaşib turibdi", `ed.length >= 4`)
	if got := p.str(`ed.slice(1).filter((s) => !s.endsWith("-fon")).join()`); got != "" {
		t.Errorf("taymer özgarişi foydalanuvçi nomidan ketdi: %s", p.str(`ed.join()`))
	}
	p.fill("mode", wfield("mode"), "xato")
	p.do(`window.stopAt = new Promise((ok) => { window.free = ok; }), window.cmds = 0`)
	p.tab()
	p.until("sörov yölda", `cmds === 1`)
	hidden := func(v string) string {
		return `(Object.defineProperty(document, "hidden", { configurable: true, get: () => ` + v + ` }), document.dispatchEvent(new Event("visibilitychange")), true)`
	}
	toast := `document.getElementById("toast")`
	p.until("yaşirildi", hidden("true"))
	p.do(`(stopAt = null, free(), new Promise((r) => setTimeout(r, 700)))`)
	if p.str(toast+`.textContent.includes("Tarozi")`) != "false" {
		t.Error("xato yaşirin yorliqda çiqib ketdi")
	}
	p.until("qaytildi", hidden("false"))
	p.until("xato aytildi", `!`+toast+`.hidden && `+toast+`.textContent.includes("Tarozi")`)
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Saqlaş ketayotganda maydonlar yopiq (yozilgani javobdan keyin yöqolardi); rad etilsa yozişda davom etiladi. Röyxatga
// qaytilgandan keyin tugagan ötkaziş röyxatda körinadi.
func TestUI_FormSavePending(t *testing.T) {
	a := startAppWith(t, func(dir string) { stockNonNegative(t, dir) })
	r := a.seed()
	id := a.receiptID(r, "10", false)
	p := newPage(t, a.url)
	qty := cell(0, 1)
	p.open("/#/document/Receipt/" + id)
	p.until("forma", `(`+qty+`)?.value.startsWith("10") && dirtyGuard?.snap && `+holdJS)
	p.fill("miqdor", qty, "5")
	p.until("sekin", `(__hold("api", ([m]) => m === "PUT"), true)`)
	p.do(`document.dispatchEvent(new KeyboardEvent("keydown", { key: "s", ctrlKey: true, bubbles: true }))`)
	p.until("sörov ketdi", `__calls.length === 1`)
	p.until("yozib bölmaydi", `(`+qty+`).closest("[inert]") && document.activeElement === document.body`)
	p.until("saqlandi", `(__free(), true)`)
	p.toast("common.saved")
	p.until("qayta oçildi", `(`+qty+`)?.value.startsWith("5") && !(`+qty+`).closest("[inert]") && dirtyGuard?.snap`)

	// Rad etilsa forma oçiladi, fokus joyida.
	p.do(`window.__api = api, api = async (m, u, ...x) => { if (m === "PUT") throw new Error("rad"); return __api(m, u, ...x); }, 0`)
	p.fill("miqdor", qty, "7")
	p.do(`document.dispatchEvent(new KeyboardEvent("keydown", { key: "s", ctrlKey: true, bubbles: true }))`)
	p.until("rad etildi", `document.querySelector("main .alert.err")?.textContent.includes("rad") && !(`+qty+`).closest("[inert]") && document.activeElement === `+qty+` && (`+qty+`).value.startsWith("7")`)
	p.do(`api = __api, 0`)

	// Ötkaziş yölda, foydalanuvçi röyxatga qaytdi.
	p.until("sekin", `(__calls.length = 0, __hold("api", ([m, u]) => m === "POST" && u.endsWith("/post")), true)`)
	p.click("ötkaziş", cmd("post"))
	p.until("ötkaziş ketdi", `__calls.length === 1`)
	p.do(`dirtyGuard = null, location.hash = "#/document/Receipt"`)
	row := `document.querySelector('main tbody tr[data-id="` + id + `"]')`
	p.until("röyxatda qoralama", `!!`+row+` && !`+row+`.querySelector(".badge.ok")`)
	p.do(`document.activeElement.blur(), __free()`)
	p.until("röyxat yangilandi", `!!`+row+`?.querySelector(".badge.ok")`)
}

// Havolaning nomi hali kelmagan maydonda turib Ctrl+S bosilsa qiymat öçmaydi; foydalanuvçi matnni özi öçirsa - böşaydi.
func TestUI_FormSaveLateLabel(t *testing.T) {
	a := watchApp(t, `header:
  - {name: item, type: ref, ref: Catalog.Items, optional: true, `+wname("Item")+`}
`)
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	olma := a.create("/catalogs/Items", map[string]any{"title": "Olma", "unit": unit, "price": "1.00"})
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{"item": olma}})
	saved := func() string {
		var doc struct{ Header map[string]any }
		a.call("GET", "/documents/Watch/"+id, nil, &doc)
		return fmt.Sprint(doc.Header["item"])
	}
	p := newPage(t, a.url)
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.puts = 0; const wait = new Promise((ok) => { window.free = ok; });
		window.fetch = async (u, o) => { if (/catalogs\/Items\/[0-9a-f-]{36}$/.test(String(u))) await wait;
			const r = await real(u, o); if (o && o.method === "PUT") puts++; return r; }; })()`)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	item, ctrlS := wfield("item"), `document.dispatchEvent(new KeyboardEvent("keydown", { key: "s", ctrlKey: true, bubbles: true }))`
	p.until("forma", refID(item)+` === `+js(olma)+` && `+item+`.value === ""`)
	p.click("maydon", item)
	p.do(ctrlS)
	p.until("saqlandi", `puts === 1`)
	if got := saved(); got != olma {
		t.Errorf("nomi kelmagan tovar saqlaşda öçdi: %s", got)
	}
	p.do(`free()`)
	p.until("nomi keldi", item+`?.value === "Olma"`)
	p.fill("tozalaş", item, " ")
	p.do(ctrlS)
	p.until("saqlandi", `puts === 2`)
	if got := saved(); got != "<nil>" {
		t.Errorf("foydalanuvçi öçirgan tovar saqlanib qoldi: %s", got)
	}
}

// on_change ga server javob bermagan bölsa hujjat eski narx bilan saqlanmaydi: saqlaşda qayta söraladi, yana javob bölmasa forma
// xatosi bilan oçiq qoladi. Orada foydalanuvçi özi yozgan qiymatni qayta sörov bosmaydi. Skriptning rad javobi saqlaşni töxtatmaydi.
func TestUI_FormSaveLostOnChange(t *testing.T) {
	a := watchApp(t, `header:
  - {name: item, type: string, length: 50, optional: true, `+wname("Item")+`}
  - {name: price, type: int, optional: true, `+wname("Price")+`}
  - {name: note, type: string, length: 50, optional: true, `+wname("Note")+`}
on_change:
  item: |
    if header.item == "yomon" { reject("Bunday tovar yöq") }
    set_header({price: 100, note: "skript"})
`)
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{"item": "A", "price": 10, "note": "eski"}})
	saved := func() string {
		var doc struct{ Header map[string]any }
		a.call("GET", "/documents/Watch/"+id, nil, &doc)
		return fmt.Sprint(doc.Header["item"], " ", doc.Header["price"], " ", doc.Header["note"])
	}
	p := newPage(t, a.url)
	p.expectError("422")
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.off = false; window.tries = 0; window.puts = 0;
		window.fetch = async (u, o) => { if (String(u).endsWith("/on-change")) { tries++; if (off) throw new TypeError("uzildi"); }
			const r = await real(u, o); if (o && o.method === "PUT") puts++; return r; }; })()`)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	item, price, note := wfield("item"), wfield("price"), wfield("note")
	alert := `document.querySelector("main .alert.err")?.textContent`
	p.until("forma", item+`?.value === "A"`)
	p.do(`off = true, 0`)
	p.fill("tovar", item, "B")
	p.tab()
	p.until("javob yöq", `tries === 1`)
	p.toast("errors.no_connection")
	p.fill("izoh", note, "özim")
	p.click("saqlaş", cmd("save"))
	p.until("xato formada", alert+`?.includes(t("errors.no_connection"))`)
	if got := p.str(`tries + " " + puts + " " + (` + price + `).value`); got != "2 0 10" {
		t.Errorf("urinişlar, saqlaşlar, narx: %s, kutilgan 2 0 10", got)
	}
	p.do(`off = false, 0`)
	p.click("saqlaş", cmd("save"))
	p.until("saqlandi", `puts === 1`)
	if got := saved(); got != "B 100 özim" {
		t.Errorf("saqlangani: %s, kutilgan B 100 özim", got)
	}
	p.until("forma", item+`?.value === "B" && !`+item+`.closest("[inert]")`)
	p.fill("tovar", item, "yomon")
	p.tab()
	p.until("rad etildi", `document.getElementById("toast").textContent.includes("Bunday tovar")`)
	p.click("saqlaş", cmd("save"))
	p.until("saqlandi", `puts === 2`)
	if got := saved(); got != "yomon 100 özim" {
		t.Errorf("saqlangani: %s, kutilgan yomon 100 özim", got)
	}
}

// Javobi yöqolgan on_change ning örnini yangisi bosgan bölsa u saqlaşda qaytarilmaydi: add_row ikkinçi qatorni qöşmaydi.
// Qaytarilgan set_rows esa foydalanuvçi şu orada qölda yozgan narxni bosmaydi.
func TestUI_FormSaveLostRows(t *testing.T) {
	a := watchApp(t, `header:
  - {name: item, type: string, length: 50, optional: true, `+wname("Item")+`}
  - {name: rate, type: string, length: 50, optional: true, `+wname("Rate")+`}
tabular_sections:
  rows:
    - {name: title, type: string, length: 50, optional: true}
    - {name: price, type: int, optional: true}
on_change:
  item: |
    add_row("rows", {title: header.item, price: 10})
  rate: |
    out := []
    for r in section_rows("rows") { out = append(out, {title: r.title + "*", price: 100}) }
    set_rows("rows", out)
`)
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{"item": "A"}})
	saved := func() string {
		var doc struct{ Sections map[string][]map[string]any }
		a.call("GET", "/documents/Watch/"+id, nil, &doc)
		var out []string
		for _, r := range doc.Sections["rows"] {
			out = append(out, fmt.Sprint(r["title"], " ", r["price"]))
		}
		return strings.Join(out, ", ")
	}
	p := newPage(t, a.url)
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.lose = 0; window.tries = 0; window.puts = 0;
		window.fetch = async (u, o) => { if (String(u).endsWith("/on-change")) { tries++; if (lose) { lose--; await new Promise((ok) => { window.drop = ok; }); throw new TypeError("uzildi"); } }
			const r = await real(u, o); if (o && o.method === "PUT") puts++; return r; }; })()`)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	item, rate, title, price := wfield("item"), wfield("rate"), cell(0, 0), cell(0, 1)
	p.until("forma", item+`?.value === "A"`)
	p.do(`lose = 1, 0`)
	p.fill("tovar", item, "B")
	p.tab()
	p.until("sörov yölda", `tries === 1 && !!window.drop`)
	p.fill("tovar", item, "C")
	p.tab()
	p.do(`drop()`)
	p.until("yangisi qöşdi", `tries === 2 && (`+title+`)?.value === "C"`)
	p.click("saqlaş", cmd("save"))
	p.until("saqlandi", `puts === 1`)
	if got := saved(); got != "C 10" {
		t.Errorf("örni bosilgan on_change saqlaşda qaytarildi: %s, kutilgan C 10", got)
	}

	p.until("qayta oçildi", `(`+title+`)?.value === "C" && !(`+title+`).closest("[inert]") && dirtyGuard?.snap`)
	p.do(`lose = 1, tries = 0, drop = null, 0`)
	p.fill("kurs", rate, "x")
	p.tab()
	p.until("sörov yölda", `tries === 1 && !!window.drop`)
	p.fill("narx", price, "120")
	p.tab()
	p.do(`drop()`)
	p.toast("errors.no_connection")
	p.click("saqlaş", cmd("save"))
	p.until("saqlandi", `puts === 2`)
	if got := saved(); got != "C* 120" {
		t.Errorf("qayta söralgan set_rows: %s, kutilgan C* 120", got)
	}
}

// Formulani server rad etsa (butun son örnida matn) buyruqlar va taymer töxtamaydi, lekin eski yiğindini ham körmaydi: böş keladi.
func TestUI_FormCommandBadFormula(t *testing.T) {
	a := watchApp(t, calcDoc+`  - name: reset
    synonyms: {ru: Reset, uz-Cyrl: Reset, uz-Latn: Reset, en: Reset}
    script: |
      set_header({n: 1})
`)
	p := newPage(t, a.url)
	p.expectError("400")
	p.open("/#/document/Watch/new")
	seen, n := wfield("seen"), wfield("n")
	p.until("forma", `!!`+n)
	p.fill("n", n, "2")
	p.tab()
	p.until("taymer", seen+`.value === "2/4"`)
	p.fill("n", n, "abc")
	p.tab()
	p.until("taymer eski yiğindisiz öqidi", seen+`.value === "abc/"`)
	p.click("buyruq", cmd("cmd:hand"))
	p.until("buyruq ham", seen+`.value === "qabc/" || document.querySelector("main .alert.err")?.textContent`)
	if got := p.str(`document.querySelector("main .alert.err:not([hidden])")?.textContent || ""`); got != "" {
		t.Errorf("buyruq bajarilmadi: %s", got)
	}
	p.click("tuzatadigan buyruq", cmd("cmd:reset"))
	p.until("tuzatildi", n+`.value === "1" && `+seen+`.value === "1/2"`)

	// Qölda tuzatilgaç darhol bosilgan buyruq yangi yiğindini kutadi.
	p.do(`(window.all = [], setInterval(() => { const e = ` + seen + `; if (e && all.at(-1) !== e.value) all.push(e.value); }, 20), 0)`)
	p.fill("n", n, "xyz")
	p.tab()
	p.until("yana yiğindisiz", seen+`.value === "xyz/"`)
	p.fill("n", n, "5")
	p.tab()
	p.click("buyruq", cmd("cmd:hand"))
	p.until("buyruq işladi", `all.some((s) => s.startsWith("q5/"))`)
	if got := p.str(`all.find((s) => s.startsWith("q5/"))`); got != "q5/10" {
		t.Errorf("tuzatilgan son: %s, kutilgan q5/10", got)
	}
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Taymer hujjat havolasini almaştirsa uning on_change natijasi ham fonda qöyiladi: "kim tahrirlayapti" va tovar nomi sörovlari
// sessiyani uzaytirmaydi. Tovar nomi yuklangan röyxatda bölmasa ham şunday.
func TestUI_FormTimerOnChangeQuiet(t *testing.T) {
	a := watchApp(t, `header:
  - {name: src, type: ref, ref: Document.Watch, optional: true, `+wname("Src")+`}
  - {name: item, type: ref, ref: Catalog.Items, optional: true, `+wname("Item")+`}
  - {name: target, type: string, length: 40, optional: true, `+wname("Target")+`}
  - {name: mode, type: string, length: 40, optional: true, `+wname("Mode")+`}
  - {name: mark, type: string, length: 40, optional: true, `+wname("Mark")+`}
on_change:
  src: |
    if header.src != "" && header.mode == "x" {
      r := query.run("SELECT i.id AS id FROM Catalog.Items AS i", {})
      set_header({item: r[0].id})
    } else if header.src != "" {
      set_header({src: "", mark: header.mark == "" ? "1" : ""})
    }
form_commands:
  - name: live
    every: 1s
    button: false
    script: |
      if header.src == "" { set_header({src: header.target}) }
`)
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	olma := a.create("/catalogs/Items", map[string]any{"title": "Olma", "unit": unit, "price": "1.00"})
	other := a.create("/documents/Watch", map[string]any{"header": map[string]any{}})
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{"target": other}})
	p := newPage(t, a.url)
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.ed = []; window.names = [];
		window.fetch = async (u, o) => { u = String(u); const by = (o && o.headers || {})["X-Irmoq-Background"] ? "fon" : "foydalanuvçi";
			if (u.endsWith("/editing")) ed.push(JSON.parse(o.body).state + "-" + by);
			if (/catalogs\/Items\/[0-9a-f-]{36}$/.test(u)) names.push(by);
			const r = await real(u, o); if (u.endsWith("/on-change")) await new Promise((ok) => setTimeout(ok, 600)); return r; }; })()`)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	p.until("almaşib turibdi", `ed.length >= 4`)
	if got := p.str(`ed.slice(1).filter((s) => !s.endsWith("-fon")).join()`); got != "" {
		t.Errorf("taymer özgarişi foydalanuvçi nomidan ketdi: %s", p.str(`ed.join()`))
	}
	p.do(`state.refs.set("Items", Promise.resolve(new Map())), 0`)
	p.fill("tartib", wfield("mode"), "x")
	p.tab()
	p.until("tovar qöyildi", refID(wfield("item"))+` === `+js(olma)+` && `+wfield("item")+`.value === "Olma"`)
	if got := p.str(`names.join()`); got != "fon" {
		t.Errorf("tovar nomi sörovi: %s, kutilgan fon", got)
	}
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Sessiya tugab qayta kirilgandan keyin yuborilgan sörovning ham kutiş çegarasi bor: osilib qolsa uziladi.
func TestUI_RequestLimitAfterLogin(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.n = 0; loginDialog = async () => { await sleep(700); return true; };
		window.fetch = (u, o) => (String(u) !== "/api/v1/osilgan" ? real(u, o) : ++n === 1 ? Promise.resolve(new Response('{"code":"auth_required"}', { status: 401 }))
			: new Promise((_, no) => { if (!o.signal || o.signal.aborted) return; window.live = true; o.signal.addEventListener("abort", () => no(new DOMException("x", "TimeoutError"))); }));
		window.out = ""; api("POST", "/api/v1/osilgan", {}, { user: true, limit: 500 }).catch((e) => { out = String(!!e.offline); }); })()`)
	p.until("qayta yuborilgani uzildi", `n === 2 && live && out === "true"`)
}
