package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

const imageDoc = `kind: document
name: Photo
header:
  - {name: note, type: string, length: 50, optional: true, synonyms: {ru: "Заметка", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
  - {name: seen, type: string, length: 50, optional: true, synonyms: {ru: "Видел", uz-Cyrl: "Кўрди", uz-Latn: "Kördi", en: "Seen"}}
  - {name: pic, type: string, format: image, optional: true, synonyms: {ru: "Фото", uz-Cyrl: "Расм", uz-Latn: "Rasm", en: "Photo"}}
  - {name: about, type: string, format: richtext, optional: true, synonyms: {ru: "Описание", uz-Cyrl: "Таъриф", uz-Latn: "Taʼrif", en: "About"}}
on_change:
  note: |
    set_header({seen: header.pic, pic: constants.logo, about: "<b>qalin</b>"})
`

// Skript qöygan rasm va formatlangan matn formada körinadi, saqlanadi; skript ham ularning joriy qiymatini oladi.
func TestUI_ScriptSetsImage(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		for name, text := range map[string]string{"documents/photo.yaml": imageDoc,
			"constants/uitest_logo.yaml": "kind: constants\nconstants:\n  - {name: logo, type: string, format: image, synonyms: {ru: \"Логотип\", uz-Cyrl: \"Логотип\", uz-Latn: \"Logotip\", en: \"Logo\"}}\n"} {
			path := filepath.Join(dir, filepath.FromSlash(name))
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	p := newPage(t, a.url)
	p.open("/")
	p.do(`(async () => { const c = document.createElement("canvas"); c.width = c.height = 40; c.getContext("2d").fillRect(5, 5, 30, 30);
	  const b = await new Promise((r) => c.toBlob(r, "image/png")); window.logoId = await uploadImage(new File([b], "logo.png", { type: "image/png" })); })()`)
	logo := p.str("logoId")
	var c struct {
		Version int `json:"version"`
	}
	a.call("GET", "/constants", nil, &c)
	a.call("PUT", "/constants", map[string]any{"values": map[string]any{"logo": logo}, "version": c.Version}, nil)

	p.open("/#/document/Photo/new")
	note := field("documents", "Photo", "note")
	p.fill("izoh", note, "bir")
	p.tab()
	p.until("rasm va matn körindi", `document.querySelector(".img-field img")?.naturalWidth === 40 && document.querySelector(".rich-edit b")?.textContent === "qalin"`)
	p.fill("izoh", note, "ikki")
	p.tab()
	p.until("skript rasmning joriy qiymatini oldi", "("+field("documents", "Photo", "seen")+").value === "+js(logo))
	p.screenshot("rasm")
}
