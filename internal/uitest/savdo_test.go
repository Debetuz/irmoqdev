package uitest

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Savdo namunasida haqiqiy brauzerda topilgan nuqsonlar (0.60.2). Har test foydalanuvçi qilgan qadamlarni takrorlaydi.

type savdoRefs struct{ item, item2, customer, supplier, warehouse string }

func startSavdo(t *testing.T) *app {
	t.Helper()
	return startSavdoFrom(t, "../../packages")
}

// startSavdoFrom - paketlari şu papkadan (masalan testga moslangan nusxa).
func startSavdoFrom(t *testing.T, packages string) *app {
	t.Helper()
	dir, err := filepath.Abs(packages)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("IRMOQ_PACKAGES", dir) // sxema nusxasi repodan taşqarida: kassa paketi shu papkadan
	return startAppFrom(t, "../../configs/savdo", nil)
}

// savdoApp - Savdo sxemasi: asosiy taşkilot, narx turi va ombor belgilangan, ikki tovarning narxi va qoldig'i bor.
func savdoApp(t *testing.T) (*app, savdoRefs) {
	t.Helper()
	a := startSavdo(t)
	return a, savdoSeed(a)
}

func savdoSeed(a *app) savdoRefs {
	a.t.Helper()
	org := a.create("/catalogs/Organizations", map[string]any{"title": "Asosiy taşkilot"})
	pt := a.create("/catalogs/PriceTypes", map[string]any{"title": "Çakana"})
	r := savdoRefs{warehouse: a.create("/catalogs/Warehouses", map[string]any{"title": "Ombor-1"})}
	a.call("PUT", "/constants", map[string]any{"values": map[string]any{"main_organization": org, "main_price_type": pt, "main_warehouse": r.warehouse}, "version": 0}, nil)
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	r.item = a.create("/catalogs/Items", map[string]any{"title": "Olma", "sku": "OL", "unit": unit})
	r.item2 = a.create("/catalogs/Items", map[string]any{"title": "Nok", "sku": "NK", "unit": unit})
	r.customer = a.create("/catalogs/Counterparties", map[string]any{"title": "Xaridor MCHJ", "tin": "100000001"})
	r.supplier = a.create("/catalogs/Counterparties", map[string]any{"title": "Yetkazuvçi MCHJ", "tin": "100000002"})
	a.posted("PriceSetup", map[string]any{"date": "2026-01-01T08:00:00Z"}, []any{map[string]any{"item": r.item, "price": "25000.00"}, map[string]any{"item": r.item2, "price": "7000.00"}})
	a.posted("TaxRegimeSetup", map[string]any{"date": "2026-01-01T00:00:00Z", "regime": "turnover"}, nil)
	a.posted("Purchase", map[string]any{"supplier": r.supplier, "warehouse": r.warehouse, "date": "2026-01-02T09:00:00Z"}, []any{
		map[string]any{"item": r.item, "quantity": "100", "price": "20000.00", "amount": "2000000.00"},
		map[string]any{"item": r.item2, "quantity": "100", "price": "5000.00", "amount": "500000.00"}})
	return r
}

// savdoPage - dastur belgisini (app.yaml icon) `irmoq run` beradi, test serverida u yöq.
func savdoPage(t *testing.T, a *app) *page {
	t.Helper()
	p := newPage(t, a.url)
	p.expectError("/api/v1/app/icon")
	return p
}

// posted - ötkazilgan hujjat.
func (a *app) posted(doc string, header map[string]any, rows []any) string {
	a.t.Helper()
	body := map[string]any{"header": header}
	if rows != nil {
		body["sections"] = map[string]any{"rows": rows}
	}
	id := a.create("/documents/"+doc, body)
	a.call("POST", "/documents/"+doc+"/"+id+"/post", map[string]any{}, nil)
	return id
}

// secCell - tabel qismi katagi maydon nomi böyiça.
func secCell(doc string, row int, name string) string {
	return fmt.Sprintf(`(() => { const k = metaOf("documents", %s).sections[0].fields.findIndex((f) => f.name === %s);
	  return document.querySelectorAll("main .grid.edit tbody tr")[%d]?.children[k + 1]?.querySelector("input:not([type=hidden])"); })()`, js(doc), js(name), row)
}

