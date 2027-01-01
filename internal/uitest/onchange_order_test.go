package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// 0.68.0 dan keyingi Codex topilmalari (2027-01-01): çala sana tufayli kutayotgan on_change va röyxatning jonli yangilanişi.

// orderApp - ikki maydonida on_change bor hujjat: note qatorlarni almaştiradi, other esa note natijasini öqiydi.
func orderApp(t *testing.T) (*app, *page) {
	t.Helper()
	a := startAppWith(t, func(dir string) {
		text := "kind: document\nname: Visit\nheader:\n" +
			"  - {name: note, type: string, length: 50, optional: true}\n  - {name: other, type: string, length: 50, optional: true}\n  - {name: trail, type: string, length: 50, optional: true}\n" +
			"tabular_sections:\n  steps:\n    - {name: at, type: timestamp, optional: true}\n    - {name: title, type: string, length: 50, optional: true}\n    - {name: item, type: ref, ref: Catalog.Items, optional: true}\n" +
			"on_change:\n  note: |\n    set_header({trail: \"note\"})\n    clear_rows(\"steps\")\n    add_row(\"steps\", {title: \"x\"})\n    add_row(\"steps\", {title: \"y\"})\n" +
			"  other: |\n    set_header({trail: header.trail + \"+other\"})\n"
		if err := os.WriteFile(filepath.Join(dir, "documents", "visit.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	a.create("/catalogs/Items", map[string]any{"title": "Olma", "unit": unit, "price": "1.00"})
	p := newPage(t, a.url)
	p.open("/#/document/Visit/new")
	p.until("forma", `!!`+visit("note")+` && dirtyGuard?.snap instanceof Map`)
	if p.str(`!!`+cell(0, 0)) != "true" {
		p.click("qator qöşiş", byText("main button", `t("common.add_row")`))
	}
	return a, p
}

func visit(name string) string { return field("documents", "Visit", name) }

// deferNote - note ning natijasi qatordagi çala sana tufayli qöyilmay, kutib qoladi.
func (p *page) deferNote() {
	p.t.Helper()
	p.do(`(() => { const real = window.fetch; window.asked = []; window.fetch = (u, o) => { if (String(u).endsWith("/on-change")) asked.push(JSON.parse(o.body).field); return real(u, o); }; })()`)
	p.hold("/on-change")
	p.fill("izoh", visit("note"), "a")
	p.do(visit("note") + `.blur()`)
	p.until("birinçi javob", `gates.length === 1`)
	p.halfDate("qatordagi sana", cell(0, 0))
	p.do(`gates[0]()`)
	p.settle()
	p.do(`window.gates = { push: (go) => go() }`) // keyingi javoblar uşlanmaydi
}

// Kutayotgan işdan keyin özgargan maydon uni quvib ötmaydi: hisoblar foydalanuvçi kiritgan tartibda ketadi.
func TestUI_OnChangeDeferredKeepsOrder(t *testing.T) {
	_, p := orderApp(t)
	p.deferNote()
	p.fill("boşqa maydon", visit("other"), "b")
	p.tab()
	p.settle()
	if got := p.str(`asked.join()`); got != "note" {
		t.Errorf("sana çala ekan ketgan sörovlar: %s", got)
	}
	if p.str(`(() => { const e = `+cell(0, 0)+`; return !!e && e.validity.badInput; })()`) != "true" {
		t.Error("yozilayotgan sana yöqoldi")
	}
	p.do(`(() => { const e = ` + cell(0, 0) + `; e.focus(); e.value = ""; e.blur(); })()`)
	p.until("ikkala natija", visit("trail")+`.value.includes("+other")`)
	if got := p.str(`asked.join() + " " + ` + visit("trail") + `.value + " " + ` + cell(1, 1) + `?.value`); got != "note,note,other note+other y" {
		t.Errorf("tartib va natija: %s", got)
	}
}

// Saqlaş qatorlar qöyilişini kutayotganda sana tugallandi: kutib turgan hisob ham saqlaşdan oldin bajariladi.
func TestUI_OnChangeDeferredBeforeSave(t *testing.T) {
	a, p := orderApp(t)
	p.deferNote()
	p.do(`(() => { const real = window.fetch; window.lookups = []; window.fetch = async (u, o) => { const res = await real(u, o);
	  if (String(u).includes("/import-rows")) await new Promise((go) => lookups.push(go)); return res; }; })()`)
	p.do(`(() => { const dt = new DataTransfer(); dt.setData("text/plain", "title\titem\nz\tOlma\n");
	  ` + cell(0, 1) + `.dispatchEvent(new ClipboardEvent("paste", { clipboardData: dt, bubbles: true, cancelable: true })); })()`)
	p.until("qöyiş havolani qidirmoqda", `lookups.length > 0`)
	p.do(cmd("save") + `.click()`) // fokus sanada qoladi (Ctrl+S kabi)
	p.settle()
	p.do(`(() => { const e = ` + cell(0, 0) + `; e.value = ""; const all = lookups; window.lookups = { push: (go) => go() }; all.forEach((go) => go()); })()`)
	p.toast("common.saved")
	var docs []struct {
		Trail string `json:"trail"`
	}
	a.call("GET", "/documents/Visit", nil, &docs)
	if len(docs) != 1 || docs[0].Trail != "note" {
		t.Errorf("hisob saqlaşdan oldin bajarilmadi: %+v", docs)
	}
}

// Röyxat uçun rejalangan jonli yangilaş boşqa sahifaga ötilgaç uni qayta çizmaydi (kassada yiğilgan çek yöqolardi).
func TestUI_LiveRefreshStaysOnItsPage(t *testing.T) {
	_, p := orderApp(t)
	p.do(`dirtyGuard = null`)
	p.open("/#/document/Visit")
	p.until("röyxat", `!!document.querySelector("main .doc-list")`)
	later := func(what, leave string) {
		t.Helper()
		p.do(leave)
		p.until(what+": boşqa sahifa", `!!document.querySelector("main .list-main") && !document.querySelector("main .doc-list") && document.querySelector("#nav a.active")?.dataset.key === "catalog/Items"`)
		p.do(`$main.firstElementChild.dataset.old = "1"; new Promise((r) => setTimeout(r, 900))`)
		if p.str(`$main.firstElementChild.dataset.old`) != "1" {
			t.Errorf("%s: boşqa sahifa qayta çizildi", what)
		}
	}
	later("rejalangan", `liveScheduleRefresh(); location.hash = "#/catalog/Items"`)
	// Sahifa almaşdi, hodisa esa hali yetib kelmadi: bekor qiliş ulgurmasa ham manzil tekşiriladi.
	p.do(`location.hash = "#/document/Visit"`)
	p.until("röyxat", `!!document.querySelector("main .doc-list")`)
	later("keçikkan", `liveScheduleRefresh(); const timer = live.refreshTimer; live.refreshTimer = 0; location.hash = "#/catalog/Items"`)
}

// Jonli yangilaş qöyilmay qolsa (foydalanuvçi sana yozyapti) guruhlab ötkaziş xabarlari ekrandagi röyxatda qoladi.
func TestUI_GroupMessagesSurviveHeldRefresh(t *testing.T) {
	a, p := orderApp(t)
	id := a.create("/documents/Visit", map[string]any{"header": map[string]any{"date": "2026-03-01T10:00:00Z", "note": "a"}})
	p.do(`dirtyGuard = null`)
	p.open("/#/document/Visit")
	from := `document.querySelector("main .doc-filter input[type=date]")`
	p.until("filtr", `!!`+from)
	p.do(`state.groupResult = { key: "document/Visit", action: "post", sel: new Set(), node: null,
	  res: { ok: 0, skipped: 0, cancelled: 0, marked: [], past: [], failed: [{ r: { id: ` + js(id) + `, date: "2026-03-01T10:00:00Z" }, err: new Error("x") }] } }; render()`)
	p.until("xabarlar", `!!document.querySelector("main #group-result")`)
	p.do(`document.activeElement.blur()`)
	p.hold("/documents/Visit")
	p.do(`liveScheduleRefresh()`)
	p.until("yangilaş sörovi", `gates.length > 0`)
	p.halfDate("filtr sanasi", from)
	p.do(`document.activeElement.blur()`)
	p.do(`(() => { const all = gates; window.gates = { push: (go) => go() }; all.forEach((go) => go()); })()`)
	p.settle()
	if p.str(`String(!!document.querySelector("main #group-result"))`) != "true" {
		t.Error("qöyilmagan yangilaş xabarlarni olib ketdi")
	}
	p.do(from + `.dataset.old = "1"; ` + from + `.value = ""`)
	p.until("yangilandi, xabarlar joyida", `!!`+from+` && !`+from+`.dataset.old && !!document.querySelector("main #group-result")`)
}
