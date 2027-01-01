package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// Jurnal körinişi serverdan kelguniça dizayner yopilsa yoki boşqa jurnal oçilsa: xato çiqmaydi, keçikkan javob yangi
// oynaga yozilmaydi.
func TestUI_JournalPreviewAfterClose(t *testing.T) {
	a := errAppWith(t, map[string]string{})
	for rel, text := range map[string]string{
		"documents/opened.yaml": openedDoc,
		"journals/uija.yaml":    "kind: journal\nname: UiJa\ndocuments: [Opened]\ncolumns: [note]\n",
		"journals/uijb.yaml":    "kind: journal\nname: UiJb\ndocuments: [Opened]\ncolumns: [note]\n",
	} {
		file := filepath.Join(a.schema, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(file), 0o755)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && !!state.meta`)
	// UiJa körinişi javobi uşlab turiladi: __javob(matn) - xato bilan, __javob("") - muvaffaqiyatli qaytaradi.
	p.do(`(() => {
		const real = api;
		window.__kut = [];
		window.__xato = [];
		window.addEventListener("unhandledrejection", (e) => window.__xato.push(String(e.reason)));
		api = (m, url, ...rest) => url.endsWith("/journals/UiJa/preview")
			? new Promise((ok, no) => window.__kut.push((err) => err ? no(new Error(err)) : ok({ mark: "UiJa" })))
			: real(m, url, ...rest);
		window.__javob = async (err) => { window.__kut.splice(0).forEach((f) => f(err)); await new Promise((r) => setTimeout(r, 50)); };
	})()`)
	for _, c := range []struct{ name, reply string }{{"javob", ""}, {"xato", "eski xato"}} {
		p.do(`openJournalDesigner("UiJa")`)
		p.until(c.name+": köriniş söraldi", `window.__kut.length > 0`)
		p.do(`resetDesigners()`)
		p.do(`window.__javob("` + c.reply + `")`)
		if got := p.str(`window.__xato.join("; ")`); got != "" {
			t.Errorf("%s: dizayner yopilgaç xato: %s", c.name, got)
		}

		p.do(`openJournalDesigner("UiJa")`)
		p.until(c.name+": köriniş yana söraldi", `window.__kut.length > 0`)
		p.do(`resetDesigners()`)
		p.do(`openJournalDesigner("UiJb")`)
		p.until(c.name+": boşqa jurnal oçildi", `jd?.name === "UiJb"`)
		p.do(`window.__posted = []; jd.frame = { contentWindow: { postMessage: (m) => window.__posted.push(m) } }`)
		p.do(`window.__javob("` + c.reply + `")`)
		if got := p.str(`String(window.__posted.some((m) => m.patch.mark === "UiJa"))`); got != "false" {
			t.Errorf("%s: UiJa körinişi UiJb oynasiga yuborildi", c.name)
		}
		if got := p.str(`jd.err`); got != "" {
			t.Errorf("%s: UiJa javobi UiJb oynasiga yozildi: %q", c.name, got)
		}
		p.do(`jdPreview()`)
		p.until(c.name+": öz körinişi keldi", `window.__posted.some((m) => m.name === "UiJb" && m.patch.mark === undefined)`)
		p.do(`resetDesigners()`)
	}
}