// num - katakdagi son: ajratgiçlarsiz, ortiqça nolsiz.
func num(el string) string { return `decNorm(normNum(` + el + `.value))` }

// typed - klaviatura kabi harfma-harf yozadi: fill'dan farqli eski matnni özi belgilamaydi.
func (p *page) typed(text string) {
	p.t.Helper()
	for _, c := range text {
		ctx, cancel := context.WithTimeout(context.Background(), waitFor)
		err := p.b.call(ctx, p.session, "Input.insertText", map[string]any{"text": string(c)}, nil)
		cancel()
		if err != nil {
			p.t.Fatal(err)
		}
	}
}

// key - bosilgan klaviş; mods - Input.dispatchKeyEvent bayroqlari (1 Alt, 2 Ctrl, 8 Shift).
func (p *page) key(key string, code int, mods ...int) {
	p.t.Helper()
	mod := 0
	for _, m := range mods {
		mod |= m
	}
	for _, kind := range []string{"rawKeyDown", "keyUp"} {
		ctx, cancel := context.WithTimeout(context.Background(), waitFor)
		err := p.b.call(ctx, p.session, "Input.dispatchKeyEvent", map[string]any{"type": kind, "key": key, "code": key, "windowsVirtualKeyCode": code, "modifiers": mod}, nil)
		cancel()
		if err != nil {
			p.t.Fatal(err)
		}
	}
}

func (p *page) tab() { p.t.Helper(); p.key("Tab", 9) }

func (p *page) do(expr string) {
	p.t.Helper()
	if err := p.eval(expr, nil); err != nil {
		p.t.Fatal(err)
	}
}

// slowOnChange - on_change javobini keçiktiradi (sekin tarmoq) va yuborilgan sörovlarni sanaydi. Sanoq nolga tuşirilgandan
// (ocSent = []) keyin kelgan eski javob sanalmaydi, aks holda ocDone ocSent.length dan oşib ketardi.
func (p *page) slowOnChange(ms int) {
	p.t.Helper()
	p.do(fmt.Sprintf(`(() => { const real = window.fetch; window.ocSent = []; window.ocDone = 0;
	  window.fetch = async (u, o) => { if (!String(u).includes("/on-change")) return real(u, o);
	    const sent = ocSent; sent.push(JSON.parse(o.body)); await new Promise((r) => setTimeout(r, %d)); const res = await real(u, o); setTimeout(() => { if (sent === ocSent) ocDone++; }, 50); return res; }; })()`, ms))
}

// newSale - yangi sotuv formasi, xaridor tanlangan.
func (p *page) newSale() {
	p.t.Helper()
	p.open("/#/document/Sale/new")
	p.until("sotuv formasi", secCell("Sale", 0, "item"))
}

// D-F2: son katagiga kirilganda (Tab, siçqonça, Enter) eski qiymat belgilanadi - yozilgani uning örniga tuşadi.
func TestUI_NumberCellReplacesOnEntry(t *testing.T) {
	a, _ := savdoApp(t)
	p := savdoPage(t, a)
	p.newSale()
	item, qty, price, amount := secCell("Sale", 0, "item"), secCell("Sale", 0, "quantity"), secCell("Sale", 0, "price"), secCell("Sale", 0, "amount")
	p.pickRef("tovar", item, "Olma")
	p.until("narx keldi", num(price)+` === "25000"`)

	p.click("narx", price)
	p.typed("30000")
	if got := p.str(num(price)); got != "30000" {
		t.Errorf("siçqonça bilan kirib yozilgan narx: %s, kutilgan 30000", got)
	}
	// Fokusdagi katakka ikkinçi bosiş belgilamaydi: kursor qöyiladi, sonning bir qismini tuzatiş mumkin.
	p.until("ikki bosiş oralig'i ötdi", `new Promise((r) => setTimeout(() => r(true), 700))`)
	p.click("narx ikkinçi marta", price)
	if got := p.str(`(() => { const e = document.activeElement; return e.selectionEnd - e.selectionStart; })()`); got != "0" {
		t.Errorf("ikkinçi bosişda %s belgi belgilangan, kutilgan 0", got)
	}

	p.click("miqdor", qty)
	p.typed("4")
	p.tab()
	p.until("miqdordan çiqildi", `document.activeElement !== `+qty)
	p.until("summa", num(amount)+` === "120000"`)
	p.do(item + `.focus()`)
	p.do(`document.activeElement.blur()`)
	p.do(`(() => { const e = ` + item + `.closest("td").querySelector(".ref-open"); e.focus(); })()`)
	p.tab()
	p.until("Tab bilan miqdorga", `document.activeElement === `+qty)
	p.typed("5")
	if got := p.str(num(qty)); got != "5" {
		t.Errorf("Tab bilan kirib yozilgan miqdor: %s, kutilgan 5", got)
	}
	p.key("Enter", 13)
	p.until("Enter bilan narxga", `document.activeElement === `+price)
	p.typed("2500")
	if got := p.str(num(price)); got != "2500" {
		t.Errorf("Enter bilan kirib yozilgan narx: %s, kutilgan 2500", got)
	}
	// Oyna almaştirib qaytilganda yarim yozilgan son belgilanmaydi (davomi uning örniga tuşardi).
	p.do(`document.activeElement.dispatchEvent(new FocusEvent("blur")); document.activeElement.dispatchEvent(new FocusEvent("focus"))`)
	p.typed("0")
	if got := p.str(num(price)); got != "25000" {
		t.Errorf("oynaga qaytib davom ettirilgan narx: %s, kutilgan 25000", got)
	}
}

