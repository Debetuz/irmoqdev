package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Şartli körinadigan maydonlar (visible_when): yaşirilgan maydonning yozuvi ham, kiritiş joyi ham körinmaydi va joy
// egallamaydi - har maydon turi, oddiy forma va form.layout uçun (2026-12-26: `.ref-field { display: flex }` hidden
// atributini bosib, havola maydoni nomsiz qolardi).
const visFields = `  - {name: op, type: enum, values: [a, b], optional: true, synonyms: {ru: "Вид", uz-Cyrl: "Амал", uz-Latn: "Amal", en: "Operation"}}
  - {name: partner, type: ref, ref: Catalog.Counterparties, optional: true, visible_when: [{field: op, equals: b}], required_when: [{field: op, equals: b}], synonyms: {ru: "F-partner", uz-Cyrl: "F-partner", uz-Latn: "F-partner", en: "F-partner"}}
  - {name: sale, type: ref, ref: Document.Sale, optional: true, visible_when: [{field: op, equals: b}], required_when: [{field: op, equals: b}], synonyms: {ru: "F-sale", uz-Cyrl: "F-sale", uz-Latn: "F-sale", en: "F-sale"}}
  - {name: kind, type: enum, values: [x, y], optional: true, value_synonyms: {y: {ru: "Два слова", uz-Cyrl: "Икки сўз", uz-Latn: "Ikki söz", en: "Two words"}}, visible_when: [{field: op, equals: b}], required_when: [{field: op, equals: b}], synonyms: {ru: "F-kind", uz-Cyrl: "F-kind", uz-Latn: "F-kind", en: "F-kind"}}
  - {name: extra, type: string, length: 30, optional: true, visible_when: [{field: op, equals: b}], required_when: [{field: op, equals: b}], synonyms: {ru: "F-extra", uz-Cyrl: "F-extra", uz-Latn: "F-extra", en: "F-extra"}}
  - {name: amount, type: decimal, precision: 18, scale: 2, optional: true, visible_when: [{field: op, equals: b}], required_when: [{field: op, equals: b}], synonyms: {ru: "F-amount", uz-Cyrl: "F-amount", uz-Latn: "F-amount", en: "F-amount"}}
  - {name: due, type: timestamp, optional: true, visible_when: [{field: op, equals: b}], required_when: [{field: op, equals: b}], synonyms: {ru: "F-due", uz-Cyrl: "F-due", uz-Latn: "F-due", en: "F-due"}}
  - {name: about, type: string, length: 200, multiline: true, optional: true, visible_when: [{field: op, equals: b}], required_when: [{field: op, equals: b}], synonyms: {ru: "F-about", uz-Cyrl: "F-about", uz-Latn: "F-about", en: "F-about"}}
  - {name: rich, type: string, length: 500, format: richtext, optional: true, visible_when: [{field: op, equals: b}], required_when: [{field: op, equals: b}], synonyms: {ru: "F-rich", uz-Cyrl: "F-rich", uz-Latn: "F-rich", en: "F-rich"}}
  - {name: photo, type: string, format: image, optional: true, visible_when: [{field: op, equals: b}], required_when: [{field: op, equals: b}], synonyms: {ru: "F-photo", uz-Cyrl: "F-photo", uz-Latn: "F-photo", en: "F-photo"}}
  - {name: code, type: string, length: 20, optional: true, visible_when: [{field: op, equals: b}], required_when: [{field: op, equals: b}], synonyms: {ru: "F-code", uz-Cyrl: "F-code", uz-Latn: "F-code", en: "F-code"}}
  - {name: note, type: string, length: 50, optional: true, synonyms: {ru: "Примечание", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
`

var visNames = []string{"partner", "sale", "kind", "extra", "amount", "due", "about", "rich", "photo", "code"}

