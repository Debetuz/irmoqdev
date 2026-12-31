package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

const debuggedCatalog = `kind: catalog
name: Checked
synonyms: {ru: "Проверяемый", uz-Cyrl: "Текширилувчи", uz-Latn: "Tekşiriluvçi", en: "Checked"}
attributes:
  - {name: title, type: string, length: 60, synonyms: {ru: "Название", uz-Cyrl: "Номи", uz-Latn: "Nomi", en: "Title"}}
  - {name: note, type: string, length: 60, optional: true, synonyms: {ru: "Комментарий", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
before_write: |
  names := import("names")
  // qisqartma
  short := names.short(object.title)
  if short == "XATO" {
    reject("notöğri nom")
  }
  set({note: short})
before_delete: |
  user_message(object.title)
`

const debuggedModule = `text := import("text")
export {
  short: func(title) {
    up := text.to_upper(title)
    return up
  }
}
`

// openDebug - Konfiguratordagi obyektning debugger oynasi; debugger sörovlari dbgCalls da, cut() aloqani uzadi.
func (p *page) openDebug(kind, name string) {
	p.t.Helper()
	p.open("/configurator")
	p.until("daraxt", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.do(`(() => { const real = window.fetch; window.dbgCalls = []; window.offline = false; window.slow = {}; const cuts = [];
	  window.cut = () => { offline = true; for (const no of cuts.splice(0)) no(new TypeError("Failed to fetch")); };
	  window.fetch = async (u, o) => { u = String(u);
	    if (!u.includes("/configurator/debug")) return real(u, o);
	    const op = o.body ? JSON.parse(o.body) : {};
	    dbgCalls.push(o.method + " " + u.split("/debug")[1] + " " + (op.op || ""));
	    if (offline) throw new TypeError("Failed to fetch");
	    const res = Promise.race([real(u, o), new Promise((_, no) => cuts.push(no))]);
	    for (const part in slow) if ((o.method + " " + u).includes(part)) { const ms = slow[part]; const got = await res; await new Promise((r) => setTimeout(r, ms)); return got; }
	    return res; }; })()`)
	p.do(`openDebugger(` + js(kind) + `, ` + js(name) + `, metaObj(` + js(kind) + `, ` + js(name) + `))`)
}

// Aloqa uzilsa, oyna erta yopilsa yoki javoblar keçiksa ham sessiya egasiz qolmaydi va ekranda eskirgan maʼlumot turmaydi.
func TestUI_DebuggerConnection(t *testing.T) {
	a := errAppWith(t, nil)
	for name, text := range map[string]string{"catalogs/checked.yaml": debuggedCatalog, "modules/names.tengo": debuggedModule,
		"documents/extonly.yaml":             "kind: document\nname: ExtOnly\nheader:\n  - {name: note, type: string, length: 20, optional: true}\n",
		"document_extensions/extonly_x.yaml": "kind: document_extension\nname: ExtOnlyX\nextends: ExtOnly\nscript_inline: |\n  a := header.note\n  user_message(a)\n"} {
		file := filepath.Join(a.schema, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	first := a.create("/catalogs/Checked", map[string]any{"title": "Birinçi"})
	a.create("/catalogs/Checked", map[string]any{"title": "Ikkinçi"})
	a.create("/documents/ExtOnly", map[string]any{"header": map[string]any{"note": "salom"}})

	const (
		line   = `document.querySelector(".dbg-src tr.dbg-cur .dbg-ln")?.textContent`
		status = `document.querySelector(".dbg-status")`
		start  = `document.querySelector(".dbg-btns .play")`
		input  = `document.querySelector("textarea.dbg-input")`
		record = `document.querySelector("[data-dbg=record]")`
		closeX = `document.querySelector(".dbg-modal .cfg-modal-head button")`
	)
	op := func(name string) string { return `document.querySelector('.dbg-btns [data-op="` + name + `"]')` }
	ln := func(n string) string { return `document.querySelectorAll(".dbg-ln")[` + n + ` - 1]` }
	sent := func(what string) string {
		return `String(dbgCalls.filter((c) => c.endsWith(" ` + what + `")).length)`
	}
	p := newPage(t, a.url)
	p.openDebug("catalog", "Checked")
	p.until("maʼlumot", input+`?.value.includes("title") && !`+start+`.disabled`)

	// Sekin javob: avval tanlangan yozuv maʼlumoti keyingisini bosmaydi, yuklanguniça boşlab bölmaydi.
	p.do(`(() => { slow["id=` + first + `"] = 900; const pick = (v) => { ` + record + `.value = v; ` + record + `.dispatchEvent(new Event("change")); }; pick("` + first + `"); window.locked = ` + start + `.disabled; pick(""); })()`)
	p.until("böş maʼlumot", `JSON.parse(`+input+`.value).header.title === null`)
	p.do(`new Promise((r) => setTimeout(r, 1200))`)
	if got := p.str(`locked + " " + JSON.parse(` + input + `.value).header.title + " " + ` + start + `.disabled`); got != "true null false" {
		t.Errorf("sekin yozuv: %q, kutilgan \"true null false\"", got)
	}

	p.fill("maʼlumot", input, `{"header": {"title": "guli"}}`)
	p.click("nuqta", ln("3"))
	p.click("modul", `document.querySelector('.dbg-files [data-file="module:names"]')`)
	p.click("modulda nuqta", ln("5"))
	p.click("boşlaş", start)
	p.until("töxtadi", line+` === "3"`)

	// Ketma-ket bosilgan ikki F10 dan biri ötadi, bosib turiş (repeat) hisobga olinmaydi.
	p.do(`(() => { const f10 = (repeat) => document.dispatchEvent(new KeyboardEvent("keydown", { key: "F10", bubbles: true, repeat })); f10(true); f10(false); f10(false); })()`)
	p.until("moduldagi nuqta", `document.querySelector(".dbg-files .on")?.dataset.file === "module:names" && `+line+` === "5"`)
	if n := p.str(sent("step_over")); n != "1" {
		t.Errorf("F10 buyruqlari: %s, kutilgan 1", n)
	}

	// Çaqirgan qator tanlangan: nuqta qöyilsa ham tanlov joyida.
	p.click("çaqirgan", `document.querySelectorAll(".dbg-stack button")[1]`)
	p.until("çaqirgan joy", `!!document.querySelector(".dbg-src tr.dbg-caller")`)
	p.click("yana nuqta", ln("4"))
	p.until("yuborildi", sent("breakpoints")+` !== "0"`)
	p.do(`new Promise((r) => setTimeout(r, 500))`)
	if got := p.str(`String(!!document.querySelector(".dbg-src tr.dbg-caller"))`); got != "true" {
		t.Error("nuqta qöyilgaç stekdagi tanlov yöqoldi")
	}

	// Aloqa uzildi: «Töxtatiş» işlaydi, tiklangaç oyna davom etadi.
	p.do(`cut()`)
	p.until("xato", status+`.classList.contains("err")`)
	if got := p.str(`String(` + op("stop") + `.disabled)`); got != "false" {
		t.Error("aloqa uzilganda «Töxtatiş» öçib qoldi")
	}
	p.do(`(offline = false, true)`)
	p.until("tiklandi", status+`.textContent.startsWith(t("cfg.debug_st_paused")) && !`+op("step_over")+`.disabled`)
	p.click("qadam", op("step_over"))
	p.until("davom etdi", line+` === "4" && document.querySelector(".dbg-files .on")?.dataset.file === ""`)

	// Oyna aloqa yöq paytda emas, oddiy yopildi: sessiya serverda töxtaydi.
	state := func() string {
		var st struct{ Status string }
		id := p.str(`dbgCalls.map((c) => /^GET \/([0-9a-f-]{36})/.exec(c)).filter(Boolean).pop()?.[1] || ""`)
		a.call("GET", "/configurator/debug/"+id+"?since=-1", nil, &st)
		return st.Status
	}
	p.click("yopiş", closeX)
	p.until("yopildi", `!document.querySelector(".dbg-modal") && `+sent("stop")+` === "1"`)
	p.do(`new Promise((r) => setTimeout(r, 300))`)
	if got := state(); got != "stopped" {
		t.Errorf("yopilgan oyna sessiyasi: %q", got)
	}

	// Boşlaş javobidan oldin yopildi: sessiya javob kelgaç töxtatiladi.
	p.openDebug("catalog", "Checked")
	p.until("maʼlumot", input+`?.value.includes("title") && !`+start+`.disabled`)
	p.do(`(() => { slow["POST /api/v1/configurator/debug"] = 500; document.querySelector(".dbg-check input").checked = true; ` + start + `.click(); setTimeout(() => ` + closeX + `.click(), 100); })()`)
	p.until("töxtatildi", sent("stop")+` === "1"`)

	// Ötkaziş kodi faqat kengaytmada.
	p.openDebug("document", "ExtOnly")
	p.until("kengaytma matni", `document.querySelectorAll(".dbg-src tr").length === 2 && !`+start+`.disabled && `+record+`.value !== ""`)
	p.click("nuqta", ln("2"))
	p.click("boşlaş", start)
	p.until("kengaytmada töxtadi", line+` === "2"`)
	p.click("töxtatiş", op("stop"))
	p.until("töxtadi", status+`.textContent === t("cfg.debug_st_stopped")`)
}

// Otladçik oynasi: modul içidagi töxtaş nuqtasi, çaqiruvlar steki, qadam tugmalari, kiritilgan maʼlumot, xato joyi.
func TestUI_Debugger(t *testing.T) {
	a := errAppWith(t, nil)
	for name, text := range map[string]string{"catalogs/checked.yaml": debuggedCatalog, "modules/names.tengo": debuggedModule} {
		file := filepath.Join(a.schema, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	a.create("/catalogs/Checked", map[string]any{"title": "Birinçi"})

	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.until("obyekt oynasi", `(ow.open || openObject("catalog", "Checked"), !!`+byText(".ow-actions button", `t("cfg.debug")`)+`)`)
	p.click("otladka", byText(".ow-actions button", `t("cfg.debug")`))

	const (
		line   = `document.querySelector(".dbg-src tr.dbg-cur .dbg-ln")?.textContent`
		file   = `document.querySelector(".dbg-files .on")?.dataset.file`
		stack  = `[...document.querySelectorAll(".dbg-stack button")].map((b) => b.textContent).join("|")`
		vars   = `[...document.querySelectorAll(".dbg-vars tr")].map((r) => r.children[0].textContent + "=" + r.children[2].textContent).join(";")`
		result = `document.querySelector(".dbg-result").textContent`
		input  = `document.querySelector("textarea.dbg-input")`
		record = `document.querySelector("[data-dbg=record]")`
	)
	op := func(name string) string { return `document.querySelector('.dbg-btns [data-op="` + name + `"]')` }
	ln := func(n string) string { return `document.querySelectorAll(".dbg-ln")[` + n + ` - 1]` }
	p.until("skript va maʼlumot", input+`?.value.includes("Birinçi") && `+file+` === ""`)

	// Izoh qatoriga bosilsa nuqta keyingi bayonotga tuşadi.
	p.click("izoh qatori", ln("2"))
	p.until("nuqta 3-qatorda", ln("3")+`.classList.contains("dbg-bp") && !`+ln("2")+`.classList.contains("dbg-bp")`)
	p.click("modul", `document.querySelector('.dbg-files [data-file="module:names"]')`)
	p.click("modulda nuqta", ln("5"))
	p.until("modul nuqtasi", ln("5")+`.classList.contains("dbg-bp")`)

	// Yangi yozuv: özgartirilgan JSON bilan.
	p.do(`(() => { ` + record + `.value = ""; ` + record + `.dispatchEvent(new Event("change")); })()`)
	p.until("böş maʼlumot", `JSON.parse(`+input+`.value).header.title === null`)
	p.fill("maʼlumot", input, `{"header": {"title": "guli"}}`)
	p.click("boşlaş", `document.querySelector(".dbg-btns .play")`)
	p.until("skriptdagi nuqta", file+` === "" && `+line+` === "3"`)
	p.click("içiga kiriş", op("step"))
	p.until("modul funksiyasi", file+` === "module:names" && `+line+` === "4"`)
	p.click("davom", op("continue"))
	p.until("moduldagi nuqta", file+` === "module:names" && `+line+` === "5" && `+vars+`.includes('up="GULI"')`)
	if got := p.str(stack); got != "short() · Модуль names:5|Скрипт:3" {
		t.Errorf("stek: %s", got)
	}
	p.screenshot("paused")

	// Stekdagi çaqirgan qator: uning fayli va özgaruvçilari.
	p.click("çaqirgan", `document.querySelectorAll(".dbg-stack button")[1]`)
	p.until("çaqirgan joy", file+` === "" && document.querySelector(".dbg-src tr.dbg-caller .dbg-ln")?.textContent === "3" && `+vars+`.includes("is_new=true") && !`+vars+`.includes("up=")`)
	p.fill("ifoda", `document.querySelector(".dbg-eval")`, "object.title")
	p.do(`document.querySelector(".dbg-eval").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }))`)
	p.until("çaqirgan darajada ifoda", `document.querySelector(".dbg-evalout").textContent.startsWith('"guli"')`)

	p.do(`document.dispatchEvent(new KeyboardEvent("keydown", { key: "F11", shiftKey: true, bubbles: true }))`)
	p.until("funksiyadan çiqiş (Shift+F11)", file+` === "" && `+line+` === "4"`)
	p.do(`document.dispatchEvent(new KeyboardEvent("keydown", { key: "F10", bubbles: true }))`)
	p.until("keyingi qator (F10)", line+` === "7"`)
	p.click("davom", op("continue"))
	p.until("natija", result+`.includes('"note": "GULI"') && !document.querySelector(".dbg-btns .play").disabled`)

	// Xato joyi va özgaruvçilari körinib turadi.
	p.fill("maʼlumot", input, `{"header": {"title": "xato"}}`)
	p.click("nuqta olindi", ln("3"))
	p.click("modul", `document.querySelector('.dbg-files [data-file="module:names"]')`)
	p.click("nuqta olindi", ln("5"))
	p.click("boşlaş", `document.querySelector(".dbg-btns .play")`)
	p.until("xato qatori", `document.querySelector(".dbg-src tr.dbg-bad .dbg-ln")?.textContent === "5" && `+file+` === "" && `+result+`.includes("notöğri nom") && `+vars+`.includes('short="XATO"')`)
	p.screenshot("error")

	// Boşqa skript: kiritiş yöq, bazadagi yozuv bilan.
	p.do(`(() => { const s = document.querySelector("select.dbg-input"); s.value = "before_delete"; s.dispatchEvent(new Event("change")); })()`)
	p.until("öçiriş skripti", input+`.hidden && `+record+`.value !== "" && document.querySelectorAll(".dbg-src tr").length === 1 && document.querySelector(".dbg-files").hidden`)
	p.click("boşlaş", `document.querySelector(".dbg-btns .play")`)
	p.until("xabar", result+`.includes("Birinçi")`)

	var list []map[string]any
	a.call("GET", "/catalogs/Checked", nil, &list)
	if len(list) != 1 {
		t.Errorf("otladka yozuv qöşdi: %v", list)
	}
}
