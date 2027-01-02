package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// reportDatesApp - hamma örnatilgan sana parametri bor hisobot. Brauzer soatini clock() suradi.
func reportDatesApp(t *testing.T) (*app, *page) {
	t.Helper()
	const yaml = "kind: report\nname: DatesTest\nquery: |\n  SELECT d.number AS n FROM Document.Sale AS d\n" +
		"  WHERE d.date >= &From AND d.date < &To AND d.date <> &Today AND d.date <> &QuarterStart AND d.date <> &YearStart AND d.date <= &Now\n"
	a := startAppWith(t, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "reports", "dates_test.yaml"), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	p.open("/#/")
	p.until("sxema", `state.meta && document.querySelector("#nav a")`)
	p.do(`(() => { const R = Date; window.clockShift = 0;
	  window.Date = class extends R { constructor(...a) { if (a.length) super(...a); else super(R.now() + window.clockShift); } static now() { return R.now() + window.clockShift; } };
	  window.clock = (s) => { window.clockShift = new R(s).getTime() - R.now(); }; })()`)
	return a, p
}

func (p *page) clock(local string) { p.t.Helper(); p.do(`clock(` + js(local) + `)`) }

// reportDates - filtr maydonlari kun aniqligida, parametr nomi bilan.
func (p *page) reportDates(what string, want map[string]string) {
	p.t.Helper()
	for name, day := range want {
		p.until(fmt.Sprintf("%s: %s = %s", what, name, day), reportDate(name)+`.value.slice(0, 10) === `+js(day))
	}
}

func reportDate(name string) string {
	return fmt.Sprintf(`(() => { const f = metaOf("reports", "DatesTest").filters.find((x) => x.name === %s);
	  const all = [...document.querySelectorAll("main .report-filter input[type^=date]")], pair = ["From", "To"].indexOf(f.name);
	  if (pair >= 0) return document.querySelectorAll("main .report-filter .filter-range input[type^=date]")[pair];
	  const l = [...document.querySelectorAll("main .report-filter label")].find((e) => e.textContent.replace("*", "").trim() === lbl(f));
	  return all.find((e) => l && (l.contains(e) || l.nextElementSibling.contains(e))); })()`, js(name))
}

func (p *page) setDate(name, v string) {
	p.t.Helper()
	p.do(`(() => { const e = ` + reportDate(name) + `; e.value = ` + js(v) + `; for (const x of ["input", "change"]) e.dispatchEvent(new Event(x, { bubbles: true })); })()`)
}

// sentReport - oxirgi yuborilgan hisobot sörovidagi parametr kuni.
func (p *page) countReports() {
	p.t.Helper()
	p.do(`(() => { const real = window.fetch; window.repSent = []; window.fetch = (u, o) => { if (String(u).includes("/api/v1/reports/DatesTest?")) repSent.push(new URL(u, location.href).searchParams); return real(u, o); }; })()`)
}

