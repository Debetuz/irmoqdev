package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Forma taymeri (form_commands: every, 2026-12-31): forma oçiq turganda qiymat özi yangilanadi, foydalanuvçining işiga
// xalaqit bermaydi va forma yopilgaç sörov qolmaydi.
const timerDoc = `kind: document
name: Watch
header:
  - {name: note, type: string, length: 50, optional: true, synonyms: {ru: "Заметка", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
  - {name: n, type: int, optional: true, synonyms: {ru: "Всего", uz-Cyrl: "Жами", uz-Latn: "Jami", en: "Total"}}
  - {name: m, type: int, optional: true, synonyms: {ru: "До двух", uz-Cyrl: "Иккигача", uz-Latn: "Ikkigaça", en: "Until two"}}
tabular_sections:
  rows:
    - {name: title, type: string, length: 50, optional: true}
form_commands:
  - name: live
    every: 1s
    button: false
    script: |
      if header.note == "xato" { reject("Kurs olinmadi") }
      total := query.run("SELECT COUNT(*) AS n FROM Catalog.Units")[0].n
      set_header({n: total})
      if header.note == "bosma" { set_header({note: "skript"}) }
      out := []
      for r in query.run("SELECT title FROM Catalog.Units ORDER BY title") { out = append(out, {title: r.title}) }
      set_rows("rows", out)
  - name: once
    every: 1s
    synonyms: {ru: "Считать", uz-Cyrl: "Санаш", uz-Latn: "Sanaş", en: "Count"}
    script: |
      total := query.run("SELECT COUNT(*) AS n FROM Catalog.Units")[0].n
      set_header({m: total})
      if total >= 2 { stop_timer() }
`

// countTimers - taymer sörovlari: window.tm[buyruq] - yuborilgani; javob window.tmDelay ms keçikadi.
const countTimers = `(() => { const real = window.fetch; window.tm = { live: 0, once: 0 }; window.tmBodies = []; window.tmDelay = 0;
  window.fetch = async (u, o) => { if (!String(u).includes("/command")) return real(u, o);
    const b = JSON.parse(o.body); tm[b.command]++; tmBodies.push((o.headers || {})["X-Irmoq-Background"] || ""); if (tmDelay) await new Promise((r) => setTimeout(r, tmDelay)); return real(u, o); }; })()`

func timerApp(t *testing.T) *app {
	return startAppWith(t, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "documents", "watch.yaml"), []byte(timerDoc), 0o644); err != nil {
			t.Fatal(err)
		}
	})
}

