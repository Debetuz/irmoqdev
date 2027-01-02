package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// «Fayllar» bölimiga command_panel.titles bilan nom berilsa faqat sarlavha almaşadi (O57): avval butun bölim matnga aylanib,
// fayllar röyxati va qöşiş tugmasi yöqolardi. Fayllar soni sarlavhada qoladi.
func TestUI_AttachmentsTitle(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		text := `kind: document
name: Paper
header:
  - {name: note, type: string, length: 50, optional: true, synonyms: {ru: "Заметка", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
command_panel:
  titles:
    attachments: {ru: "Сканы", uz-Cyrl: "Нусхалар", uz-Latn: "Nusxalar", en: "Scans"}
    history: {ru: "Журнал", uz-Cyrl: "Журнал", uz-Latn: "Jurnal", en: "Log"}
`
		if err := os.WriteFile(filepath.Join(dir, "documents", "paper.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	var d struct {
		ID string `json:"id"`
	}
	a.call("POST", "/documents/Paper", map[string]any{"header": map[string]any{"note": "bir"}}, &d)
	p.open("/#/document/Paper/" + d.ID)
	title := `({ru: "Сканы", "uz-Cyrl": "Нусхалар", "uz-Latn": "Nusxalar", en: "Scans"})[i18n.lang]`
	card := `document.querySelector("[data-cmd=attachments]")`
	p.until("bölim joyida", card+`?.querySelector(".card-head h2")?.textContent === `+title+` && !!`+card+`.querySelector("input[type=file]")`)
	p.do(`(() => { const dt = new DataTransfer(); dt.items.add(new File(["salom"], "xat.txt", { type: "text/plain" }));
	  const f = ` + card + `.querySelector("input[type=file]"); f.files = dt.files; f.dispatchEvent(new Event("change", { bubbles: true })); })()`)
	p.until("fayl va soni", card+`.textContent.includes("xat.txt") && `+card+`.querySelector("h2").textContent === `+title+` + " (1)"`)
	p.screenshot("fayllar-sarlavhasi")
}
