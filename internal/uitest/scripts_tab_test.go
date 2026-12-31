package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// "Skriptlar" vkladkasi (O104): hamma hodisa bitta röyxatda, matn joy va vkladka almaşganda yöqolmaydi, saqlaş YAML'ning
// skriptdan boşqa qatorlariga tegmaydi.
func TestUI_ScriptsTab(t *testing.T) {
	a := errAppWith(t, nil)
	src := openedDoc + "\n# buyruqlar izohi\nform_commands:\n  - name: fill   # töldiriş\n    script: |\n      set_header({note: \"a\"})\n"
	file := filepath.Join(a.schema, "documents", "opened.yaml")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	p.until("vkladka", `(ow.open || openObject("document", "Opened"), [...document.querySelectorAll(".ow-tab")].some((e) => e.textContent === t("cfg.ow_scripts")))`)
	p.do(`owShowTab("scripts")`)
	const slot = `document.querySelector('.sc-item[data-slot="%"]')`
	at := func(id string) string { return strings.ReplaceAll(slot, "%", id) }
	p.until("röyxat", at("on_open")+`?.classList.contains("has") && `+at("before_delete")+`.classList.contains("has") && !`+at("before_write")+`.classList.contains("has") && `+at("form_commands/0/script")+`.textContent === "fill" && ow.editors.length === 1`)
	p.until("birinçi kod oçildi", `ow.editors[0].getValue().includes('add_row("goods"')`)
	p.screenshot("scripts_tab")

	// Uçta joyda yoziş: joy va vkladka almaşadi, oyna sörab öçirmaydi.
	p.click("yoziş", at("before_write"))
	p.until("böş muharrir", `ow.editors[0].getValue() === "" && ow.editors[0].executeEdits("t", [{ range: new monaco.Range(1, 1, 1, 1), text: "x := yoq_nom\n" }])`)
	p.until("tekşiruv", `monaco.editor.getModelMarkers({ resource: ow.editors[0].getModel().uri }).length === 1 && `+at("before_write")+`.classList.contains("dirty")`)
	p.click("buyruq", at("form_commands/0/script"))
	p.until("buyruq matni", `ow.editors[0].getValue().includes("set_header") && (ow.editors[0].setValue("set_header({note: \"b\"})"), true)`)
	p.do(`owShowTab("main")`)
	p.until("asosiy vkladka", `ow.tab === "main" && !document.querySelector(".sc-list")`)
	p.do(`owShowTab("scripts", "before_write")`)
	p.until("matn saqlangan", `ow.editors.length === 1 && ow.editors[0].getValue() === "x := yoq_nom\n" && `+at("form_commands/0/script")+`.classList.contains("dirty")`)
	p.until("bekor qiliş tarixi", `(ow.editors[0].trigger("t", "undo"), ow.editors[0].getValue() === "") && (ow.editors[0].trigger("t", "redo"), ow.editors[0].getValue() === "x := yoq_nom\n")`)
	if n := len(p.dialogs()); n != 0 {
		t.Errorf("vkladka almaşganda savol çiqmasligi kerak: %d", n)
	}
	// Yangi maydon hodisasi.
	p.until("yangi on_change", `((s) => s && (s.value = "note", s.dispatchEvent(new Event("change")), true))(document.querySelector('select[data-add="on_change"]'))`)
	p.until("yangi joy", at("on_change/note")+`?.classList.contains("active") && (ow.editors[0].setValue("set_header({amount: \"1\"})\n"), true)`)

	p.click("saqlaş", `document.querySelector("[data-scripts-save]")`)
	p.until("saqlandi", `!scriptsDirty() && `+at("on_change/note")+` && document.querySelector("[data-scripts-save]").disabled`)
	want := strings.Replace(src, `set_header({note: "a"})`, `set_header({note: "b"})`, 1) + "before_write: |\n  x := yoq_nom\non_change:\n  note: |\n    set_header({amount: \"1\"})\n"
	if b, _ := os.ReadFile(file); string(b) != want {
		t.Errorf("fayl:\n%s\nkutilgan:\n%s", b, want)
	}

	// Obyekt moduli: yaratiladi, import qilingan joyi körinadi va bosilsa oçiladi.
	p.click("modul", `document.querySelector('button[data-add="module"]')`)
	p.until("modul muharriri", at("@module")+`?.classList.contains("active") && ow.editors[0].getValue().includes("export {")`)
	p.click("hodisa", at("on_open"))
	p.until("import yozildi", `ow.editors[0].getValue().includes("is_new") && ow.editors[0].executeEdits("t", [{ range: new monaco.Range(1, 1, 1, 1), text: "opened := import(\"opened\")\n" }])`)
	p.do(`ow.saveScripts()`)
	p.until("saqlandi", `!scriptsDirty()`)
	p.click("modul qatori", at("@module"))
	p.until("import joyi", `document.querySelectorAll(".sc-uses a").length === 1 && !document.querySelector(".sc-uses").hidden`)
	p.screenshot("module")
	p.click("joyga ötiş", `document.querySelector(".sc-uses a")`)
	p.until("skript oçildi", at("on_open")+`.classList.contains("active") && document.querySelector(".sc-uses").hidden`)
	if b, err := os.ReadFile(filepath.Join(a.schema, "modules", "opened.tengo")); err != nil || !strings.Contains(string(b), "hello: func(x)") {
		t.Errorf("modul fayli: %v %s", err, b)
	}
	b, _ := os.ReadFile(file)
	want = string(b)

	// Fayl boşqa joyda özgargan: ustidan yozilmaydi, matn qoladi.
	if err := os.WriteFile(file, []byte(strings.Replace(want, "x := yoq_nom", "y := 1", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	p.click("yana yoziş", at("before_write"))
	p.until("özgartirildi", `(ow.editors[0].setValue("x := 3\n"), true)`)
	p.expectError("409")
	p.do(`ow.saveScripts()`)
	p.until("rad etildi", `scriptsDirty() && ow.editors[0].getValue() === "x := 3\n"`)
	if d := p.dialogs(); len(d) != 1 || !strings.Contains(d[0], "documents/opened.yaml") {
		t.Errorf("ogohlantiriş: %v", d)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "y := 1") {
		t.Errorf("begona özgariş yöqoldi:\n%s", b)
	}
}

// dialogs - şu paytgaça çiqqan confirm/alert matnlari.
func (p *page) dialogs() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.dialog...)
}