// 6.5 № 2: «bugun», «oy boşi» va boşqa sana standartlari sahifa yuklangan emas, hisobot oçilgan (işga tuşgan) kundan olinadi.
func TestUI_ReportDatesFollowClock(t *testing.T) {
	_, p := reportDatesApp(t)
	// Brauzer hisobi server standartlari bilan bir xil röyxatda va bir xil qiymatda.
	if got := p.str(`metaOf("reports", "DatesTest").filters.filter((f) => !f.default || (f.name !== "Now" && builtinDate(f.name) !== f.default)).map((f) => f.name).join(" ")`); got != "" {
		t.Errorf("serverdan farqli sana parametrlari: %s", got)
	}
	p.countReports()
	p.clock("2027-03-31T23:59:30")
	p.do(`location.hash = "#/report/DatesTest"`)
	p.until("birinçi sörov", `repSent.length === 1`)
	p.reportDates("31-mart", map[string]string{"Now": "2027-03-31", "Today": "2027-03-31", "From": "2027-03-01", "To": "2027-03-31", "QuarterStart": "2027-01-01", "YearStart": "2027-01-01"})

	p.clock("2027-04-01T00:00:30") // yarim tun ötdi, sahifa oçiq turgan
	show := byText("main button", `t("common.show")`)
	p.click("körsatiş", show)
	p.until("ikkinçi sörov", `repSent.length === 2 && repSent[1].get("Today") === "2027-04-01T00:00:00Z" && repSent[1].get("From") === "2027-04-01T00:00:00Z"`)
	p.reportDates("1-aprel", map[string]string{"Now": "2027-04-01", "Today": "2027-04-01", "From": "2027-04-01", "To": "2027-04-30", "QuarterStart": "2027-04-01", "YearStart": "2027-01-01"})

	// Qölda qöyilgani özgarmaydi. Davrning bir tomoni özgarsa, ikkinçisi ham joyida qoladi - davr teskari bölib qolmasin.
	p.setDate("Today", "2027-01-15T00:00:00")
	p.setDate("To", "2027-04-20")
	p.clock("2027-05-02T10:00:00")
	p.click("körsatiş", show)
	p.until("uçinçi sörov", `repSent.length === 3`)
	p.reportDates("qölda", map[string]string{"Now": "2027-05-02", "Today": "2027-01-15", "From": "2027-04-01", "To": "2027-04-20"})

	// Sozlama saqlansa: avtomatik sana yozilmaydi, qölda qöyilgani (davr - ikki tomoni bilan) yoziladi.
	p.click("sozlaş", `[...document.querySelectorAll("main button")].find((b) => b.textContent.includes(t("report.setup")))`)
	p.click("saqlaş", byText("main button", `t("report.setup_save")`))
	p.toast("common.saved")
	var keys string
	p.until("saqlangan", `api("GET", "/api/v1/settings/user/report/DatesTest").then((s) => { window.savedKeys = Object.keys(s.filters).sort().join(" "); return true; })`)
	if keys = p.str(`savedKeys`); keys != "From To Today" {
		t.Errorf("saqlangan sanalar: %q", keys)
	}
}

// 6.5 № 3: 0.60.1 gaça saqlangan sozlamada «Now» şu paytda qotib qolgan - u taşlanadi. Yangi sozlamada qölda qöyilgani qoladi.
func TestUI_ReportSavedNowNotFrozen(t *testing.T) {
	a, p := reportDatesApp(t)
	today := time.Now().Format("2006-01-02")
	open := func() {
		t.Helper()
		p.do(`location.hash = "#/"`)
		p.until("boş sahifa", `!document.querySelector("main .report-filter")`)
		p.do(`location.hash = "#/report/DatesTest"`)
		p.until("hisobot", `!!document.querySelector("main .report-filter")`)
	}
	old := map[string]any{"hidden": []any{}, "order": []any{}, "filters": map[string]any{"Now": "2026-08-14T17:42:31Z", "Today": "2026-08-01T00:00:00Z"}}
	a.call("PUT", "/settings/user/report/DatesTest", old, nil)
	open()
	p.reportDates("eski sozlama", map[string]string{"Now": today, "Today": "2026-08-01"})

	// Eski nomlangan variant ham.
	a.call("PUT", "/settings/user/report/DatesTest", map[string]any{}, nil)
	a.call("PUT", "/settings/user/report_variants/DatesTest", map[string]any{"list": []any{map[string]any{"name": "Eski", "st": old}}}, nil)
	open()
	p.do(`(() => { const s = document.querySelector("main .variant-select"); s.value = "Eski"; s.dispatchEvent(new Event("change")); })()`)
	p.reportDates("eski variant", map[string]string{"Now": today, "Today": "2026-08-01"})

	// Hozirgi versiyada qölda qöyilib saqlangan payt - foydalanuvçi tanlovi.
	p.setDate("Now", "2026-09-10T12:30:15")
	p.click("sozlaş", `[...document.querySelectorAll("main button")].find((b) => b.textContent.includes(t("report.setup")))`)
	p.click("saqlaş", byText("main button", `t("report.setup_save")`))
	p.toast("common.saved")
	open()
	p.reportDates("saqlangan payt", map[string]string{"Now": "2026-09-10"})
}

