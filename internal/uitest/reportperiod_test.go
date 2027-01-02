package uitest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// periodReports - davr parametrlari har xil nomlangan hisobotlar va manbali hisobot.
func periodReports(t *testing.T) *app {
	t.Helper()
	return startAppWith(t, func(dir string) {
		for name, src := range map[string]string{
			"by_dates": "kind: report\nname: ByDates\nquery: |\n  SELECT d.number AS n FROM Document.Receipt AS d WHERE d.date >= &DateFrom AND d.date < &DateTo\n" +
				"drill:\n  - {column: n, open: Report.ByFrom}\n",
			"by_from": "kind: report\nname: ByFrom\nquery: |\n  SELECT d.number AS n FROM Document.Receipt AS d WHERE d.date >= &From AND d.date < &To\n",
			"by_src":  "kind: report\nname: BySource\nsource: Register.Stock\ngroup_by: [item]\ntotals: [quantity]\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, "reports", name+".yaml"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func (p *page) timezone(zone string) {
	p.t.Helper()
	if err := p.b.call(context.Background(), p.session, "Emulation.setTimezoneOverride", map[string]any{"timezoneId": zone}, nil); err != nil {
		p.t.Fatal(err)
	}
}

const rangeInputs = `[...document.querySelectorAll("main .report-filter .filter-range input[type^=date]")]`

// Hisobot va nişonda davr har xil nomlansa ham (DateFrom/DateTo -> From/To) tanlangan davr ötadi (O226).
func TestUI_ReportDrillPeriodAlias(t *testing.T) {
	a := periodReports(t)
	r := a.seed()
	for _, d := range []string{"2026-01-15T10:00:00Z", "2026-01-16T10:00:00Z"} {
		a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner, "date": d},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "4000.00"}}}})
	}
	p := newPage(t, a.url)
	p.open("/#/report/ByDates")
	p.until("filtr", rangeInputs+`.length === 2`)
	p.do(`(() => { const [a, b] = ` + rangeInputs + `; a.value = "2026-01-15T00:00:00"; b.value = "2026-01-15"; for (const e of [a, b]) for (const x of ["input", "change"]) e.dispatchEvent(new Event(x, { bubbles: true })); })()`)
	p.click("körsatiş", byText("main button", `t("common.show")`))
	p.until("bitta qator", `document.querySelectorAll("main table.grid tbody tr").length === 1`)
	p.click("qator", `document.querySelector("main table.grid tbody tr")`)
	p.until("nişon hisoboti", `location.hash === "#/report/ByFrom" && `+rangeInputs+`.map((e) => e.value.slice(0, 10)).join() === "2026-01-15,2026-01-15"`)
	p.until("faqat öşa kun", `document.querySelectorAll("main table.grid tbody tr").length === 1`)
	// Jurnalga ham.
	got := p.str(`JSON.stringify(drillCall({ kind: "journal", name: "X", filter: {} }, { cells: {} }, { DateFrom: "2026-01-15T00:00:00Z", DateTo: "2026-01-16T00:00:00Z" }).range)`)
	if got != `{"start":"2026-01-15T00:00:00Z","end":"2026-01-16T00:00:00Z"}` {
		t.Errorf("jurnal davri: %s", got)
	}
	// Davr bölmagan qiymat (raqam) davr deb olinmaydi.
	if got := p.str(`String(drillCall({ kind: "journal", name: "X", filter: {} }, { cells: {} }, { Begin: "5", End: "7" }).range)`); got != "null" {
		t.Errorf("raqamlar davr bölib ketdi: %s", got)
	}
}

// Yozgi vaqtga yarim tunda ötadigan joyda (Gavana, 10-mart 2024: 00:00 yöq) «Bugun» bitta kun böladi.
func TestUI_ReportPresetWithoutMidnight(t *testing.T) {
	a := periodReports(t)
	p := newPage(t, a.url)
	p.timezone("America/Havana")
	p.open("/#/")
	p.until("sxema", `state.meta && document.querySelector("#nav a")`)
	p.do(`(() => { const R = Date; const at = new R(2024, 2, 9, 12).getTime(), shift = at - R.now();
	  window.Date = class extends R { constructor(...a) { if (a.length) super(...a); else super(R.now() + shift); } static now() { return R.now() + shift; } };
	  const real = window.fetch; window.sent = {}; window.fetch = (u, o) => { const m = /reports\/(\w+)\?/.exec(u); if (m) sent[m[1]] = Object.fromEntries(new URL(u, location.href).searchParams); return real(u, o); }; })()`)
	open := func(name string) {
		t.Helper()
		p.do(`location.hash = "#/report/` + name + `"`)
		p.until(name, `location.hash === "#/report/`+name+`" && document.querySelector("main .presets") && `+rangeInputs+`.length === 2`)
	}
	open("ByFrom")
	p.click("bugun", byText("main .presets button", `t("report.preset_day")`))
	p.until("sörov: bitta kun", `sent.ByFrom && sent.ByFrom.From === "2024-03-09T00:00:00Z" && sent.ByFrom.To === "2024-03-10T00:00:00Z"`)
	open("BySource")
	p.click("bugun", byText("main .presets button", `t("report.preset_day")`))
	p.until("manbali: bitta kun", `sent.BySource && sent.BySource.period__from === "2024-03-09T00:00:00Z" && sent.BySource.period__to === "2024-03-09T23:59:59Z"`)
	// Standart sana ham: 10-martning özida «bugun» - 00:00, 01:00 emas.
	if got := p.str(`(() => { const R = Date; window.Date = class extends R { constructor(...a) { if (a.length) super(...a); else super(2024, 2, 10, 12); } }; const v = builtinDate("Today"); window.Date = R; return v; })()`); got != "2024-03-10T00:00:00Z" {
		t.Errorf("Today: %s", got)
	}
}

// Teskari davr fonda eksportda ham «Körsatiş» dagi kabi rad etiladi: avval böş fayl navbatga tuşardi.
func TestUI_ReportExportReversedPeriod(t *testing.T) {
	a := periodReports(t)
	p := newPage(t, a.url)
	p.open("/#/report/ByFrom")
	p.until("filtr", rangeInputs+`.length === 2`)
	p.do(`(() => { const real = window.fetch; window.queued = 0; window.fetch = (u, o) => { if (String(u).includes("/export?")) queued++; return real(u, o); }; })()`)
	set := func(from, to string) {
		t.Helper()
		p.do(`(() => { const [a, b] = ` + rangeInputs + `; a.value = ` + js(from) + `; b.value = ` + js(to) + `; for (const e of [a, b]) for (const x of ["input", "change"]) e.dispatchEvent(new Event(x, { bubbles: true })); })()`)
		p.click("fonda", byText("main button", `t("export.background")`))
	}
	set("2026-01-15T00:00:00", "2026-01-10")
	p.until("rad etildi", `document.querySelector("main .alert.err")?.textContent.includes(t("report.period_reversed")) && queued === 0`)
	set("2026-01-10T00:00:00", "2026-01-15")
	p.toast("export.queued")
}