func TestUI_FormTimer(t *testing.T) {
	a := timerApp(t)
	unit := func(title string) { a.create("/catalogs/Units", map[string]any{"title": title}) }
	unit("dona")
	id := a.create("/documents/Watch", map[string]any{"header": map[string]any{"note": "bor", "n": 1, "m": 1},
		"sections": map[string]any{"rows": []any{map[string]any{"title": "dona"}}}})
	p := newPage(t, a.url)
	n, m, note := field("documents", "Watch", "n"), field("documents", "Watch", "m"), field("documents", "Watch", "note")

	// Qiymat özgarmasa forma "özgartirilgan" bölmaydi, qatorlar ham qayta çizilmaydi.
	p.open("/")
	p.do(countTimers)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	p.until("surat olindi", `dirtyGuard && dirtyGuard.snap !== null`)
	p.do(`window.firstRow = document.querySelector("main tbody tr")`)
	p.until("taymer işladi", `tm.live >= 2 && tm.once >= 2`)
	if p.str(`isDirty() + " " + (document.querySelector("main tbody tr") === firstRow)`) != "false true" {
		t.Error("özgarişsiz taymer formani özgartirdi")
	}
	if p.str(`String(tmBodies.every((x) => x === "1"))`) != "true" {
		t.Error("taymer sörovi belgisiz ketdi: sessiya muddati uzayadi")
	}
	if p.str(`String(!!`+cmd("cmd:live")+`) + " " + String(!!`+cmd("cmd:once")+`)`) != "false true" {
		t.Error("button: false tugmasi körindi yoki oddiy tugma yöqoldi")
	}

	// Yangi maʼlumot formaga özi tuşadi; stop_timer() faqat öz taymerini töxtatadi.
	unit("kg")
	p.until("qiymat özi yangilandi", "("+n+").value === '2' && ("+m+").value === '2'")
	p.until("qatorlar ham", `[...document.querySelectorAll("main tbody tr")].filter((r) => /dona|kg/.test(r.querySelector("input:not([type=hidden])")?.value || "")).length === 2`)
	p.screenshot("yangilandi")
	p.do(`window.was = { ...tm }`)
	p.until("birinçi taymer davom etadi", `tm.live >= was.live + 2`)
	if got := p.str(`String(tm.once - was.once)`); got != "0" {
		t.Errorf("stop_timer dan keyin %s sörov", got)
	}

	// Tugma töxtagan taymerni qaytadan boşlaydi (ikkinçisi yana özi töxtaydi - şart bajarilgan).
	p.click("tugma", cmd("cmd:once"))
	p.until("tugma işladi", `tm.once === was.once + 1`)

	// Yozilayotgan maydon va sörov davomida özgartirilgan qiymat saqlanadi.
	p.do(`window.tmDelay = 700`)
	p.fill("izoh", note, "bosma")
	p.do(`window.was = { ...tm }, new Promise((r) => setTimeout(r, 1500))`)
	if got := p.str(`String(tm.live - was.live)`); got != "0" {
		t.Errorf("yozib turgan paytda %s sörov ketdi", got)
	}
	p.tab()
	p.until("tasdiqlangaç ketdi", `tm.live > was.live`)
	p.fill("izoh", note, "meniki")
	p.do(`new Promise((r) => setTimeout(r, 1200))`)
	if got := p.str("(" + note + ").value"); got != "meniki" {
		t.Errorf("foydalanuvçi yozgani bosildi: %q", got)
	}
	p.do(`window.tmDelay = 0`)
	p.tab()

	// Dialog oçiq payt kutadi.
	p.do(`document.body.append(h("div", { class: "overlay", id: "ovl" }))`)
	p.do(`new Promise((r) => setTimeout(r, 300))`)
	p.do(`window.was = { ...tm }, new Promise((r) => setTimeout(r, 1800))`)
	if got := p.str(`String(tm.live - was.live)`); got != "0" {
		t.Errorf("dialog oçiq payt %s sörov ketdi", got)
	}
	p.do(`document.getElementById("ovl").remove()`)
	p.until("dialogdan keyin davom", `tm.live > was.live`)

	// Yaşirin yorliq sörov yubormaydi, qaytilgaç davom etadi.
	hide := func(v string) {
		p.do(`Object.defineProperty(document, "hidden", { configurable: true, get: () => ` + v + ` }), document.dispatchEvent(new Event("visibilitychange"))`)
	}
	hide("true")
	p.do(`new Promise((r) => setTimeout(r, 300))`)
	p.do(`window.was = { ...tm }, new Promise((r) => setTimeout(r, 2500))`)
	if got := p.str(`String(tm.live - was.live)`); got != "0" {
		t.Errorf("yaşirin yorliqdan %s sörov ketdi", got)
	}
	hide("false")
	p.until("qaytgaç davom", `tm.live > was.live`)

	// Forma yopildi: boşqa sörov yöq.
	p.do(`dirtyGuard = null, location.hash = "#/document/Watch"`)
	p.until("röyxat", `document.querySelector("main h1")?.textContent === lbl(metaOf("documents", "Watch")) && !document.querySelector(".doc-form")`)
	p.do(`new Promise((r) => setTimeout(r, 300))`)
	p.do(`window.was = { ...tm }, new Promise((r) => setTimeout(r, 2500))`)
	if got := p.str(`(tm.live - was.live) + " " + (tm.once - was.once)`); got != "0 0" {
		t.Errorf("yopilgan formadan sörov: %s", got)
	}

	// Ötkazilgan hujjatda taymer yöq.
	a.call("POST", "/documents/Watch/"+id+"/post", map[string]any{}, nil)
	p.do(`location.hash = "#/document/Watch/` + id + `"`)
	p.until("ötkazilgan hujjat", cmd("unpost"))
	p.do(`new Promise((r) => setTimeout(r, 2500))`)
	if got := p.str(`(tm.live - was.live) + " " + (tm.once - was.once)`); got != "0 0" {
		t.Errorf("ötkazilgan hujjatdan sörov: %s", got)
	}
}