// Davr tugmasi yoki qölda qöyilgan sana standartga teng bölsa ham - foydalanuvçi tanlovi: «Mart» varianti aprelda ham mart.
func TestUI_ReportChosenPeriodIsKept(t *testing.T) {
	a, p := reportDatesApp(t)
	p.clock("2027-03-15T10:00:00")
	open := func() {
		t.Helper()
		p.do(`location.hash = "#/"`)
		p.until("boş sahifa", `!document.querySelector("main .report-filter")`)
		p.do(`location.hash = "#/report/DatesTest"`)
		p.until("hisobot", `!!document.querySelector("main .report-filter")`)
	}
	save := func() {
		t.Helper()
		p.click("sozlaş", `[...document.querySelectorAll("main button")].find((b) => b.textContent.includes(t("report.setup")))`)
		p.click("saqlaş", byText("main button", `t("report.setup_save")`))
		p.toast("common.saved")
	}
	open()
	p.click("şu oy", byText("main .presets button", `t("report.preset_month")`))
	save()
	p.clock("2027-04-10T10:00:00")
	open()
	p.reportDates("tugma bilan tanlangan mart", map[string]string{"From": "2027-03-01", "To": "2027-03-31", "Today": "2027-04-10"})

	a.call("PUT", "/settings/user/report/DatesTest", map[string]any{}, nil)
	open()
	p.setDate("From", "2027-04-01T00:00:00") // standartning özi, lekin qölda yozilgan
	save()
	p.clock("2027-05-10T10:00:00")
	open()
	p.reportDates("qölda yozilgan aprel", map[string]string{"From": "2027-04-01", "To": "2027-04-30", "Today": "2027-05-10"})
}

// Davr oxiri - oxirgi kun, u hisobotga töliq kiradi; saqlangan eski çegara haqiqiy oxirgi kuni bilan körinadi (O140).
func TestUI_ReportLastDayIncluded(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		const yaml = "kind: report\nname: LastDay\nquery: |\n  SELECT d.number AS n FROM Document.Receipt AS d WHERE d.date >= &From AND d.date < &To\n"
		if err := os.WriteFile(filepath.Join(dir, "reports", "last_day.yaml"), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	for _, d := range []string{"2026-01-31T18:30:00Z", "2026-02-01T00:00:00Z"} {
		a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner, "date": d},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "4000.00"}}}})
	}
	a.call("PUT", "/settings/user/report/LastDay", map[string]any{"dates": 1, "filters": map[string]any{"From": "2026-01-01T00:00:00Z", "To": "2026-01-31T00:00:00Z"}}, nil)
	p := newPage(t, a.url)
	p.open("/#/report/LastDay")
	const last, rows = `document.querySelector("main .report-filter input[type=date]")`, `document.querySelectorAll("main table.grid tbody tr")`
	p.until("eski saqlangan çegara", last+`?.value === "2026-01-30"`)
	pick := func(day string) {
		t.Helper()
		p.do(`(() => { const e = ` + last + `; e.value = ` + js(day) + `; for (const x of ["input", "change"]) e.dispatchEvent(new Event(x, { bubbles: true })); })()`)
		p.click("körsatiş", byText("main button", `t("common.show")`))
	}
	pick("2026-01-31")
	p.until("31-yanvar kirdi, 1-fevral yöq", rows+`.length === 1`)
	p.screenshot("reportlastday")
	p.do(`(() => { const e = document.querySelector("main .report-filter input[type=datetime-local]"); e.value = "2026-01-31T00:00:00"; e.dispatchEvent(new Event("input", { bubbles: true })); })()`)
	pick("2026-01-31") // bitta kunlik davr teskari emas
	p.until("bir kunlik davr", rows+`.length === 1 && !document.querySelector("main .alert.err")`)
	pick("2026-01-30")
	p.until("teskari davr", `document.querySelector("main .alert.err")?.textContent.includes(t("report.period_reversed"))`)
}
