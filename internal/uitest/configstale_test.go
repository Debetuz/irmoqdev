package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Konfiguratorda keçikkan javob va boşqa oynaning özgarişi: model almaşmaydi, yozilayotgan matn yöqolmaydi, ustidan yozilmaydi.
func TestUI_ConfigStale(t *testing.T) {
	a := errAppWith(t, nil)
	cmd := func(name, code string) string { return "  - name: " + name + "\n    script: |\n      " + code + "\n" }
	file := filepath.Join(a.schema, "documents", "opened.yaml")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string { b, _ := os.ReadFile(file); return string(b) }
	write(openedDoc + "form_commands:\n" + cmd("a", "x := 1") + cmd("b", "y := 1"))
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)

	// Birinçi hujjat javobi keçikdi, ikkinçisi oçildi.
	p.hold("object/document/CashOut")
	p.do(`openObject("document", "CashOut", "other")`)
	p.until("birinçisi kutmoqda", `gates.length === 1`)
	p.do(`openObject("document", "Opened", "other")`)
	p.until("ikkinçisi oçildi", `ow.obj && ow.obj.name === "Opened" && !!document.querySelector(".ow-save")`)
	p.do(`gates[0]()`)
	p.settle()
	if got := p.str(`ow.obj.name + " " + ow.name`); got != "Opened Opened" {
		t.Errorf("keçikkan javob modelni almaştirdi: %s", got)
	}

	// Saqlaş javobi kutilayotganda yana özgartirildi.
	byHand := `[...document.querySelectorAll(".ow-pane label.rd-check")].find((e) => e.textContent.includes(t("cfg.ot_create_from_base"))).querySelector("input")`
	addOrder := `document.querySelector(".ow-pane .rd-block button")`
	p.hold("object/document/Opened")
	p.do(byHand + `.click()`)
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.until("yuborildi", `gates.length === 1 && document.querySelector(".ow-save").disabled`)
	p.do(addOrder + `.click()`)
	if p.str(`String(document.querySelector(".ow-save").disabled)`) != "true" {
		t.Error("birinçi saqlaş tugamasdan ikkinçisi boşlanadi")
	}
	p.do(`gates[0]()`)
	p.until("ikkinçi özgariş saqlanmagan", `designerDirty() && !document.querySelector(".ow-save").disabled && ow.edit.order_by?.length === 1`)
	p.click("yana saqlaş", `document.querySelector(".ow-save")`)
	p.until("yuborildi", `gates.length === 2`)
	p.do(`gates[1]()`)
	p.until("qayta oçilmoqda", `gates.length === 3`)
	p.do(`gates[2]()`)
	p.until("hammasi saqlandi", `!designerDirty() && document.querySelector(".ow-save")?.disabled`)
	if s := read(); !strings.Contains(s, "interactive_create: false") || !strings.Contains(s, "order_by:") {
		t.Errorf("fayl:\n%s", s)
	}

	// Boşqa oynada şu vkladkaning boşqa xossasi özgargan: teginilmagan kalit yuborilmaydi, ziddiyat yöq.
	write(strings.Replace(read(), "interactive_create: false\n", "", 1))
	p.do(addOrder + `.click()`)
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.until("yuborildi", `gates.length === 4`)
	p.do(`gates[3]()`)
	p.until("qayta oçilmoqda", `gates.length === 5`)
	p.do(`gates[4]()`)
	p.until("saqlandi", `!designerDirty() && document.querySelector(".ow-save")?.disabled`)
	if s := read(); strings.Contains(s, "interactive_create") || len(p.dialogs()) != 0 {
		t.Errorf("begona xossa qaytdi yoki ziddiyat: %v\n%s", p.dialogs(), s)
	}
	p.do(byHand + `.click()`)
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.until("yuborildi", `gates.length === 6`)
	p.do(`gates[5]()`)
	p.until("qayta oçilmoqda", `gates.length === 7`)
	p.do(`gates[6]()`)
	p.until("saqlandi", `!designerDirty() && document.querySelector(".ow-save")?.disabled`)

	// Xossa boşqa oynada özgargan.
	p.do(byHand + `.click()`)
	write(strings.Replace(read(), "interactive_create: false\n", "", 1))
	p.expectError("409")
	p.click("saqlaş", `document.querySelector(".ow-save")`)
	p.until("yuborildi", `gates.length === 8`)
	p.do(`gates[7]()`)
	p.until("rad etildi", `!document.querySelector(".ow-save").disabled && designerDirty()`)
	if d := p.dialogs(); len(d) != 1 || !strings.Contains(d[0], "documents/opened.yaml") {
		t.Errorf("ogohlantiriş: %v", d)
	}

	// Skript qoralamasi: element boşqa raqamga siljidi (matni özgarmagan) - qoralama unga ergaşadi.
	p.do(`owShowTab("scripts")`)
	p.until("skriptlar", `!!document.querySelector('.sc-item[data-slot="form_commands/0/script"]') && ow.editors.length === 1`)
	p.click("a", `document.querySelector('.sc-item[data-slot="form_commands/0/script"]')`)
	p.until("özgartirildi", `ow.editors[0].getValue() === "x := 1\n" && (ow.editors[0].setValue("x := 5\n"), true)`)
	base := read()
	head := base[:strings.Index(base, "form_commands:")]
	tail := base[strings.Index(base, "form_commands:"):]
	tail = tail[strings.LastIndex(tail, "y := 1\n")+len("y := 1\n"):]
	write(head + "form_commands:\n" + cmd("b", "y := 1") + cmd("a", "x := 1") + tail)
	p.do(`owShowTab("main")`)
	p.do(`owShowTab("scripts")`)
	p.until("yangi joyi", `document.querySelector(".sc-item.active")?.dataset.slot === "form_commands/1/script" && ow.editors[0]?.getValue() === "x := 5\n"`)
	// Matni ham özgargan: qoralama alohida qator, begona buyruq öz matni bilan.
	write(head + "form_commands:\n" + cmd("a", "x := 2") + cmd("b", "y := 1") + tail)
	p.do(`owShowTab("main")`)
	p.do(`owShowTab("scripts")`)
	p.until("alohida qoralama", `document.querySelectorAll('[data-slot^="form_commands/"]').length === 3 && document.querySelector(".sc-item.active").dataset.slot.endsWith("~") && ow.editors[0]?.getValue() === "x := 5\n"`)
	p.screenshot("lost_draft")
	// Boşqa skript saqlanadi, qoralama joyida qoladi.
	p.click("hodisa", `document.querySelector('.sc-item[data-slot="before_write"]')`)
	p.until("yozildi", `ow.editors[0].getValue() === "" && (ow.editors[0].setValue("w := 1\n"), true)`)
	p.do(`ow.saveScripts()`)
	p.until("saqlandi", `!document.querySelector('.sc-item[data-slot="before_write"]').classList.contains("dirty") && document.querySelectorAll('[data-slot$="~"]').length === 1 && document.querySelector("[data-scripts-save]").disabled`)
	if !strings.Contains(read(), "w := 1") {
		t.Error("boşqa skript saqlanmadi")
	}
	p.click("b", `document.querySelector('.sc-item[data-slot="form_commands/1/script"]')`)
	p.until("b öz matni bilan", `ow.editors[0].getValue() === "y := 1\n"`)
	p.click("qoralamani olib taşlaş", `document.querySelector('.sc-item[data-slot$="~"] .ow-del')`)
	p.until("toza", `!scriptsDirty() && document.querySelectorAll('[data-slot^="form_commands/"]').length === 2`)

	// Matn muharriri: boşqa joyda özgargan fayl ustidan yozilmaydi; saqlaş paytida yozilgani yöqolmaydi.
	p.hold("configurator/file")
	p.do(`void openText("documents/opened.yaml"), void openFile("documents/opened.yaml")`)
	p.until("ikki sörov", `gates.length === 2`)
	p.do(`gates[1]()`)
	p.until("oçildi", `state.tabs.has("documents/opened.yaml") && (window.orig = state.tabs.get("documents/opened.yaml").model.getValue(), state.tabs.get("documents/opened.yaml").model.setValue("name: tahrir\n"), true)`)
	p.do(`gates[0]()`)
	p.settle()
	if got := p.str(`state.tabs.get("documents/opened.yaml").model.getValue()`); got != "name: tahrir\n" {
		t.Errorf("keçikkan javob tahrirni öçirdi: %.40q", got)
	}
	p.do(`editor.setValue(window.orig)`)
	p.until("matn", `!ow.open && state.activePath === "documents/opened.yaml" && editor.getValue().includes("name: Opened")`)
	p.do(`editor.setValue(editor.getValue() + "# uzb\n")`)
	p.do(`void saveActive()`)
	p.until("yuborildi", `gates.length === 3`)
	p.do(`editor.setValue(editor.getValue() + "# ikki\n")`)
	p.do(`gates[2]()`)
	p.until("ikkinçi qator saqlanmagan", `state.tabs.get(state.activePath).dirty && !state.tabs.get(state.activePath).saving`)
	write(read() + "# begona\n")
	p.do(`void saveActive()`)
	p.until("yuborildi", `gates.length === 4`)
	p.do(`gates[3]()`)
	p.until("rad etildi", `!state.tabs.get(state.activePath).saving && state.tabs.get(state.activePath).dirty`)
	if s := read(); !strings.Contains(s, "# uzb\n") || !strings.HasSuffix(s, "# begona\n") {
		t.Errorf("begona özgariş yöqoldi:\n%s", s[len(s)-60:])
	}
	// Örtadagisi - xossalar vkladkasidan saqlamay çiqilgandagi savol.
	if d := p.dialogs(); len(d) != 3 || !strings.Contains(d[2], "documents/opened.yaml") {
		t.Errorf("ogohlantiriş: %v", d)
	}
}