func visApp(t *testing.T) *app {
	return startAppWith(t, func(dir string) {
		for name, text := range map[string]string{
			"documents/visflat.yaml": "kind: document\nname: VisFlat\nheader:\n" + visFields,
			"documents/vislayout.yaml": "kind: document\nname: VisLayout\nheader:\n" + visFields + `form:
  layout:
    - group: main
      items: [{field: op}, {field: partner}, {field: sale}, {field: photo, title_position: top}, {field: rich}, {field: code, multiline: 3}]
    - group: line
      direction: horizontal
      items: [{field: amount}, {field: due, title_position: top}, {field: about, stretch: true}]
    - group: views
      items: [{field: kind, view: radio}, {field: extra, view: label}, {field: note}]
`,
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// visState - körinib turgan yozuvlar va boşqaruvlar. Boşqaruv maydoni data-vis bilan belgilangan.
const visState = `(() => {
  const seen = (e) => { const r = e.getBoundingClientRect(); return !!e.offsetParent && r.width > 0 && r.height > 0; };
  const root = document.querySelector("main form") || document.querySelector("main");
  const labels = [...root.querySelectorAll("label")].filter(seen).map((l) => l.textContent.trim()).filter((s) => s.startsWith("F-"));
  const boxes = [...root.querySelectorAll(".ref-field, .img-input, .field-view, .field-ml, .fp-field, .field-top, .form-hfield, .rich, input, select, textarea, [contenteditable]")].filter(seen).length;
  return { Labels: labels.sort().join(" "), Req: root.querySelectorAll("label.req").length, Boxes: boxes, Height: Math.round(root.getBoundingClientRect().height) }; })()`

func TestUI_HiddenFieldsTakeNoSpace(t *testing.T) {
	a := visApp(t)
	a.seed()
	p := newPage(t, a.url)
	var all []string
	for _, n := range visNames {
		all = append(all, "F-"+n)
	}
	type st struct {
		Labels             string
		Req, Boxes, Height int
	}
	read := func() (s st) {
		t.Helper()
		if err := p.eval(visState, &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, doc := range []string{"VisFlat", "VisLayout"} {
		p.open("/#/document/" + doc + "/new")
		p.until(doc+" formasi", field("documents", doc, "op"))
		set := func(v string) {
			t.Helper()
			p.until("amal "+v, fmt.Sprintf(`(() => { const s = %s; s.value = %s; s.dispatchEvent(new Event("change", { bubbles: true })); return true; })()`, field("documents", doc, "op"), js(v)))
		}
		names := `[...document.querySelectorAll("main label")].filter((l) => l.offsetParent && l.textContent.trim().startsWith("F-")).length`
		set("a")
		p.until(doc+": yozuvlar yaşirindi", names+" === 0")
		off := read()
		p.screenshot(doc + "-a")
		// Yaşirilgan maydonlarning özi: kiritiş elementi ham, öramasi ham körinmasin. Qoladigani - op, note va sana.
		var left []string
		if err := p.eval(`[...document.querySelectorAll("main .ref-field, main .img-input, main .field-view, main .field-ml, main .rich, main textarea, main input[type=checkbox], main input[type=radio], main input[type=number], main .field-top, main .form-hfield")]
		  .filter((e) => e.offsetParent && !e.closest(".doc-date-field") && !e.querySelector(".doc-date-field")).map((e) => e.className || e.tagName + ":" + e.type)`, &left); err != nil {
			t.Fatal(err)
		}
		if len(left) > 0 {
			t.Errorf("%s: yaşirin maydonlardan qolgani: %s", doc, strings.Join(left, ", "))
		}
		if n := p.str(`String([...document.querySelectorAll("main form .card, main .form-group")].filter((e) => e.offsetParent && !e.querySelector("table") && ![...e.querySelectorAll("input, select, textarea, button")].some((c) => c.offsetParent)).length)`); n != "0" {
			t.Errorf("%s: %s ta böş karta qoldi", doc, n)
		}
		set("b")
		p.until(doc+": yozuvlar qaytdi", names+fmt.Sprintf(" === %d", len(visNames)))
		on := read()
		p.screenshot(doc + "-b")
		if want := strings.Join(sorted(all), " "); on.Labels != want {
			t.Errorf("%s: yozuvlar %q, kutilgan %q", doc, on.Labels, want)
		}
		if on.Req != len(visNames) || on.Height <= off.Height {
			t.Errorf("%s: majburiylik belgisi %d, balandlik %d -> %d", doc, on.Req, off.Height, on.Height)
		}
		// Asl element örniga matn, radio yoki textarea çizilgan maydonda asl element qaytib çiqmasin.
		var twice []string
		if err := p.eval(`[...document.querySelectorAll("main .field-view > :first-child, main .field-ml > :first-child")].filter((e) => e.offsetParent).map((e) => e.tagName)`, &twice); err != nil {
			t.Fatal(err)
		}
		if len(twice) > 0 {
			t.Errorf("%s: maydon ikki marta çizildi: %v", doc, twice)
		}
		set("a")
		p.until(doc+": yana yaşirindi", names+" === 0")
		if again := read(); again.Height != off.Height || again.Boxes != off.Boxes {
			t.Errorf("%s: qayta yaşirişda %+v, avval %+v", doc, again, off)
		}
	}

	// Konfigurator jonli körinişida şartli maydonlar yaşirilmaydi: aks holda ularni bosib tanlab bölmaydi.
	p.open("/#/formpreview/document/VisLayout")
	p.until("jonli köriniş", `document.body.classList.contains("form-preview") && document.querySelectorAll("main [data-fpath]").length > 10`)
	p.until("şartli maydonlar körinadi", `[...document.querySelectorAll("main .ref-field")].some((e) => e.offsetParent)`)
	p.until("jonli körinişda hamma yozuv", fmt.Sprintf(`[...document.querySelectorAll("main label")].filter((l) => l.offsetParent && l.textContent.trim().startsWith("F-")).length === %d`, len(visNames)))
}

func sorted(s []string) []string {
	out := append([]string(nil), s...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// Eski bazada ustun hali NOT NULL bölsa (tuzatişgaça yoki qölda özgartirilgan baza) xabar maydon nomini aytadi, 4 tilda.
func TestUI_NotNullNamesField(t *testing.T) {
	a := errApp(t)
	var ddl string
	if err := a.eng.DB().QueryRow("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'catalog_moneyplaces'").Scan(&ddl); err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(ddl, " kind TEXT", " kind TEXT NOT NULL", 1)
	if old == ddl {
		t.Fatal(ddl)
	}
	for _, q := range []string{"DROP TABLE catalog_moneyplaces", old} {
		if _, err := a.eng.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	p := newPage(t, a.url)
	p.expectError("400")
	for lang, want := range map[string]string{
		"ru": "Поле «Вид» не заполнено", "uz-Cyrl": "«Тури» майдони тўлдирилмаган", "uz-Latn": "«Turi» maydoni töldirilmagan", "en": "Field \"Kind\" is not filled in",
	} {
		p.open("/#/catalog/MoneyPlaces")
		if err := p.eval(fmt.Sprintf(`localStorage.setItem("irmoq_lang", %s)`, js(lang)), nil); err != nil {
			t.Fatal(err)
		}
		p.open("/#/catalog/MoneyPlaces/new")
		p.until("til "+lang, fmt.Sprintf(`i18n.lang === %s && state.meta`, js(lang)))
		p.fill("nomi", field("catalogs", "MoneyPlaces", "title"), "Kassa")
		p.click("saqlaş", cmd("save"))
		p.until("sabab", `document.querySelector("main .alert.err .err-text")`)
		if got := p.str(`document.querySelector("main .alert.err .err-text").textContent`); got != want {
			t.Errorf("%s: %q, kutilgan %q", lang, got, want)
		}
		p.until("maydon belgilandi", field("catalogs", "MoneyPlaces", "kind")+`.classList.contains("field-err")`)
		// «Batafsil» joyini aytadi, lekin drayverning xom matnisiz (C-F27).
		p.until("texnik matn", `document.querySelector("main .alert.err details").textContent.includes("catalog_moneyplaces.kind")`)
		if got := p.str(`document.querySelector("main .alert.err").textContent`); strings.Contains(got, "constraint failed") {
			t.Errorf("%s: drayver matni körindi: %s", lang, got)
		}
		p.discard()
	}
	p.screenshot("notnull")
}