// D-F3: "Hozir" parametri hisobot oçilganda va har "Körsatiş"da yangilanadi, sahifa yuklangan payt emas.
func TestUI_ReportNowIsFresh(t *testing.T) {
	a, r := savdoApp(t)
	p := savdoPage(t, a)
	p.open("/#/")
	p.until("sahifa", `state.meta && document.querySelector("#nav a")`)
	loaded := time.Now()
	time.Sleep(1200 * time.Millisecond)
	sale := func(qty, amount string) {
		t.Helper()
		a.posted("Sale", map[string]any{"customer": r.customer, "warehouse": r.warehouse, "date": time.Now().Format("2006-01-02T15:04:05") + "Z"},
			[]any{map[string]any{"item": r.item, "quantity": qty, "price": "25000.00", "amount": amount}})
		time.Sleep(1200 * time.Millisecond)
	}
	sale("2", "50000.00")
	p.do(`location.hash = "#/report/Debts"`)
	moment := `document.querySelector("main input[type=datetime-local]")`
	p.until("hisobot", moment+` && document.querySelector("main .card.flush table, main .card.flush .empty")`)
	if got := p.str(moment + ".value"); got <= loaded.Format("2006-01-02T15:04:05") {
		t.Errorf("hisobot oçilgandagi payt %s - sahifa yuklangan vaqt (%s)", got, loaded.Format("15:04:05"))
	}
	row := func(sum string) string {
		return fmt.Sprintf(`[...document.querySelectorAll("main .card.flush td")].some((e) => decNorm(normNum(e.textContent)) === %s)`, js(sum))
	}
	p.until("sotuv qarzi körinadi", row("50000"))

	sale("1", "25000.00")
	show := byText("main button", `t("common.show")`)
	p.click("körsatiş", show)
	p.until("ikkinçi sotuv ham", row("75000"))

	// Qölda qöyilgan payt saqlanadi.
	p.do(`(() => { const e = ` + moment + `; e.value = "2026-01-01T00:00:00"; e.dispatchEvent(new Event("input", { bubbles: true })); e.dispatchEvent(new Event("change", { bubbles: true })); })()`)
	p.click("körsatiş", show)
	p.until("eski sanada qarz yöq", `!`+row("75000"))
	if got := p.str(moment + ".value"); got != "2026-01-01T00:00:00" && got != "2026-01-01T00:00" {
		t.Errorf("qölda qöyilgan payt özgardi: %s", got)
	}
}

