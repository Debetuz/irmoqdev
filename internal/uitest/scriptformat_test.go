package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Muharrirda (YAML içidagi skript bloki): tekislaş bitta bekor qiliş qadami, namuna kontekstga qarab taklif qilinadi.
func TestUI_FormatAndSnippets(t *testing.T) {
	a := errAppWith(t, nil)
	const messy = "kind: catalog\nname: Messy\nattributes:\n  - {name: title, type: string, length: 20}\nbefore_write: |\n  if object.title == \"a\" {\n  reject(\"a\")\n        }\n\n"
	if err := os.WriteFile(filepath.Join(a.schema, "catalogs", "messy.yaml"), []byte(messy), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)

	// Muharrir: before_write bloki içida.
	p.until("fayl oçildi", `openText("catalogs/messy.yaml").then(() => !!(window.monaco && editor && editor.getModel()))`)
	p.until("tekislandi", `(editor.setPosition({ lineNumber: 7, column: 3 }), editor.getAction("irmoq.format").run().then(() => editor.getModel().getLineContent(7) === "      reject(\"a\")" && editor.getModel().getLineContent(8) === "  }"))`)
	p.until("bitta qadamda qaytdi", `(editor.trigger("t", "undo"), editor.getModel().getLineContent(7) === "  reject(\"a\")" && editor.getModel().getLineContent(8) === "        }")`)

	// Avtotöldiriş: namuna id'sining boşi yozilsa - kontekstga mosi köringanlar orasida, boşqasi yöq.
	typed := func(text string) {
		p.until("yozildi "+text, `(editor.focus(), editor.executeEdits("t", [{ range: new monaco.Range(9, 1, 9, editor.getModel().getLineMaxColumn(9)), text: `+js(text)+` }]), editor.setPosition({ lineNumber: 9, column: editor.getModel().getLineMaxColumn(9) }), editor.trigger("t", "editor.action.triggerSuggest", {}), true)`)
	}
	const shown = `[...document.querySelectorAll(".suggest-widget.visible .monaco-list-row .label-name")].map((x) => x.textContent)`
	typed("  reject_em")
	p.until("kontekstdagi namuna", shown+`.includes(t("cfg.snip_reject_empty"))`)
	p.until("yopildi", `(editor.trigger("t", "hideSuggestWidget", {}), !document.querySelector(".suggest-widget.visible"))`)
	typed("  movement_r")
	p.do(`new Promise((r) => setTimeout(r, 500))`)
	if got := p.str(shown + `.includes(t("cfg.snip_movement_rows"))`); got != "false" {
		t.Error("ötkaziş namunasi before_write içida taklif qilindi")
	}
	p.until("tozalandi", `(editor.trigger("t", "hideSuggestWidget", {}), editor.executeEdits("t", [{ range: new monaco.Range(9, 1, 9, editor.getModel().getLineMaxColumn(9)), text: "  " }]), true)`)
	p.do(`(editor.setPosition({ lineNumber: 9, column: 3 }), editor.getAction("irmoq.snippet").run(), true)`)
	p.until("röyxat", `!!document.querySelector('.snip-list [data-snip="reject_empty"]') && !document.querySelector('.snip-list [data-snip="movement_rows"]')`)
	p.screenshot("snippets")
	p.click("namuna", `document.querySelector('.snip-list [data-snip="reject_empty"]')`)
	p.until("qöyildi", `editor.getModel().getLineContent(9).startsWith("  if !is_filled(object.title) { reject(") && !document.querySelector(".snip-list")`)
}

