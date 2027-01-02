package uitest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// digit - fokusdagi maydonga bitta raqam (matnli klaviatura hodisasi: sana qismlari insertText'ni qabul qilmaydi).
func (p *page) digit(d string) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	for _, arg := range []map[string]any{{"type": "keyDown", "text": d}, {"type": "keyUp"}} {
		arg["key"], arg["windowsVirtualKeyCode"] = d, int(d[0])
		if err := p.b.call(ctx, p.session, "Input.dispatchKeyEvent", arg, nil); err != nil {
			p.t.Fatal(err)
		}
	}
}

// halfDate - sana maydonini çala qoldiradi: böşiga bitta raqam yoziladi, töldirilganining bitta qismi öçiriladi.
func (p *page) halfDate(what, el string) {
	p.t.Helper()
	p.click(what, el)
	if p.str(el+`.value`) == "" {
		p.digit("3")
	} else {
		p.key("Backspace", 8)
	}
	p.until(what+" çala", `(() => { const e = `+el+`; return e.value === "" && e.validity.badInput; })()`)
}

// Çala kiritilgan sanada brauzer böş qiymat beradi. Avval u böş maydon deb olinardi: ixtiyoriy sana jimgina yöqolar, taqiqlaş
// sanasi olib taşlanar, davr çegarasi tuşib qolardi. Endi amal bajarilmaydi, maydon belgilanadi.
func TestUI_HalfTypedDate(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		for name, text := range map[string]string{
			"documents/visit.yaml": "kind: document\nname: Visit\nheader:\n  - {name: due, type: timestamp, optional: true}\n  - {name: note, type: string, length: 50, optional: true}\n" +
				"tabular_sections:\n  steps:\n    - {name: title, type: string, length: 50}\n    - {name: at, type: timestamp, optional: true}\n",
			"catalogs/people.yaml": "kind: catalog\nname: People\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: born, type: timestamp, optional: true}\n",
			"reports/visits.yaml":  "kind: report\nname: Visits\nquery: |\n  SELECT d.note AS n FROM Document.Visit AS d WHERE d.date >= &Since\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	p := newPage(t, a.url)
	marked := func(what, el string) {
		t.Helper()
		p.until(what+": maydon belgilandi", `(() => { const e = `+el+`; return !!e && e.getAttribute("aria-invalid") === "true"; })()`)
	}
	alert := func(what, text string) {
		t.Helper()
		p.until(what+": sabab", `[...document.querySelectorAll("main .alert.err")].some((e) => e.textContent.includes(`+text+`))`)
	}
	count := func(path string, want int) {
		t.Helper()
		var rows []map[string]any
		a.call("GET", path, nil, &rows)
		if len(rows) != want {
			t.Fatalf("%s: %d ta yozuv kutilgan: %v", path, want, rows)
		}
	}
	due := `metaOf("documents", "Visit").header.find((x) => x.name === "due")`

	// Hujjat: şapka va jadval qatori.
	p.open("/#/document/Visit/new")
	head := field("documents", "Visit", "due")
	p.until("forma", `!!`+head)
	p.halfDate("şapkadagi sana", head)
	p.click("saqlaş", cmd("save"))
	marked("şapka", head)
	alert("şapka", `t("errmsg.datetime_partial", { label: lbl(`+due+`) })`)
	p.screenshot("head")
	count("/documents/Visit", 0)
	p.do(`(() => { const e = ` + head + `; e.value = "2026-05-06T07:08"; e.dispatchEvent(new Event("input", { bubbles: true })); })()`)
	p.fill("qadam nomi", cell(0, 0), "A")
	p.halfDate("qatordagi sana", cell(0, 1))
	p.click("saqlaş", cmd("save"))
	marked("qator", cell(0, 1))
	count("/documents/Visit", 0)
	p.do(`(() => { const e = ` + cell(0, 1) + `; e.value = ""; e.dispatchEvent(new Event("input", { bubbles: true })); })()`)
	p.click("saqlaş", cmd("save"))
	p.toast("common.saved")
	var docs []struct {
		Due string `json:"due"`
	}
	a.call("GET", "/documents/Visit", nil, &docs)
	if len(docs) != 1 || docs[0].Due != "2026-05-06T07:08:00Z" {
		t.Fatalf("töliq sana va tozalangan qator saqlanişi kerak: %+v", docs)
	}

	// Maʼlumotnoma: <form> bölgani uçun brauzerning özi ham töxtatadi (öz xabari bilan).
	p.open("/#/catalog/People/new")
	born := field("catalogs", "People", "born")
	p.until("forma", `!!`+born)
	p.fill("nomi", field("catalogs", "People", "title"), "Ali")
	p.halfDate("tug'ilgan sana", born)
	p.click("saqlaş", byText("main button", `t("common.save")`))
	p.until("maʼlumotnoma: fokus çala maydonda", `document.activeElement === `+born)
	count("/catalogs/People", 0)
	p.discard()

	// Hisobot parametri.
	p.open("/#/report/Visits")
	since := `document.querySelector("main .report-filter input[type=datetime-local]")`
	p.until("parametr", `!!`+since)
	p.halfDate("parametr", since)
	p.click("hisobot", byText("main button", `t("common.show")`))
	marked("hisobot", since)

	// Röyxat filtri: çala sana filtrni olib taşlamaydi.
	p.open("/#/document/Visit")
	from := `document.querySelector("main .doc-filter input[type=date]")`
	p.until("filtr", `!!`+from)
	p.do(from + `.dataset.old = "1"`)
	p.do(`(() => { const e = ` + from + `; e.value = "2026-01-15"; e.dispatchEvent(new Event("change", { bubbles: true })); })()`)
	// Eski panel qayta çizilguniça kutiladi: undagi amal yangi filtrga tegmaydi.
	p.until("filtr qöyildi", `state.listF.size === 1 && `+from+`?.value === "2026-01-15" && !`+from+`.dataset.old`)
	p.halfDate("filtr sanasi", from)
	p.do(`document.activeElement.blur()`)
	marked("filtr", from)
	p.until("filtr joyida", `[...state.listF.values()][0].from === "2026-01-15"`)
	p.do(`(() => { const e = ` + from + `; e.focus(); e.value = ""; e.blur(); })()`) // butunlay tozalandi
	p.until("filtr olindi", `state.listF.size === 0 && `+from+`?.getAttribute("aria-invalid") !== "true"`)

	// Taqiqlaş sanasi: çala sana taqiqni olib taşlamaydi.
	a.call("PUT", "/settings/lock-date", map[string]any{"date": "2026-01-31"}, nil)
	p.open("/#/lockdate")
	lock := `document.querySelector("main input[type=date]")`
	p.until("taqiq", lock+`?.value === "2026-01-31"`)
	p.halfDate("taqiqlaş sanasi", lock)
	p.click("saqlaş", byText("main button", `t("common.save")`))
	marked("taqiq", lock)
	alert("taqiq", `t("errmsg.date_partial", { label: t("lock.date") })`)
	var st struct {
		Date string `json:"date"`
	}
	a.call("GET", "/settings/lock-date", nil, &st)
	if st.Date != "2026-01-31" {
		t.Fatalf("taqiqlaş sanasi özgarmasligi kerak: %q", st.Date)
	}

	// Qoralamalarni ötkaziş: çala sana davrni çegarasiz qilmaydi.
	p.open("/#/bulkpost")
	until := `document.querySelectorAll("main input[type=date]")[1]`
	p.until("davr", `!!`+until)
	p.halfDate("davr oxiri", until)
	p.do(`(() => { const real = window.fetch; window.bulkSent = 0; window.fetch = (u, o) => { if (String(u).includes("bulk-post")) bulkSent++; return real(u, o); }; })()`)
	p.click("topiş", byText("main button", `t("bulkpost.find")`))
	marked("davr", until)
	p.until("sörov ketmadi", `bulkSent === 0`)

	// Qayta ötkaziş: çala «sanagaça» oxirigaça degani emas.
	p.open("/#/repost")
	to := `document.getElementById("repost-to")`
	p.until("sanagaça", `!!`+to)
	p.halfDate("sanagaça", to)
	p.countSent("/repost")
	p.click("qayta ötkaziş", byText("main button", `t("repost.run")`))
	marked("sanagaça", to)
	p.sent("qayta ötkaziş", "0")

	// Telegram xabarnomasi: çala vaqt «hozir yuborilsin» degani emas.
	p.do(`broadcastsCard([{ name: "Bot" }]).then((c) => $main.replaceChildren(c))`)
	at := `document.querySelector("main input[type=datetime-local]")`
	p.until("xabarnoma", `!!`+at)
	p.fill("matn", `document.querySelector("main textarea")`, "Salom")
	p.halfDate("vaqt", at)
	p.countSent("/broadcasts")
	p.click("yuboriş", byText("main button", `t("tg.bc_send")`))
	marked("xabarnoma", at)
	p.sent("xabarnoma", "0")
}

// countSent - şu sözli yozuv sörovlari (GET va «kim tahrirlayapti» belgisidan taşqari) sanaladi, sent - soni.
func (p *page) countSent(part string) {
	p.t.Helper()
	p.do(`(() => { const real = window.countReal || (window.countReal = window.fetch); window.sentN = 0;
	  window.fetch = (u, o) => { if (o && o.method !== "GET" && String(u).includes(` + js(part) + `) && !String(u).endsWith("/editing")) sentN++; return real(u, o); }; })()`)
}

func (p *page) sent(what, want string) {
	p.t.Helper()
	if got := p.str(`sentN`); got != want {
		p.t.Errorf("%s: %s ta sörov ketdi, kutilgan %s", what, got, want)
	}
}

// halfDateApp - sarlavhasi, jadvali, forma buyrug'i va on_change'i bor hujjat.
func halfDateApp(t *testing.T) *app {
	t.Helper()
	return startAppWith(t, func(dir string) {
		text := "kind: document\nname: Visit\nincomplete_drafts: true\nheader:\n  - {name: due, type: timestamp, optional: true}\n  - {name: note, type: string, length: 50, optional: true}\n" +
			"tabular_sections:\n  steps:\n    - {name: at, type: timestamp, optional: true}\n    - {name: title, type: string, length: 50, optional: true}\n" +
			"on_change:\n  note: |\n    if header.note == \"qator\" {\n      clear_rows(\"steps\")\n      add_row(\"steps\", {title: \"x\"})\n      add_row(\"steps\", {title: \"y\"})\n    }\n" +
			"form_commands:\n  - name: stamp\n    script: |\n      set_header({note: \"buyruq\"})\n      clear_rows(\"steps\")\npost_registers: [Stock]\nscript_inline: |\n  x := 1\n"
		if err := os.WriteFile(filepath.Join(dir, "documents", "visit.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	})
}

// Hujjat formasining boşqa amallari: ötkaziş, forma buyrug'i, saqlanmagan özgariş ogohlantirişi, yarimta qoralama.
func TestUI_HalfTypedDateActions(t *testing.T) {
	a := halfDateApp(t)
	id := a.create("/documents/Visit", map[string]any{"header": map[string]any{"date": "2026-03-01T10:00:00Z", "note": "a"}})
	p := newPage(t, a.url)
	due := field("documents", "Visit", "due")
	marked := func(what, el string) {
		t.Helper()
		p.until(what+": maydon belgilandi", `(() => { const e = `+el+`; return !!e && e.getAttribute("aria-invalid") === "true"; })()`)
	}
	open := func() {
		t.Helper()
		p.do(`dirtyGuard = null`)
		p.open("/#/document/Visit")
		p.until("röyxat", `!document.querySelector('main [data-cmd="save"]')`)
		p.open("/#/document/Visit/" + id)
		p.until("forma", `!!`+due+` && dirtyGuard?.snap instanceof Map`)
	}

	open()
	if p.str(`isDirty()`) != "false" {
		t.Fatal("yangi oçilgan forma özgarmagan bölişi kerak")
	}
	p.halfDate("muddat", due)
	if p.str(`isDirty()`) != "true" {
		t.Error("çala sana saqlanmagan özgariş hisoblanmadi")
	}
	p.countSent("/documents/Visit")
	p.click("buyruq", cmd("cmd:stamp"))
	marked("buyruq", due)
	p.sent("buyruq", "0")

	open()
	date := `document.querySelector("main input[type=datetime-local]")`
	p.until("hujjat sanasi", date+`.value.startsWith("2026-03-01")`)
	p.halfDate("hujjat sanasi", date)
	p.countSent("/documents/Visit")
	p.click("ötkaziş", cmd("post"))
	marked("ötkaziş", date)
	p.until("sabab", `document.querySelector("main .alert.err")?.textContent.includes(t("errmsg.datetime_partial", { label: t("doc.col_date") }))`)
	p.sent("ötkaziş", "0")

	// Qatorda faqat çala sana bor: qoralama ham uni böş qator deb taşlab yubormaydi.
	open()
	if p.str(`!!`+cell(0, 0)) != "true" {
		p.click("qator qöşiş", byText("main button", `t("common.add_row")`))
	}
	p.halfDate("qatordagi sana", cell(0, 0))
	p.countSent("/documents/Visit")
	p.click("saqlaş", cmd("save"))
	marked("qator", cell(0, 0))
	p.sent("qoralama", "0")
}

// Server javobini kutayotganda yozila boşlagan sana: buyruq, on_change va jonli yangilaş uni öçirib yubormaydi.
func TestUI_HalfTypedDateLateAnswer(t *testing.T) {
	a := halfDateApp(t)
	id := a.create("/documents/Visit", map[string]any{"header": map[string]any{"date": "2026-03-01T10:00:00Z", "note": "a"}})
	p := newPage(t, a.url)
	due := field("documents", "Visit", "due")
	marked := func(what, el string) {
		t.Helper()
		p.until(what+": maydon belgilandi", `(() => { const e = `+el+`; return !!e && e.getAttribute("aria-invalid") === "true"; })()`)
	}
	open := func() {
		t.Helper()
		p.do(`dirtyGuard = null`)
		p.open("/#/document/Visit")
		p.until("röyxat", `!document.querySelector('main [data-cmd="save"]')`)
		p.open("/#/document/Visit/" + id)
		p.until("forma", `!!`+due+` && dirtyGuard?.snap instanceof Map`)
	}

	// Buyruq javobi kelguniça yozila boşlagan sana: natija qöyilmaydi, yozilgani joyida.
	addRow := func() {
		t.Helper()
		if p.str(`!!`+cell(0, 0)) != "true" {
			p.click("qator qöşiş", byText("main button", `t("common.add_row")`))
		}
	}
	half := func(what, el string) {
		t.Helper()
		p.settle()
		if p.str(`(() => { const e = `+el+`; return !!e && e.validity.badInput; })()`) != "true" {
			t.Fatalf("%s: yozilayotgan sana yöqoldi", what)
		}
	}
	note := field("documents", "Visit", "note")
	open()
	addRow()
	p.hold("/command")
	p.click("buyruq", cmd("cmd:stamp"))
	p.until("buyruq javobi", `gates.length === 1`)
	p.halfDate("qatordagi sana", cell(0, 0))
	p.do(`gates[0]()`)
	marked("buyruqdan keyin", cell(0, 0))
	half("buyruq", cell(0, 0))
	if got := p.str(note + `.value`); got != "a" {
		t.Errorf("çala sana bilan buyruq natijasi qöyildi: %q", got)
	}

	// on_change qatorlarni almaştiradi: sana çala ekan kutiladi (sörovlar takrorlanmaydi), tugallangaç qayta söraladi.
	open()
	addRow()
	p.hold("/on-change")
	p.fill("izoh", note, "qator")
	p.do(note + `.blur()`)
	p.until("on_change javobi", `gates.length === 1`)
	p.halfDate("qatordagi sana", cell(0, 0))
	p.do(`gates[0]()`)
	half("on_change", cell(0, 0))
	if got := p.str(`gates.length`); got != "1" {
		t.Errorf("sana çala ekan %s ta sörov ketdi", got)
	}
	p.do(`(() => { const e = ` + cell(0, 0) + `; e.value = ""; e.blur(); })()`)
	p.until("qayta söraldi", `gates.length === 2`)
	p.do(`gates[1]()`)
	p.until("natija qöyildi", `(`+cell(1, 1)+`)?.value === "y"`)

	// Röyxatning jonli yangilanişi: maʼlumot kelguniça yozila boşlagan filtr sanasi öçmaydi.
	p.do(`dirtyGuard = null`)
	p.open("/#/document/Visit")
	from := `document.querySelector("main .doc-filter input[type=date]")`
	p.until("filtr", `!!`+from)
	p.do(`document.activeElement.blur(); ` + from + `.dataset.old = "1"`)
	p.hold("/documents/Visit")
	p.do(`liveScheduleRefresh()`)
	p.until("yangilaş sörovi", `gates.length > 0`)
	p.halfDate("filtr sanasi", from)
	p.do(`document.activeElement.blur()`)
	p.do(`(() => { const all = gates; window.gates = { push: (go) => go() }; all.forEach((go) => go()); })()`)
	half("jonli yangilaş", from)
	p.do(from + `.value = ""`)
	p.until("keyin yangilandi", `!!`+from+` && !`+from+`.dataset.old`)
}

// Kassa: tölov boşida ham, xatodan keyingi «Qayta uriniş» da ham çala sana tekşiriladi.
func TestUI_PosHalfTypedDate(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../packages")); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "kassa", "documents", "pos_receipt.yaml")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	text = strings.Replace(text, "\nheader:\n", "\nheader:\n  - {name: due, type: timestamp, optional: true}\n", 1)
	text = strings.Replace(text, "head: [terminal]", "head: [terminal, due]", 1)
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	a := startSavdoFrom(t, dir)
	p := posOpen(a, savdoSeed(a))
	p.expectError("400", "409", "422")
	due := `document.querySelector(".pos-head input[type=datetime-local]")`
	asked := func(what string) {
		t.Helper()
		p.until(what+": sana söraldi", due+`.getAttribute("aria-invalid") === "true" && document.querySelector(".pos-status").textContent.includes(t("errmsg.datetime_partial", { label: lbl(metaOf("documents", "PosReceipt").header.find((f) => f.name === "due")) }))`)
		if p.str(`!!`+posDialog) != "false" {
			t.Errorf("%s: tölov oynasi oçildi", what)
		}
	}
	clear := func() {
		p.do(`(() => { const e = ` + due + `; e.value = ""; e.dispatchEvent(new Event("change", { bubbles: true })); })()`)
	}
	confirm := byText(".pos-pay-dialog button", `t("pos.confirm_pay")`)

	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.posAdd("Olma", "1")
	p.posTotal("25000")
	p.halfDate("muddat", due)
	p.click("tölov", posPay)
	asked("tölov")
	clear()

	// Fiskal javobi nomaʼlum: «Qayta uriniş» çala sana bilan na belgini tozalaydi, na çekni yuboradi.
	p.do(`(() => { const real = window.fetch; window.fetch = async (u, o) => String(u).endsWith("/external")
	  ? new Response(JSON.stringify({ error: "x", code: "external_unknown" }), { status: 409, headers: { "Content-Type": "application/json" } }) : real(u, o); })()`)
	p.click("tölov", posPay)
	p.click("tasdiq", confirm)
	retry := byText(".pos-status button", `t("pos.reset_retry")`)
	p.until("ötmadi", `!!`+retry)
	p.halfDate("muddat", due)
	p.countSent("/PosReceipt")
	p.click("qayta uriniş", retry)
	asked("qayta uriniş")
	p.sent("qayta uriniş", "0")
	clear() // sana tuzatildi: tugma joyida va işlaydi
	p.do(`window.confirm = () => true`)
	p.click("yana qayta uriniş", retry)
	p.until("sörov ketdi", `sentN > 0`)
}

// Konfigurator sörov konstruktori: böş yoki çala parametr sanasi jim yiqilmaydi, sababi aytiladi.
func TestUI_ConfiguratorQueryHalfDate(t *testing.T) {
	a := startApp(t)
	report := "kind: report\nname: QueryTest\nquery: |\n  SELECT i.title AS title FROM Catalog.Items AS i\n"
	if err := os.WriteFile(filepath.Join(a.schema, "reports", "query_test.yaml"), []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && (state.files || []).length > 5`)
	p.until("hisobot", `openReportDesigner("QueryTest").then(() => !!rd && !!rdQueryEditor)`)
	p.click("konstruktor", `document.querySelector("[data-qc-open]")`)
	p.click("qoldiq jadvali", `document.querySelector('[data-qc-table="Register.Stock.Balance"]')`)
	p.click("tovar", `document.querySelector('[data-qc-col="s.item"]')`)
	day := `document.querySelector('[data-qc-param="AsOf"]')`
	p.until("parametr", `!!`+day)
	run := func(what, key string) {
		t.Helper()
		p.click("sinov", `document.querySelector("[data-qc-run]")`)
		p.until(what, `[...document.querySelectorAll(".cfg-modal p.err")].some((e) => e.textContent === t(`+js(key)+`, { label: "&AsOf" })) && document.activeElement === `+day)
	}
	p.halfDate("parametr sanasi", day)
	run("çala", "errmsg.date_partial")
	p.do(day + `.value = ""`)
	run("böş", "errmsg.required")
}