// Xato bir marta körsatiladi va sörov siyraklaşadi; tuzalgaç taymer özi davom etadi.
func TestUI_FormTimerError(t *testing.T) {
	a := timerApp(t)
	a.create("/catalogs/Units", map[string]any{"title": "dona"})
	p := newPage(t, a.url)
	p.expectError("422", "400")
	p.open("/")
	p.do(countTimers)
	p.do(`(() => { window.toasts = 0; new MutationObserver(() => { if (document.getElementById("toast").textContent.includes("Kurs")) toasts++; }).observe(document.getElementById("toast"), { childList: true }); })()`)
	p.do(`location.hash = "#/document/Watch/new"`)
	note := field("documents", "Watch", "note")
	p.until("forma", `!!(`+note+`)`)
	p.fill("izoh", note, "xato")
	p.tab()
	p.until("xato çiqdi", `toasts === 1`)
	p.do(`window.was = { ...tm }, new Promise((r) => setTimeout(r, 5000))`)
	if got := p.str(`String(tm.live - was.live)`); got != "1" { // 2 va 4 soniya: 5 soniyada bitta (tezlaşmasa beşta edi)
		t.Errorf("xatodan keyin 5 soniyada %s sörov, kutilgan 1", got)
	}
	if got := p.str(`String(toasts)`); got != "1" {
		t.Errorf("bir xil xato %s marta körsatildi", got)
	}
	p.fill("izoh", note, "tuzaldi")
	p.tab()
	p.until("taymer davom etdi", "("+field("documents", "Watch", "n")+").value === '1'")
}

