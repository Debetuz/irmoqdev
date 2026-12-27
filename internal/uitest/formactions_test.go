package uitest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// formActions - sxemaga hujjat tugmalari joyini qöşadi (app.yaml `ui.form_actions`).
func formActions(t *testing.T, where string) func(dir string) {
	return func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "zz_app.yaml"), []byte("kind: app\nui: {form_actions: "+where+"}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// `form_actions: both`: pastki tugmalar qatori faqat hujjat ekranga siğmaganda çiqadi (0.59).
func TestUI_FormActionsBoth(t *testing.T) {
	a := startAppWith(t, formActions(t, "both"))
	a.seed()
	p := newPage(t, a.url)
	height := func(h int) {
		t.Helper()
		if err := p.b.call(context.Background(), p.session, "Emulation.setDeviceMetricsOverride",
			map[string]any{"width": 1300, "height": h, "deviceScaleFactor": 1, "mobile": false}, nil); err != nil {
			t.Fatal(err)
		}
	}
	const bottom = `document.querySelector("main .actions-bar.card:not(.top-actions)")`
	const top = `document.querySelector("main .top-actions")`
	height(900)
	p.open("/#/document/Sale/new")
	p.until("qisqa hujjat: faqat tepada", top+`?.offsetHeight > 0 && `+bottom+`?.offsetHeight === 0`)
	p.screenshot("short")

	// Qatorlar köpayib ekrandan oşdi - pastda ham çiqadi va işlaydi.
	add := byText("main button", `t("common.add_row")`)
	p.until("qator tugmasi", add)
	p.until("30 qator", `(() => { for (let i = 0; i < 30; i++) `+add+`.click(); return true; })()`)
	p.until("uzun hujjat: pastda ham", bottom+`.offsetHeight > 0`)
	p.until("oxiriga aylantirildi", `(scrollTo(0, 1e6), scrollY > 0)`)
	p.until("tepadagi qator körinib turadi", top+`.getBoundingClientRect().top >= 0 && `+top+`.getBoundingClientRect().bottom < innerHeight`)
	p.screenshot("long")

	// Oyna balandligi özgarsa ham qayta hisoblanadi.
	height(4000)
	p.until("katta oynada yana faqat tepada", bottom+`.offsetHeight === 0`)
	height(500)
	p.until("kiçik oynada pastda ham", bottom+`.offsetHeight > 0`)

	// Yaşirin turganda ham Ctrl+S işlaydi (issiq tugma pastki, asl qatorda).
	height(4000)
	p.until("yaşirildi", bottom+`.offsetHeight === 0`)
	p.until("Ctrl+S bosildi", `(() => { let hit = false; const b = document.querySelector('main [data-hotkey="save"]');
	  b.addEventListener("click", (e) => { hit = true; e.stopImmediatePropagation(); }, { capture: true, once: true });
	  document.dispatchEvent(new KeyboardEvent("keydown", { key: "s", ctrlKey: true, bubbles: true, cancelable: true })); return hit; })()`)
}
