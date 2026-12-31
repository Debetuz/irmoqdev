package uitest

import (
	"os"
	"path/filepath"
	"testing"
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