// D-F1: öçiq opsiya yaşirgan maʼlumotnomaga havola qiladigan konstanta butun sahifani yiqitmaydi.
func TestUI_ConstantsWithHiddenTarget(t *testing.T) {
	a := startSavdo(t)
	p := savdoPage(t, a)
	p.open("/#/constants")
	labels := `[...document.querySelectorAll("main .form-grid label")].map((e) => e.textContent.replace("*", "").trim())`
	p.until("sahifa oçildi", `document.querySelector("main .form-grid label") || document.querySelector("main .alert.err")`)
	if got := p.str(`document.querySelector("main .alert.err")?.textContent || ""`); got != "" {
		t.Fatalf("sahifa örniga xato: %s", got)
	}
	var meta struct {
		Constants []struct{ Name string }
	}
	a.call("GET", "/metadata", nil, &meta)
	names := fmt.Sprint(meta.Constants)
	if strings.Contains(names, "price_type}") {
		t.Errorf("server yaşirin maʼlumotnomaga havola konstantalarini yubordi: %s", names)
	}
	input := `document.querySelector("main .form-grid input[type=text]:not(.ref-text)")`
	p.fill("taşkilot nomi", input, "Savdo MChJ")
	p.click("saqlaş", byText("main button", `t("common.save")`))
	p.toast("common.saved")
	var c struct {
		Values  map[string]any
		Version int64
	}
	a.call("GET", "/constants", nil, &c)
	if c.Values["company_name"] != "Savdo MChJ" {
		t.Errorf("saqlangan qiymat: %v", c.Values["company_name"])
	}

	// Opsiya yoqilgaç ikkala konstanta çiqadi.
	a.call("PUT", "/constants", map[string]any{"values": map[string]any{"use_price_types": true}, "version": c.Version}, nil)
	p.open("/#/constants")
	p.until("narx turi konstantalari", `(() => { const all = `+labels+`; const need = state.meta.constants.filter((f) => f.ref_name === "PriceTypes").map(lbl); return need.length === 2 && need.every((n) => all.includes(n)); })()`)

	// Server konstantani yuborsa-yu, obyekt baribir yöq bölsa (masalan ruxsat yöq), faqat şu maydon tuşib qoladi.
	p.do(`(() => { state.meta.catalogs = state.meta.catalogs.filter((c) => c.name !== "PriceTypes"); render(); })()`)
	p.until("qolganlari körinadi", `(() => { const all = `+labels+`; return all.includes(lbl(state.meta.constants.find((f) => f.name === "main_warehouse"))) && !all.includes(lbl(state.meta.constants.find((f) => f.name === "main_price_type"))); })()`)
}

// D-F7: keçikkan on_change javobi foydalanuvçi yozayotgan qiymatni bosmaydi, summa oxirgi qiymatlardan çiqadi.
func TestUI_LateOnChange(t *testing.T) {
	a, _ := savdoApp(t)
	p := savdoPage(t, a)
	p.newSale()
	p.slowOnChange(600)
	item, qty, price, amount := secCell("Sale", 0, "item"), secCell("Sale", 0, "quantity"), secCell("Sale", 0, "price"), secCell("Sale", 0, "amount")
	p.pickRef("tovar", item, "Olma")
	p.click("narx", price)
	p.typed("199")
	p.until("javob keldi", `ocDone === 1`)
	p.typed("99")
	if got := p.str(num(price)); got != "19999" {
		t.Errorf("yozilayotgan narx: %s, kutilgan 19999", got)
	}
	p.click("miqdor", qty)
	p.typed("3")
	p.tab()
	p.until("summa oxirgi narx va miqdordan", num(amount)+` === "59997" && `+num(price)+` === "19999"`)

	// Javob kelmasdan tovar almaştirildi: eski tovar narxi yangisini bosmaydi.
	p.do(`ocSent = []; ocDone = 0`)
	p.pickRef("tovar", item, "Nok")
	p.pickRef("tovar", item, "Olma")
	p.until("yangi tovar narxi", num(price)+` === "25000" && `+num(amount)+` === "75000"`)
	p.until("barça javoblar keldi", `ocDone === ocSent.length`)
	if got := p.str(num(price)); got != "25000" {
		t.Errorf("oxirgi narx: %s, kutilgan 25000", got)
	}

	// Fokusdagi, lekin tegilmagan katak: javob qöyiladi va yozilgani uning örniga tuşadi.
	p.do(`ocSent = []; ocDone = 0`)
	p.pickRef("tovar", item, "Nok")
	p.click("narx", price)
	p.until("javob fokusdagi katakda", `document.activeElement === `+price+` && `+num(price)+` === "7000"`)
	p.typed("8000")
	if got := p.str(num(price)); got != "8000" {
		t.Errorf("javobdan keyin yozilgan narx: %s, kutilgan 8000", got)
	}
}

