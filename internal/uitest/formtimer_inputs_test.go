package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// watchApp - bitta "Watch" hujjati bor dastur: header va form_commands matni YAML da beriladi.
func watchApp(t *testing.T, body string) *app {
	return startAppWith(t, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "documents", "watch.yaml"), []byte("kind: document\nname: Watch\n"+body), 0o644); err != nil {
			t.Fatal(err)
		}
		chars := "kind: chart_of_characteristics\nname: Specs\ncharacteristics:\n  - {name: color, type: string, length: 20, optional: true, synonyms: {en: Color, ru: Color, uz-Cyrl: Color, uz-Latn: Color}}\n  - {name: weight, type: decimal, precision: 10, scale: 2, optional: true}\n"
		flags := "kind: chart_of_characteristics\nname: Flags\ncharacteristics:\n  - {name: color, type: string, length: 20, optional: true}\n  - {name: taxable, type: bool}\n"
		for name, body := range map[string]string{"zz_specs.yaml": chars, "zz_flags.yaml": flags} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func wname(s string) string {
	return `synonyms: {ru: "` + s + `", uz-Cyrl: "` + s + `", uz-Latn: "` + s + `", en: "` + s + `"}`
}

func wfield(n string) string { return "(" + field("documents", "Watch", n) + ")" }

// holdCommands - buyruq va hisoblaş sörovlari: hold[nom] bölsa javob şu Promise tugaguniça keçikadi; sent - yuborilganlari.
const holdCommands = `(() => { const real = window.fetch; window.sent = []; window.hold = {}; window.gate = (k) => { let ok; hold[k] = new Promise((r) => { ok = r; }); hold[k].free = () => { delete hold[k]; ok(); }; return hold[k]; };
	window.fetch = async (u, o) => { u = String(u); const o2 = o || {}, hd = o2.headers || {};
		const k = u.includes("/command") ? JSON.parse(o2.body).command : u.includes("/compute") ? "compute" : u.includes("/images/") ? "image" : "";
		if (!k) return real(u, o);
		const x = { k, bg: hd["X-Irmoq-Background"] || "", body: o2.body ? JSON.parse(o2.body) : null, signal: o2.signal, done: false };
		sent.push(x);
		const wait = window.holdOnly && !holdOnly(x) ? null : hold[k], r = await real(u, k === "image" ? o : { ...o2, signal: undefined });
		if (wait) await Promise.race([wait, new Promise((_, no) => { if (o2.signal) o2.signal.addEventListener("abort", () => no(new DOMException("x", "AbortError"))); })]);
		x.done = true;
		return r; }; })()`

