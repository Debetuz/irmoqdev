package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

const dirtyRichDoc = `kind: document
name: Album
header:
  - {name: note, type: string, length: 50, optional: true, synonyms: {ru: "Заметка", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
  - {name: mark, type: string, length: 50, optional: true, synonyms: {ru: "Метка", uz-Cyrl: "Белги", uz-Latn: "Belgi", en: "Mark"}}
  - {name: pic, type: string, format: image, optional: true, synonyms: {ru: "Фото", uz-Cyrl: "Расм", uz-Latn: "Rasm", en: "Photo"}}
  - {name: about, type: string, format: richtext, optional: true, synonyms: {ru: "Описание", uz-Cyrl: "Таъриф", uz-Latn: "Taʼrif", en: "About"}}
on_open: |
  if is_new { set_header({mark: "q", about: "<b>skript</b>"}) }
`

// Formatlangan matn va rasm ham saqlanmagan özgariş (O111): avval faqat input, select va textarea soliştirilardi, yozilgan matn
// savolsiz yöqolardi. Skript qöygani va qaytarib yozilgani özgariş emas.
func TestUI_UnsavedRichTextAndImage(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "documents", "album.yaml"), []byte(dirtyRichDoc), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	var saved struct {
		ID string `json:"id"`
	}
	a.call("POST", "/documents/Album", map[string]any{"header": map[string]any{"note": "bir", "about": "<b>eski</b> matn"}}, &saved)
	rich := `document.querySelector(".rich-edit")`
	open := func(id, text string) {
		t.Helper()
		p.do(`dirtyGuard = null, location.hash = "#/document/Album/` + id + `"`)
		p.until("forma", `location.hash.endsWith("`+id+`") && `+rich+`?.textContent === `+js(text)+` && !!dirtyGuard?.snap`)
		p.settle()
	}
	dirty := func(what, want string) {
		t.Helper()
		if got := p.str(`String(isDirty())`); got != want {
			t.Errorf("%s: özgariş %s, kutilgan %s", what, got, want)
		}
	}
	p.open("/")
	open(saved.ID, "eski matn")
	dirty("tegilmagan forma", "false")
	p.click("matn", rich)
	dirty("matnga faqat kirildi", "false")
	p.do(`document.execCommand("insertText", false, "yangi ")`)
	dirty("matn yozildi", "true")
	p.do(`document.execCommand("undo")`)
	dirty("matn qaytarildi", "false")
	p.do(`(async () => { const c = document.createElement("canvas"); c.width = c.height = 30; c.getContext("2d").fillRect(5, 5, 20, 20);
	  const b = await new Promise((r) => c.toBlob(r, "image/png")), dt = new DataTransfer(); dt.items.add(new File([b], "r.png", { type: "image/png" }));
	  const f = document.querySelector(".img-actions input[type=file]"); f.files = dt.files; f.dispatchEvent(new Event("change", { bubbles: true })); })()`)
	p.until("rasm yuklandi", `document.querySelector(".img-field img")?.naturalWidth === 30`)
	dirty("rasm qöyildi", "true")
	p.click("öçiriş", `document.querySelector(".img-actions button:nth-child(2)")`)
	dirty("rasm olib taşlandi", "false")

	// on_open yangi hujjatga qöygan matn foydalanuvçi özgarişi emas.
	open("new", "skript")
	dirty("skript töldirdi", "false")
	p.click("matn", rich)
	p.do(`document.execCommand("insertText", false, "men ")`)
	dirty("skriptdan keyin yozildi", "true")
	p.do(`dirtyGuard = null`)
}
