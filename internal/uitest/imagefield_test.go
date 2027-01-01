package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
  pic: |
    set_header({seen: "rasm=" + string(header.pic)})
  about: |
    set_header({seen: "matn=" + string(header.about)})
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

	// Skript rasm va matnning yangi qiymatini oladi: öçirilganda, yuklangandan keyin va matndan çiqqanda.
	seen := "(" + field("documents", "Photo", "seen") + ").value"
	// Kursor matnda turganda skript uni almaştirdi, foydalanuvçi heç narsa yozmay çiqdi: matnning on_change'i işlamaydi.
	rich := `document.querySelector(".rich-edit")`
	p.click("matn", rich)
	p.do(`document.execCommand("insertText", false, "boşqa ")`)
	p.click("izoh", note)
	p.until("matn skriptga yetdi", seen+`.startsWith("matn=")`)
	p.do(`(() => { window.was = window.fetch; window.fetch = async (u, o) => { const r = await was(u, o);
	  if (String(u).includes("/on-change")) await new Promise((go) => { window.held = go; }); return r; }; })()`)
	p.fill("izoh", note, "tört")
	p.click("matn", rich)
	p.until("javob uşlandi", `!!window.held && document.activeElement === `+rich)
	p.do(`window.fetch = was, held()`)
	p.until("skript matni", rich+`.textContent === "qalin" && `+seen+` === `+js(logo))
	p.click("izoh", note)
	p.settle()
	if got := p.str(seen); got != logo {
		t.Errorf("skript qöygan matn foydalanuvçi tahriri deb olindi: %s", got)
	}
	p.click("öçiriş", `document.querySelector(".img-actions button:nth-child(2)")`)
	p.until("böş rasm", seen+` === "rasm="`)
	p.do(`(() => { window.real = window.fetch; window.ups = []; window.fetch = async (u, o) => { const r = await real(u, o);
	  if (o && o.method === "POST" && String(u).endsWith("/images")) await new Promise((go) => ups.push(go)); return r; };
	  window.choose = async (w) => { const c = document.createElement("canvas"); c.width = c.height = w; c.getContext("2d").fillRect(1, 1, 5, 5);
	    const b = await new Promise((r) => c.toBlob(r, "image/png")), dt = new DataTransfer(); dt.items.add(new File([b], "r.png", { type: "image/png" }));
	    const f = document.querySelector(".img-actions input[type=file]"); f.files = dt.files; f.dispatchEvent(new Event("change", { bubbles: true })); }; })()`)
	p.do(`choose(60)`)
	p.until("yuklaş ketdi", `ups.length === 1`)
	p.fill("izoh", note, "uç") // şu orada skript boşqa rasm qöydi
	p.tab()
	p.until("skript rasmi", `document.querySelector(".img-field img")?.naturalWidth === 40`)
	p.do(`ups[0]()`)
	p.settle()
	if got := p.str(`document.querySelector(".img-field img")?.naturalWidth`); got != "40" {
		t.Errorf("keçikkan yuklaş keyingi rasmni almaştirdi: %s", got)
	}
	p.do(`choose(50)`)
	p.until("yuklaş ketdi", `ups.length === 2`)
	p.do(`ups[1]()`)
	p.until("yangi rasm va uning idʼsi", `document.querySelector(".img-field img")?.naturalWidth === 50 && /^rasm=[0-9a-f-]{36}$/.test(`+seen+`)`)
	pic := p.str(seen)
	p.click("matn", `document.querySelector(".rich-edit")`)
	p.do(`document.execCommand("insertText", false, "yangi ")`)
	p.click("izoh", note)
	p.until("matn skriptga yetdi", seen+`.startsWith("matn=") && `+seen+`.includes("yangi")`)

	// Saqlangaç qayta oçilganda ham öşa rasm va matn.
	p.click("yoziş", byText("main button", `t("common.save")`))
	p.until("saqlandi", `/#\/document\/Photo\/[0-9a-f-]{36}/.test(location.hash)`)
	id := p.str(`location.hash.split("/").pop()`)
	var saved struct {
		Header map[string]any `json:"header"`
	}
	a.call("GET", "/documents/Photo/"+id, nil, &saved)
	if "rasm="+saved.Header["pic"].(string) != pic {
		t.Errorf("saqlangan rasm %v, kutilgan %s", saved.Header["pic"], pic)
	}
	p.open("/")
	p.open("/#/document/Photo/" + id)
	p.until("qayta oçildi", `document.querySelector(".img-field img")?.naturalWidth === 50 && document.querySelector(".rich-edit")?.textContent.includes("yangi")`)

	// Token almaşsa eski hisobning rasmlari keşdan taşlanadi.
	p.do(`localStorage.setItem("irmoq_token", "boşqa"), imageURL(` + js(strings.TrimPrefix(pic, "rasm=")) + `).then((u) => { window.other = String(u); })`)
	if got := p.str("other"); got != "null" && p.str(`imageCache.size`) != "1" {
		t.Errorf("keşda eski hisob rasmlari qoldi: %s", p.str(`imageCache.size`))
	}
}