// D-L12: skript hisoblagan son fokusdagi katakda ham tilning kasr belgisi bilan körinadi, xom "7000.00" emas.
func TestUI_ScriptNumberInFocusedCell(t *testing.T) {
	a, _ := savdoApp(t)
	p := savdoPage(t, a)
	p.newSale()
	p.slowOnChange(500)
	price := secCell("Sale", 0, "price")
	p.pickRef("tovar", secCell("Sale", 0, "item"), "Nok")
	p.click("narx", price)
	p.until("javob fokusdagi katakda", `document.activeElement === `+price+` && `+num(price)+` === "7000"`)
	if got, want := p.str(price+`.value`), p.str(`"7000" + numFmt().decimal + "00"`); got != want { // D-L12: xom "7000.00" emas
		t.Errorf("fokusdagi katakda skript qiymati %q, kutilgan %q", got, want)
	}
}

// D-F7: javob butun jadvalni almaştirsa ham (narx turi özgardi) foydalanuvçi yozayotgan katak va fokus saqlanadi;
// kutiş paytida qator öçirilgan bölsa natija qolgan qatorlar uçun qayta olinadi.
func TestUI_LateRowsOnChange(t *testing.T) {
	a, _ := savdoApp(t)
	var c struct {
		Values  map[string]any
		Version int64
	}
	a.call("GET", "/constants", nil, &c)
	a.call("PUT", "/constants", map[string]any{"values": map[string]any{"use_price_types": true}, "version": c.Version}, nil)
	opt := a.create("/catalogs/PriceTypes", map[string]any{"title": "Ulgurji", "base": c.Values["main_price_type"], "percent": "-10"})
	a.create("/catalogs/Counterparties", map[string]any{"title": "Ulgurjiçi", "tin": "100000003", "price_type": opt})
	p := savdoPage(t, a)
	p.newSale()
	qty, price, amount := secCell("Sale", 0, "quantity"), secCell("Sale", 0, "price"), secCell("Sale", 0, "amount")
	customer := field("documents", "Sale", "customer")
	p.pickRef("tovar", secCell("Sale", 0, "item"), "Olma")
	p.until("narx", num(price)+` === "25000"`)
	p.fill("miqdor", qty, "1")
	p.tab()
	p.until("summa", num(amount)+` === "25000"`)
	p.slowOnChange(700)
	p.pickRef("xaridor", customer, "Ulgurjiçi")
	p.click("miqdor", qty)
	p.typed("7")
	p.until("ulgurji narx", num(price)+` === "22500"`)
	if got := p.str(num(qty) + ` + " " + (document.activeElement === ` + qty + `)`); got != "7 true" {
		t.Errorf("yozilayotgan miqdor va fokus: %s, kutilgan 7 true", got)
	}
	p.typed("0")
	p.tab()
	p.until("summa yangi miqdordan", num(amount)+` === "1575000"`)

	p.do(`document.activeElement.blur()`)
	p.until("navbat boş", `ocDone === ocSent.length`)
	p.click("yangi qator", byText("main button", `t("common.add_row")`))
	p.pickRef("ikkinçi tovar", secCell("Sale", 1, "item"), "Nok")
	p.until("ikkinçi narx", num(secCell("Sale", 1, "price"))+` === "6300"`)
	p.fill("ikkinçi miqdor", secCell("Sale", 1, "quantity"), "1")
	p.tab()
	p.until("ikkinçi summa", num(secCell("Sale", 1, "amount"))+` === "6300"`)
	p.pickRef("xaridor", customer, "Xaridor MCHJ")
	p.click("ikkinçi qatorni öçiriş", `document.querySelectorAll("main .grid.edit tbody tr")[1]?.querySelector("td:last-child .icon-btn")`)
	p.until("çakana narx qaytdi", num(price)+` === "25000" && `+num(amount)+` === "1750000"`)
	if got := p.str(`document.querySelectorAll("main .grid.edit tbody tr").length`); got != "1" {
		t.Errorf("qatorlar soni %s, kutilgan 1 (öçirilgan qator qaytib keldi)", got)
	}
}