// Formatlangan matn, rasm va xususiyatlar taymer skriptiga ham boradi, orada özgarsa eski natija qöyilmaydi.
func TestUI_FormTimerRichInputs(t *testing.T) {
	a := watchApp(t, `header:
  - {name: body, type: string, format: richtext, optional: true, `+wname("Body")+`}
  - {name: photo, type: string, format: image, optional: true, `+wname("Photo")+`}
  - {name: specs, type: ref, ref: ChartOfCharacteristics.Specs, `+wname("Specs")+`}
  - {name: status, type: string, length: 100, optional: true, `+wname("Status")+`}
form_commands:
  - name: live
    every: 1s
    button: false
    script: |
      s := header.body == "" ? "matnsiz" : "matnli"
      s += header.photo == "" ? " rasmsiz" : " rasmli"
      s += header.specs == "" ? " xossasiz" : " " + header.specs
      set_header({status: s})
  - name: fill
    `+wname("Fill")+`
    script: |
      set_header({body: "<b>Yangi</b> matn", photo: "", specs: {color: "qizil", weight: "2.50"}})
`)
	p := newPage(t, a.url)
	status := wfield("status")
	edit := `document.querySelector("main .rich-edit")`
	color := wfield("specs") // birinçi xususiyat maydoni
	p.open("/")
	p.do(holdCommands)
	p.do(`location.hash = "#/document/Watch/new"`)
	p.until("böş holat", status+`?.value === "matnsiz rasmsiz xossasiz"`)

	// Javob yölda turganda matn yozildi: eski holat qaytib qöyilmaydi.
	p.do(`gate("live"), window.k = sent.length, 0`)
	p.until("sörov yölda", `sent.length === k + 1`)
	p.do(`window.seen = [], window.eye = setInterval(() => { if (` + edit + `.textContent) seen.push(` + status + `.value); }, 5), ` + status + `.value = "", 0`)
	p.fill("matn", edit, "salom")
	p.do(`document.activeElement.blur(), window.sent1 = sent.length, hold.live.free()`)
	p.until("yangi holat", status+`.value === "matnli rasmsiz xossasiz"`)
	if got := p.str(`(clearInterval(eye), seen.some((s) => s.startsWith("matnsiz")))`); got != "false" {
		t.Error("böş matnga hisoblangan holat yozilgan matn ustiga qöyildi")
	}

	// Rasm va xususiyat ham.
	p.until("rasm", `(async () => { const c = document.createElement("canvas"); c.width = c.height = 2; const blob = await new Promise((r) => c.toBlob(r, "image/png"));
		const dt = new DataTransfer(); dt.items.add(new File([blob], "a.png", { type: "image/png" })); const f = document.querySelector("main .img-input input[type=file]"); f.files = dt.files; f.dispatchEvent(new Event("change", { bubbles: true })); return true; })()`)
	p.until("rasm körindi", `document.querySelector("main .img-input img")?.naturalWidth === 2`) // kelgan rasm formani suradi: bosiş boşqa joyga tuşardi
	p.fill("rang", color, "kök")
	p.tab()
	p.until("hammasi bordi", status+`.value === 'matnli rasmli {"color":"kök"}'`)

	// Buyruq ularni özgartira oladi.
	p.click("töldiriş", cmd("cmd:fill"))
	p.until("qöyildi", edit+`.innerHTML === "<b>Yangi</b> matn" && !document.querySelector("main .img-input img") && `+color+`.value === "qizil"`)
	p.until("holat", status+`.value === 'matnli rasmsiz {"color":"qizil","weight":"2.50"}'`)
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Formula hali hisoblanmagan bölsa taymer kutadi: eski yiğindiga qarab notöğri töxtab qolmaydi.
func TestUI_FormTimerWaitsFormula(t *testing.T) {
	a := watchApp(t, `header:
  - {name: go, type: string, length: 10, optional: true, `+wname("Go")+`}
  - {name: n, type: int, optional: true, `+wname("N")+`}
  - {name: twice, type: decimal, precision: 15, scale: 0, formula: "n * 2", optional: true, `+wname("Twice")+`}
  - {name: bad, type: string, length: 40, optional: true, `+wname("Bad")+`}
form_commands:
  - name: first
    every: 1s
    button: false
    script: |
      if header.go == "y" { set_header({n: 2, go: "z"}) }
  - name: second
    every: 1s
    button: false
    script: |
      if header.go == "z" && int(header.twice) != int(header.n) * 2 { set_header({bad: string(header.n) + "/" + string(header.twice)}); stop_timer() }
  - name: hand
    `+wname("Hand")+`
    script: |
      if int(header.twice) != int(header.n) * 2 { set_header({bad: "qölda " + string(header.twice)}) }
`)
	p := newPage(t, a.url)
	p.open("/")
	p.do(holdCommands)
	p.do(`location.hash = "#/document/Watch/new"`)
	p.until("forma", `!!`+wfield("n"))
	p.fill("n", wfield("n"), "1")
	p.tab()
	p.until("formula", wfield("twice")+`.value === "2"`)
	p.do(`gate("compute"), window.holdOnly = (x) => x.body.header.n === "2", 0`) // faqat taymer özgartirgan sonning hisobi keçikadi
	p.fill("go", wfield("go"), "y")
	p.tab()
	p.until("n almaşdi", wfield("n")+`.value === "2" && sent.some((x) => x.k === "compute" && x.body.header.n === "2")`)
	p.do(`new Promise((r) => setTimeout(r, 2200))`)
	if got := p.str(wfield("bad") + ".value"); got != "" {
		t.Errorf("taymer eski formulani öqidi (n/twice): %s", got)
	}
	p.do(`hold.compute.free(), window.k = sent.filter((x) => x.k === "second").length, 0`)
	p.until("formula yangilandi, taymer davom etadi", wfield("twice")+`.value === "4" && sent.filter((x) => x.k === "second").length > k + 1 && `+wfield("bad")+`.value === ""`)

	// Qölda bosilgan buyruq ham yangi formulani kutadi.
	p.fill("n", wfield("n"), "5")
	p.tab()
	p.click("buyruq", cmd("cmd:hand"))
	p.until("formula", wfield("twice")+`.value === "10"`)
	p.do(`new Promise((r) => setTimeout(r, 500))`)
	if got := p.str(wfield("bad") + ".value"); got != "" {
		t.Errorf("buyruq eski formulani öqidi: %s", got)
	}
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Taymer qöşgan qatordagi rasm ham fon sörovi: sessiya muddatini uzaytirmaydi.
func TestUI_FormTimerImageBackground(t *testing.T) {
	a := watchApp(t, `header:
  - {name: note, type: string, length: 50, optional: true}
tabular_sections:
  rows:
    - {name: title, type: string, length: 50, optional: true}
    - {name: photo, type: string, format: image, optional: true}
form_commands:
  - name: live
    every: 1s
    button: false
    script: |
      set_rows("rows", [{title: "a", photo: "0190a1b2-0000-7000-8000-000000000001"}, {title: "b", photo: ""}])
`)
	p := newPage(t, a.url)
	p.expectError("404")
	p.open("/")
	p.do(holdCommands)
	p.do(`location.hash = "#/document/Watch/new"`)
	p.until("rasm söraldi", `sent.some((x) => x.k === "image")`)
	if got := p.str(`sent.filter((x) => x.k === "image" && !x.bg).length`); got != "0" {
		t.Errorf("taymer qöygan rasm belgisiz söraldi: %s", got)
	}
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

const priceDoc = `header:
  - {name: item, type: string, length: 50, optional: true, synonyms: {ru: Item, uz-Cyrl: Item, uz-Latn: Item, en: Item}}
  - {name: price, type: string, length: 50, optional: true, synonyms: {ru: Price, uz-Cyrl: Price, uz-Latn: Price, en: Price}}
  - {name: due, type: timestamp, optional: true, synonyms: {ru: Due, uz-Cyrl: Due, uz-Latn: Due, en: Due}}
form_commands:
  - name: price
    every: 1s
    synonyms: {ru: Get, uz-Cyrl: Get, uz-Latn: Get, en: Get}
    script: |
      if header.item == "xato" { reject("Narx yöq") }
      set_header({price: "p-" + header.item})
      stop_timer()
  - name: other
    every: 1s
    button: false
    script: |
      user_message("x")
`

// Tugma bilan bosilgan buyruq natijasi ham u hisoblangan qiymatlarga tegişli; töxtagan taymer faqat buyruq bajarilsa boşlanadi.
func TestUI_FormCommandStale(t *testing.T) {
	a := watchApp(t, priceDoc)
	p := newPage(t, a.url)
	p.expectError("422", "400")
	p.open("/")
	p.do(holdCommands)
	p.do(`location.hash = "#/document/Watch/new"`)
	btn := cmd("cmd:price")
	count := `sent.filter((x) => x.k === "price").length`
	p.until("özi töxtadi", wfield("price")+`?.value === "p-"`)
	p.fill("item", wfield("item"), "A")
	p.tab()
	p.do(`gate("price"), window.k = ` + count + `, 0`)
	p.click("buyruq", btn)
	p.until("sörov yölda", count+` === k + 1`)
	p.fill("item", wfield("item"), "B")
	p.tab()
	p.do(`window.seen = [], window.eye = setInterval(() => seen.push(` + wfield("price") + `.value), 5), hold.price.free()`)
	p.until("özgargani aytildi", `document.querySelector("main .alert.err")?.textContent.includes(t("doc.command_stale"))`)
	if got := p.str(`(clearInterval(eye), seen.includes("p-A"))`); got != "false" {
		t.Error("eski tovarning narxi yangi tovarga qöyildi")
	}
	p.click("yana", btn)
	p.until("B narxi", wfield("price")+`.value === "p-B" && !document.querySelector("main .alert.err")`)

	// Çala sana: buyruq rad etiladi va töxtagan taymer qaytadan boşlanmaydi.
	p.do(`window.k = ` + count + `, 0`)
	p.halfDate("sana", wfield("due"))
	p.click("buyruq", btn)
	p.until("sana xatosi", `!!document.querySelector("main .alert.err")`)
	p.do(`((e) => { e.value = ""; e.dispatchEvent(new Event("change", { bubbles: true })); })(` + wfield("due") + `)`)
	p.do(`new Promise((r) => setTimeout(r, 2500))`)
	if got := p.str(count + ` - k`); got != "0" {
		t.Errorf("rad etilgan bosişdan keyin %s sörov", got)
	}
	// Skript rad etsa ham.
	p.fill("item", wfield("item"), "xato")
	p.tab()
	p.click("buyruq", btn)
	p.until("skript xatosi", `document.querySelector("main .alert.err")?.textContent.includes("Narx")`)
	p.do(`window.k = ` + count + `, new Promise((r) => setTimeout(r, 2500))`)
	if got := p.str(count + ` - k`); got != "0" {
		t.Errorf("yiqilgan buyruqdan keyin %s sörov", got)
	}
	p.until("çiqiş", `(dirtyGuard = null, true)`)
}

// Javobi kelmagan sörov boşqa taymerlarni töxtatib qöymaydi, forma yopilsa uziladi; yopilayotgan forma xato körsatmaydi.
func TestUI_FormTimerStalled(t *testing.T) {
	a := watchApp(t, priceDoc)
	p := newPage(t, a.url)
	p.expectError("422", "400")
	p.open("/")
	p.do(holdCommands)
	p.do(`timerLimit = 1200, gate("price"), 0`)
	p.do(`location.hash = "#/document/Watch/new"`)
	n := func(k string) string { return `sent.filter((x) => x.k === "` + k + `").length` }
	p.until("birinçisi osilib qoldi", n("price")+` === 1`)
	p.until("ikkinçisi işlayapti", n("other")+` >= 2`)
	if got := p.str(`sent.find((x) => x.k === "price").signal.aborted`); got != "true" {
		t.Error("muddati ötgan sörov uzilmadi")
	}

	// Forma yopildi: yöldagi sörov uziladi.
	p.do(`timerLimit = 60000, window.k = ` + n("price") + `, 0`)
	p.until("yana yölda", n("price")+` > k`)
	p.do(`dirtyGuard = null, location.hash = "#/document/Watch"`)
	p.until("yopilgaç uzildi", `!document.querySelector(".doc-form") && sent.filter((x) => x.k === "price").every((x) => x.signal.aborted)`)

	// Yangi sahifa hali yuklanyapti, eski forma ekranda: şu payt kelgan xato körsatilmaydi.
	p.do(`location.hash = "#/document/Watch/new"`)
	p.until("forma", `!!`+wfield("item"))
	p.fill("item", wfield("item"), "xato")
	p.do(`window.k = ` + n("price") + `, 0`)
	p.tab()
	p.until("sörov yölda", n("price")+` > k && !sent.at(-1).done`)
	p.do(`window.toasts = 0, new MutationObserver(() => { if (document.getElementById("toast").textContent.includes("Narx")) toasts++; }).observe(document.getElementById("toast"), { childList: true }), 0`)
	p.until("sahifa sekin", `(window.slow = new Promise((ok) => { window.go2 = ok; }), window.__api = api, api = async (m, u, ...x) => { if (u.startsWith("/api/v1/documents/Receipt")) await slow; return __api(m, u, ...x); }, dirtyGuard = null, location.hash = "#/document/Receipt", true)`)
	p.do(`new Promise((r) => setTimeout(r, 200))`)
	p.do(`hold.price.free(), new Promise((r) => setTimeout(r, 600))`)
	if got := p.str(`!!document.querySelector(".doc-form") + " " + toasts`); got != "true 0" {
		t.Errorf("yopilayotgan forma xato körsatdi (forma ekranda, xabarlar): %s", got)
	}
	p.do(`api = __api, go2()`)
	p.until("röyxat", `!document.querySelector(".doc-form")`)
}