// Kelgan rasm ✕ ni boşqa maydon turgan joyga olib kelmaydi: şu lahzada uni bosgan odam rasmni öçirib qöyardi. Tor ustunda ham rasm
// körinadi, ✕ ekranda qoladi.
func TestUI_ImageClearStaysInPlace(t *testing.T) {
	for name, form := range map[string]string{
		"oddiy": "",
		"qator": `form:
  layout:
    - group: line
      direction: horizontal
      items: [{field: photo, title_position: none}, {field: beside, title_position: none, width: 24}]
    - group: rest
      items: [{field: below}]
`,
		"orada": `form:
  layout:
    - group: line
      direction: horizontal
      items: [{field: beside, title_position: none, width: 47}, {field: photo, title_position: none}, {field: below, title_position: none, width: 40}]
`,
		"ustun": `form:
  groups:
    - title: Main
      columns: 4
      fields: [f1, f2, f3, photo]
    - title: Rest
      fields: [beside, below]
`} {
		t.Run(name, func(t *testing.T) { imageClearStays(t, form) })
	}
}

func imageClearStays(t *testing.T, form string) {
	a := watchApp(t, `header:
  - {name: photo, type: string, format: image, optional: true}
  - {name: beside, type: string, length: 20, optional: true}
  - {name: f1, type: string, length: 20, optional: true, synonyms: {en: Invoice number, ru: Номер накладной}}
  - {name: f2, type: string, length: 20, optional: true, synonyms: {en: Customer name, ru: Имя покупателя}}
  - {name: f3, type: string, length: 20, optional: true, synonyms: {en: Delivery address, ru: Адрес доставки}}
  - {name: below, type: string, length: 20, optional: true}
`+form)
	p := newPage(t, a.url)
	for _, w := range []int{1366, 1024, 360} {
		p.size(w, 1500)
		p.open("/#/document/Watch/new")
		p.until("forma", `!!document.querySelector("main .img-input") && document.querySelectorAll("main input[type=text]").length >= 5`)
		p.settle()
		var got string
		if err := p.eval(`(async () => { const box = document.querySelector("main .img-input"), clear = box.querySelector(".img-actions button:nth-child(2)"), bad = new Set();
		  const was = [...document.querySelectorAll("main input, main button, main select")].filter((e) => !box.contains(e)).map((e) => e.getBoundingClientRect()).filter((r) => r.width);
		  const look = () => { const r = clear.getBoundingClientRect(); // ✕ va maydonlarning ESKI örni kesişmaydi
		    if (r.width && was.some((q) => r.left < q.right && q.left < r.right && r.top < q.bottom && q.top < r.bottom)) bad.add("✕ boşqa maydon örnida"); return r; };
		  if (getComputedStyle(clear).visibility !== "hidden") bad.add("rasm yöqda ✕ körinadi");
		  const c = document.createElement("canvas"); c.width = c.height = 160; c.getContext("2d").fillRect(0, 0, 160, 160);
		  const blob = await new Promise((r) => c.toBlob(r, "image/png")), dt = new DataTransfer(); dt.items.add(new File([blob], "a.png", { type: "image/png" }));
		  const f = box.querySelector("input[type=file]"); f.files = dt.files; f.dispatchEvent(new Event("change", { bubbles: true }));
		  for (const end = Date.now() + 8000; Date.now() < end; await new Promise((r) => setTimeout(r, 5))) {
		    look(); const img = box.querySelector("img"); if (img?.naturalWidth !== 160) continue;
		    const r = look(), q = img.getBoundingClientRect(), v = document.documentElement.clientWidth;
		    if (getComputedStyle(clear).visibility !== "visible") bad.add("rasm bor, ✕ yöq");
		    if (r.right > v) bad.add("✕ ekrandan çiqdi");
		    if (q.width < 40 || q.right > v) bad.add("rasm körinmaydi: " + Math.round(q.width) + " px, " + Math.round(q.right) + " / " + v);
		    return [...bad].join("; "); }
		  return "rasm kelmadi"; })()`, &got); err != nil {
			t.Fatal(err)
		}
		if got != "" {
			t.Errorf("%d px: %s", w, got)
		}
		p.screenshot(fmt.Sprint(w))
		p.do(`dirtyGuard = null, 0`)
	}
}