// D-F6: Подбор va Ctrl+V bilan qöşilgan qatorlarda ham on_change işlaydi.
func TestUI_PickAndPasteRunOnChange(t *testing.T) {
	a, r := savdoApp(t)
	p := savdoPage(t, a)
	p.newSale()
	p.pickRef("xaridor", field("documents", "Sale", "customer"), "Xaridor MCHJ")
	p.click("podbor", byText("main button", `t("pick.button")`))
	for title, qty := range map[string]string{"Olma": "3", "Nok": "2"} {
		p.fill("podbor miqdori "+title, fmt.Sprintf(`[...document.querySelectorAll(".overlay tbody tr")].find((e) => e.children[0].textContent === %s)?.querySelector("input")`, js(title)), qty)
	}
	p.click("ötkaziş", byText(".overlay button", `t("pick.transfer")`))
	filled := func(row int, price, amount string) string {
		return num(secCell("Sale", row, "price")) + ` === ` + js(price) + ` && ` + num(secCell("Sale", row, "amount")) + ` === ` + js(amount)
	}
	rowOf := func(title string) int {
		t.Helper()
		var n int
		if err := p.eval(fmt.Sprintf(`[...document.querySelectorAll("main .grid.edit tbody tr")].findIndex((e) => e.querySelector(".ref-text")?.value === %s)`, js(title)), &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	p.until("podbor qatorlari", `document.querySelectorAll("main .grid.edit tbody tr").length === 2 && [...document.querySelectorAll("main .grid.edit tbody .ref-text")].every((e) => e.value)`)
	p.until("Olma narxi va summasi", filled(rowOf("Olma"), "25000", "75000"))
	p.until("Nok narxi va summasi", filled(rowOf("Nok"), "7000", "14000"))

	// Qöyiş: tovar, miqdor, narx - narx qöyilganiça qoladi, summa hisoblanadi; narxi yöq qatorda narx röyxatdan.
	head := fmt.Sprintf(`["item", "quantity", "price"].map((n) => lbl(metaOf("documents", "Sale").sections[0].fields.find((f) => f.name === n))).join("\t")`)
	p.do(`(() => { const dt = new DataTransfer(); dt.setData("text/plain", ` + head + ` + "\nOlma\t2\t26000\nNok\t4\t\n");
	  ` + secCell("Sale", 0, "quantity") + `.dispatchEvent(new ClipboardEvent("paste", { clipboardData: dt, bubbles: true, cancelable: true })); })()`)
	p.until("qöyilgan qatorlar", `document.querySelectorAll("main .grid.edit tbody tr").length === 4`)
	p.until("qöyilgan narx saqlandi", filled(2, "26000", "52000"))
	p.until("böş narx töldirildi", filled(3, "7000", "28000"))

	// Darhol ötkazilsa ham summalar hisoblangan bölişi kerak.
	p.slowOnChange(300)
	p.do(`(() => { const dt = new DataTransfer(); dt.setData("text/plain", ` + head + ` + "\nOlma\t1\t\n");
	  ` + secCell("Sale", 0, "quantity") + `.dispatchEvent(new ClipboardEvent("paste", { clipboardData: dt, bubbles: true, cancelable: true })); })()`)
	p.until("beşinçi qator", `document.querySelectorAll("main .grid.edit tbody tr").length === 5`)
	p.click("ötkaziş", cmd("post"))
	p.toast("doc.posted_toast")
	var list []map[string]any
	a.call("GET", "/registers/Settlements?counterparty="+r.customer, nil, &list)
	if len(list) == 0 || !strings.HasPrefix(fmt.Sprint(list[0]["amount"]), "194000") {
		t.Errorf("qarz harakati: %v, kutilgan 194000", list)
	}
}

// D-F11: sana böş va ketma-ketlik buzilmagan - aniq matn va belgilangan maydon, sörov yuborilmaydi.
func TestUI_RepostNeedsDate(t *testing.T) {
	a, _ := savdoApp(t)
	p := savdoPage(t, a)
	for _, lang := range []string{"ru", "uz-Cyrl", "uz-Latn", "en"} {
		p.open("/#/")
		p.do(fmt.Sprintf(`localStorage.setItem("irmoq_lang", %s)`, js(lang)))
		p.open("/#/repost")
		p.until(lang, `i18n.lang === `+js(lang)+` && document.getElementById("repost-status")?.textContent === t("repost.ok")`)
		p.click("qayta ötkaziş", byText("main button", `t("repost.run")`))
		p.until("aniq xabar", `document.querySelector("main .alert.err")?.textContent === t("repost.need_from") && t("repost.need_from") !== "repost.need_from"`)
		p.until("sana maydoni belgilandi", `document.activeElement.matches("main input[type=datetime-local][aria-invalid=true]")`)
	}
}

// D-F10: buyurtmada tegilmagan "Rezerv" ustuni ötkazişga töskinlik qilmaydi (0 bilan bir xil).
func TestUI_OrderWithoutReserve(t *testing.T) {
	a, r := savdoApp(t)
	p := savdoPage(t, a)
	p.open("/#/document/CustomerOrder/new")
	p.pickRef("xaridor", field("documents", "CustomerOrder", "customer"), "Xaridor MCHJ")
	p.pickRef("tovar", secCell("CustomerOrder", 0, "item"), "Olma")
	p.until("narx keldi", num(secCell("CustomerOrder", 0, "price"))+` === "25000"`)
	p.fill("miqdor", secCell("CustomerOrder", 0, "quantity"), "3")
	p.tab()
	p.until("summa", num(secCell("CustomerOrder", 0, "amount"))+` === "75000"`)
	p.click("ötkaziş", cmd("post"))
	p.toast("doc.posted_toast")
	var res, ship []map[string]any
	a.call("GET", "/registers/Reserves?item="+r.item, nil, &res)
	a.call("GET", "/registers/OrdersToShip?item="+r.item, nil, &ship)
	if len(res) != 0 || len(ship) != 1 {
		t.Errorf("rezerv harakatlari %d (kutilgan 0), jönatiladigan %d (kutilgan 1)", len(res), len(ship))
	}
}

// D-F15: telefon kengligida yuqori panel ekrandan çiqmaydi, boşqaruvlar qöl yetadigan joyda.
func TestUI_TopbarOnPhone(t *testing.T) {
	a := startSavdo(t)
	token := a.users([][2]string{{"boss", "admin"}})["boss"]
	p := savdoPage(t, a)
	p.expectError("401")
	p.open("/")
	p.do(fmt.Sprintf(`localStorage.setItem("irmoq_token", %s)`, js(token)))
	size := func(w, h int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), waitFor)
		defer cancel()
		if err := p.b.call(ctx, p.session, "Emulation.setDeviceMetricsOverride", map[string]any{"width": w, "height": h, "deviceScaleFactor": 1, "mobile": false}, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range []int{360, 390, 768, 1024, 1366} {
		size(w, 844)
		for _, lang := range []string{"ru", "uz-Cyrl", "uz-Latn", "en"} {
			p.do(fmt.Sprintf(`localStorage.setItem("irmoq_lang", %s)`, js(lang)))
			p.open("/#/document/Sale")
			p.until("sahifa", `i18n.lang === `+js(lang)+` && document.querySelector("main h1") && !document.getElementById("sys-wrap").hidden && document.querySelector("#ptabs .ptab")`)
			fits := func(what string) {
				t.Helper()
				if got := p.str(`document.documentElement.scrollWidth - innerWidth`); got != "0" && !strings.HasPrefix(got, "-") {
					t.Errorf("%d px, %s: sahifa %s px kengroq", w, what, got)
				}
				out := p.str(`[...document.querySelectorAll(".topbar *")].filter((e) => { const r = e.getBoundingClientRect(); return r.width && (r.right > innerWidth + 1 || r.left < -1) && !e.closest("#ptabs") && !e.closest("svg"); }).map((e) => e.id || e.className).join(", ")`)
				if out != "" {
					t.Errorf("%d px, %s: ekrandan çiqqan: %s", w, what, out)
				}
				// Panel siğgani yetmaydi: nom keng bölsa yorliqlarga joy qolmay, "Главная" bosilmay qolar edi (GitHub, 768 px).
				if got := p.str(`(() => { const e = document.getElementById("home-tab"), r = e.getBoundingClientRect(); return r.width > 20 && e.contains(document.elementFromPoint(r.right - 4, r.top + r.height / 2)); })()`); got != "true" {
					t.Errorf("%d px, %s: \"Главная\" yorliği yopilib qolgan", w, what)
				}
			}
			fits(lang)
			// Uzun dastur nomi va kengroq şrift ham panelni ekrandan çiqarmaydi: GitHub'dagi Linux Chrome'da şrift
			// kengroq bölgani uçun 768 px da "Система" tugmasi 4 px çiqib ketgan edi (0.60.2), Windows'da esa sezilmagan.
			p.do(`(() => { const s = document.createElement("span"); s.id = "long-brand"; s.textContent = " Juda uzun dastur nomi, 2-filial"; document.getElementById("brand").append(s); })()`)
			fits(lang + ", uzun nom")
			p.do(`document.getElementById("long-brand").remove(); document.body.style.letterSpacing = "0.7px"`)
			fits(lang + ", keng şrift")
			p.do(`document.body.style.letterSpacing = ""`)
		}
		p.screenshot(fmt.Sprint(w))
		for _, id := range []string{"search-btn", "sys-btn", "home-tab"} {
			p.until(fmt.Sprintf("%d px: %s bosiladi", w, id), `(() => { const e = document.getElementById(`+js(id)+`), r = e.getBoundingClientRect(); return r.width > 20 && e.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)); })()`)
		}
		if w < 760 { // yon menyu panel ostidan boşlanadi, birinçi bandi yopilib qolmaydi
			p.click("yon menyu", `document.getElementById("menu-toggle")`)
			p.until("yon menyu panel ostida", `Math.abs(document.getElementById("nav").getBoundingClientRect().top - document.querySelector(".topbar").getBoundingClientRect().bottom) <= 1`)
			p.click("yon menyuni yopiş", `document.getElementById("menu-toggle")`)
		}
		p.click("tizim menyusi", `document.getElementById("sys-btn")`)
		p.until("menyu ekranda", `(() => { const r = document.getElementById("sys-menu").getBoundingClientRect(); return r.width > 0 && r.left >= 0 && r.right <= innerWidth; })()`)
		p.screenshot(fmt.Sprint(w), "menu")
	}
}

// D-L3: rad etilgan amaldan keyin oldingi "Saqlandi" xabari ekranda qolmaydi - xatoga zid bölardi.
func TestUI_OldToastGoesAway(t *testing.T) {
	a, r := savdoApp(t)
	id := a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.customer, "warehouse": r.warehouse},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "500", "price": "25000.00", "amount": "12500000.00"}}}})
	p := savdoPage(t, a)
	p.expectError("/post")
	p.open("/#/document/Sale/" + id)
	p.until("forma", secCell("Sale", 0, "item"))
	p.do(`toast(t("common.saved"))`)
	p.click("ötkaziş", cmd("post"))
	p.until("rad etildi", `document.querySelector("main .alert.err")`)
	if got := p.str(`!document.getElementById("toast").hidden && document.getElementById("toast").classList.contains("ok")`); got != "false" {
		t.Error("rad etilgandan keyin ham oldingi yaşil xabar turibdi: " + p.str(`document.getElementById("toast").textContent`))
	}
}

// D-L9: qidiruv yoki filtr heç narsa topmasa "hali yöq, yarating" emas, "topilmadi" deyiladi.
func TestUI_SearchNothingFound(t *testing.T) {
	a, _ := savdoApp(t)
	p := savdoPage(t, a)
	empty := `document.querySelector("main .empty")?.textContent`
	for _, x := range []struct{ path, hint string }{{"catalog/Items", "catalog.empty_hint"}, {"document/Purchase", "doc.empty_hint"}} {
		p.open("/#/" + x.path)
		p.until("röyxat", `document.querySelector("main tbody tr")`)
		search := `document.querySelector("main input[type=search]")`
		p.fill("qidiruv", search, "bunday-narsa-yöq")
		p.key("Enter", 13)
		p.until(x.path+": natija", empty)
		if got, want := p.str(empty), p.str(`t("search.nothing")`); got != want {
			t.Errorf("%s: %q, kutilgan %q", x.path, got, want)
		}
	}
	p.open("/#/document/Transfer") // haqiqatan böş röyxat: taklif qoladi
	p.until("böş röyxat", empty+` === t("doc.empty_hint")`)
}