// Taymer natijasi u hisoblangan qiymatlarga tegişli: orada nimadir özgarsa eskisi qöyilmaydi. Ortidan ketadigan formula
// sörovi ham sessiyani uzaytirmaydi, sessiya tugagan bölsa kiriş oynasi özi oçilmaydi.
func TestUI_FormTimerStale(t *testing.T) {
	names := func(s string) string {
		return `synonyms: {ru: "` + s + `", uz-Cyrl: "` + s + `", uz-Latn: "` + s + `", en: "` + s + `"}`
	}
	a := startAppWith(t, func(dir string) {
		doc := `kind: document
name: Watch
header:
  - {name: item, type: string, length: 50, optional: true, ` + names("Item") + `}
  - {name: price, type: string, length: 50, optional: true, ` + names("Price") + `}
  - {name: n, type: int, optional: true, ` + names("N") + `}
  - {name: twice, type: decimal, precision: 15, scale: 0, formula: "n * 2", optional: true, ` + names("Twice") + `}
  - {name: flag, type: bool, ` + names("Flag") + `}
  - {name: extra, type: string, length: 50, optional: true, visible_when: [{field: flag, equals: true}], ` + names("Extra") + `}
form_commands:
  - name: price
    every: 1s
    button: false
    script: |
      if header.item { set_header({price: "p-" + header.item, flag: header.item == "B"}) }
  - name: one
    every: 1s
    button: false
    script: |
      if header.item == "add" { set_header({n: int(header.n) + 1}) }
  - name: two
    every: 1s
    button: false
    script: |
      if header.item == "add" { set_header({n: int(header.n) + 1}) }
`
		if err := os.WriteFile(filepath.Join(dir, "documents", "watch.yaml"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	p.expectError("401")
	f := func(n string) string { return "(" + field("documents", "Watch", n) + ")" }
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.sent = []; window.fly = 0; window.most = 0; window.hold = null; window.held = 0; window.mode = "";
		window.fetch = async (u, o) => { const cmd = String(u).includes("/command"), calc = String(u).includes("/compute");
			if (!cmd && !calc) return real(u, o);
			sent.push({ cmd, bg: o.headers["X-Irmoq-Background"] || "" });
			if (!cmd) return real(u, o);
			most = Math.max(most, ++fly);
			try {
				if (mode === "401") return new Response(JSON.stringify({ error: "x", code: "auth_required" }), { status: 401 });
				const r = await real(u, o);
				if (hold && JSON.parse(o.body).command === "price") { held++; await hold; }
				return r;
			} finally { fly--; } }; })()`)
	p.do(`location.hash = "#/document/Watch/new"`)
	p.until("forma", `!!(`+f("item")+`)`)

	// Javob yölda turganda boşqa tovar tanlandi: eski tovarning narxi qöyilmaydi.
	p.do(`window.hold = new Promise((r) => { window.release = r; }), 0`)
	p.fill("item", f("item"), "A")
	p.do(`window.held = 0`)
	p.tab()
	p.until("sörov yölda", `held === 1`)
	p.do(`window.seen = [], window.eye = setInterval(() => seen.push(` + f("price") + `.value), 5)`)
	p.fill("item", f("item"), "B")
	p.tab()
	p.do(`window.hold = null, release()`)
	p.until("B narxi", f("price")+`.value === "p-B"`)
	p.do(`clearInterval(eye)`)
	if p.str(`seen.includes("p-A")`) != "false" {
		t.Error("eski tovarning narxi yangi tovarga qöyildi")
	}
	p.until("belgi özgargaç boğliq maydon körinadi", f("extra")+`.offsetParent !== null`)

	// Ikki taymer bitta maydonni oşiradi: har biri oldingisining natijasini köradi, bir vaqtda bitta sörov.
	p.do(`window.most = 0`)
	p.fill("n", f("n"), "0")
	p.fill("item", f("item"), "add")
	p.do(`window.sent = []`)
	p.tab()
	p.until("sonlar oşdi", `+`+f("n")+`.value >= 4`)
	p.until("formula", f("twice")+`.value.replace(/\D/g, "") >= 8`)
	if got := p.str(`String(most)`); got != "1" {
		t.Errorf("bir vaqtda %s taymer sörovi", got)
	}
	// tab bosilgandagi hisoblaş foydalanuvçiniki, qolganlari - fon.
	if got := p.str(`String(sent.filter((x) => !x.bg).length <= 1 && sent.filter((x) => !x.cmd && x.bg).length >= 1)`); got != "true" {
		t.Errorf("fon belgisi: %s", p.str(`JSON.stringify(sent)`))
	}

	// Yaşirilib qaytilgan yorliq yöldagi sörov ustiga ikkinçisini yubormaydi.
	p.do(`window.hold = new Promise((r) => { window.release = r; }), window.held = 0`)
	p.until("price yölda", `held === 1`)
	p.do(`window.most = 0; for (const v of [true, false]) { Object.defineProperty(document, "hidden", { configurable: true, get: () => v }); document.dispatchEvent(new Event("visibilitychange")); }`)
	p.do(`new Promise((r) => setTimeout(r, 1500))`)
	if got := p.str(`fly + " " + most`); got != "1 0" {
		t.Errorf("yaşirilib qaytgaç: %s", got)
	}
	p.do(`window.hold = null, release()`)

	// Sessiya tugadi: taymer özi kiriş oynasini oçmaydi.
	p.do(`window.mode = "401", window.k = sent.length`)
	p.until("401 keldi", `sent.length > k + 1`)
	p.do(`new Promise((r) => setTimeout(r, 300))`)
	if p.str(`String(!!document.querySelector(".overlay"))`) != "false" {
		t.Error("taymer kiriş oynasini oçdi")
	}
}

// Çala kiritilgan sana xom qiymatda böş körinadi: u tugallanguniça taymer sörov yubormaydi va yozilganini öçirmaydi.
func TestUI_FormTimerHalfDate(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		doc := "kind: document\nname: Visit\nheader:\n  - {name: due, type: timestamp, optional: true}\n  - {name: n, type: int, optional: true}\n" +
			"form_commands:\n  - name: live\n    every: 1s\n    button: false\n    script: |\n" +
			"      set_header({n: 5, due: \"2026-03-01T10:00:00Z\"})\n"
		if err := os.WriteFile(filepath.Join(dir, "documents", "visit.yaml"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	due, n := field("documents", "Visit", "due"), field("documents", "Visit", "n")
	p.open("/")
	p.do(`(() => { const real = window.fetch; window.tm = 0; window.tmHold = true;
		window.fetch = async (u, o) => { if (String(u).includes("/command")) { tm++; while (tmHold) await new Promise((r) => setTimeout(r, 20)); } return real(u, o); }; })()`)
	p.do(`location.hash = "#/document/Visit/new"`)
	p.until("birinçi sörov yölda", `tm === 1`)
	p.halfDate("sana", due)
	p.do(`document.activeElement.blur(), window.tmHold = false, new Promise((r) => setTimeout(r, 2500))`)
	if got := p.str(`tm + " " + (` + due + `).validity.badInput + " [" + (` + n + `).value + "]"`); got != "1 true []" {
		t.Errorf("çala sana paytida: %s, kutilgan 1 true []", got)
	}
	p.do(`((e) => { e.value = ""; e.dispatchEvent(new Event("change", { bubbles: true })); })(` + due + `)`)
	p.until("tozalangaç davom etadi", `(`+n+`).value === "5" && (`+due+`).value !== ""`)
}
