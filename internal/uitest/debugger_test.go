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