// YAML blokining çegarasi: `|2` da çekiniş kalitdan sanaladi, namuna çekinişsiz qatorda ham blok içida qoladi va faqat şu
// turdagi obyektda işlaydigani taklif qilinadi. Natija YAML sifatida öqiladi.
func TestUI_ScriptBlockBounds(t *testing.T) {
	a := errAppWith(t, nil)
	files := map[string]string{
		"processors/z_indent.yaml":  "kind: processor\nname: ZIndent\nscript_inline: |2-  # izoh\n      if true {\n         x := `a\n    b\n         c`\n      }\n",
		"processors/z_blank.yaml":   "kind: processor\nname: ZBlank\nscript_inline: |\n  if true {\n\n  }\n  x := 1\n",
		"processors/z_empty.yaml":   "kind: processor\nname: ZEmpty\nscript_inline: |\n\n",
		"http_services/z_http.yaml": "kind: http_service\nname: ZHttp\nbase_path: zz\nhandlers:\n  - script_inline: |\n      x := 1\n    method: GET\n    path: a\n",
	}
	for name, text := range files {
		path := filepath.Join(a.schema, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	open := func(name string, line, column int) {
		t.Helper()
		p.until(name, fmt.Sprintf(`openText(%s).then(() => (editor.setPosition({ lineNumber: %d, column: %d }), editor.getValue().includes("name: Z")))`, js(name), line, column))
	}
	script := func() string {
		t.Helper()
		var doc struct {
			Script string `yaml:"script_inline"`
		}
		if err := yaml.Unmarshal([]byte(p.str(`editor.getValue()`)), &doc); err != nil {
			t.Errorf("YAML buzildi: %v\n%s", err, p.str(`editor.getValue()`))
		}
		return doc.Script
	}
	insert := func(id string) {
		t.Helper()
		p.do(`(editor.getAction("irmoq.snippet").run(), true)`)
		p.until("röyxat", `!!document.querySelector('.snip-list [data-snip="`+id+`"]')`)
		p.do(`(window.snips = [...document.querySelectorAll(".snip-list [data-snip]")].map((e) => e.dataset.snip), true)`)
		p.click(id, `document.querySelector('.snip-list [data-snip="`+id+`"]')`)
		p.until("qöyildi", `!document.querySelector(".snip-list")`)
	}

	open("processors/z_indent.yaml", 4, 8)
	p.do(`editor.getAction("irmoq.format").run()`)
	if got, want := script(), "if true {\n    x := `a\n  b\n       c`\n}"; got != want {
		t.Errorf("tekislangan skript: %q, kutilgan %q", got, want)
	}

	open("processors/z_blank.yaml", 5, 1)
	insert("if")
	if got, want := script(), "if true {\n  if shart {\n    \n  }\n}\nx := 1\n"; got != want {
		t.Errorf("böş qatordagi namuna: %q, kutilgan %q", got, want)
	}
	if got := p.str(`snips.join()`); got != "if,if_else,for_rows,query,message,log_rows" {
		t.Errorf("işlovdagi namunalar: %s", got)
	}
	open("processors/z_empty.yaml", 4, 1)
	insert("message")
	if got := script(); got != "user_message(\"Xabar\")\n" {
		t.Errorf("böş blokdagi namuna: %q", got)
	}
	// Matnli qatorning boşi: namuna undan oldin, alohida qatorda.
	open("processors/z_blank.yaml", 9, 1)
	insert("message")
	if got := script(); !strings.HasSuffix(got, "}\nuser_message(\"Xabar\")\nx := 1\n") {
		t.Errorf("matn oldidagi namuna: %q", got)
	}

	// Röyxat bandining keyingi kaliti skriptga kirmaydi.
	open("http_services/z_http.yaml", 6, 10)
	if got := p.str(`JSON.stringify([scriptContexts(editor.getModel(), 6), scriptBlock(editor.getModel(), 6).to, !!scriptBlock(editor.getModel(), 7)])`); got != `[["http"],6,false]` {
		t.Errorf("HTTP servis bloki: %s", got)
	}

	// Oyna oçiq turganda boşqa faylga ötilsa, namuna ham, tekislangan matn ham unga tuşmaydi.
	p.do(`(editor.getAction("irmoq.snippet").run(), true)`)
	p.until("röyxat", `!!document.querySelector('.snip-list [data-snip="if"]')`)
	open("processors/z_empty.yaml", 1, 1)
	p.do(`(window.was = editor.getValue(), document.querySelector('.snip-list [data-snip="if"]').click(), true)`)
	p.settle()
	if p.str(`String(editor.getValue() === was)`) != "true" {
		t.Error("namuna boşqa faylga tuşdi")
	}
}
