package uitest

import "testing"

// posApp - Savdo kassasi: fiskal çiqimi sinov rejimidagi kassa, ikki tovar (IKPU bilan) va çakana xaridor.
func posApp(t *testing.T) (*app, *page) {
	t.Helper()
	a, r := savdoApp(t)
	return a, posOpen(a, r)
}

func posOpen(a *app, r savdoRefs) *page {
	a.t.Helper()
	a.create("/catalogs/PosTerminals", map[string]any{"title": "Kassa-1", "warehouse": r.warehouse, "provider": "test"})
	var c struct {
		Version int `json:"version"`
	}
	a.call("GET", "/constants", nil, &c)
	a.call("PUT", "/constants", map[string]any{"values": map[string]any{"retail_customer": r.customer}, "version": c.Version}, nil)
	for _, id := range []string{r.item, r.item2} {
		var it map[string]any
		a.call("GET", "/catalogs/Items/"+id, nil, &it)
		it["ikpu"], it["package_code"] = "00702001001000001", "1234567"
		for _, k := range []string{"id", "created_at", "updated_at", "deleted", "is_deleted"} {
			delete(it, k)
		}
		a.call("PUT", "/catalogs/Items/"+id, it, nil)
	}
	p := savdoPage(a.t, a)
	p.open("/#/pos/PosReceipt")
	p.until("kassir ekrani", `!!document.querySelector(".pos-search")`)
	return p
}

const (
	posTerminal = `document.querySelector(".pos-head input.ref-text")`
	posSearch   = `document.querySelector(".pos-search")`
	posPay      = `document.querySelector(".pos-pay")`
	posDialog   = `document.querySelector(".pos-pay-dialog")`
)

func posQty(row string) string { return `document.querySelectorAll(".pos-qty")[` + row + `]` }

func (p *page) posAdd(title, rows string) {
	p.t.Helper()
	p.fill("qidiruv", posSearch, title)
	p.key("Enter", 13)
	p.until(title+" qöşildi", `document.querySelectorAll(".pos-table tbody tr").length === `+rows)
}

func (p *page) posTotal(want string) {
	p.t.Helper()
	p.until("jami "+want, `decNorm(normNum(document.querySelector(".pos-total-sum").textContent)) === `+js(want))
}

// D-L25: tanlanmagan «Касса» tölovdan keyin, server rad etganda aytilardi. Endi tölov oynasi oçilmaydi, maydon belgilanadi.
func TestUI_PosRequiredBeforePay(t *testing.T) {
	a, p := posApp(t)
	p.posAdd("Olma", "1")
	p.posTotal("25000")
	need := `t("errmsg.required", { label: lbl(metaOf("documents", "PosReceipt").header.find((f) => f.name === "terminal")) })`
	for _, how := range []string{"tugma", "F2"} {
		p.do(`document.querySelector(".pos-status").replaceChildren()`)
		if how == "F2" {
			p.key("F2", 113)
		} else {
			p.click("tölov", posPay)
		}
		p.until(how+": kassa söraldi", `document.querySelector(".pos-status").textContent.includes(`+need+`) && document.activeElement === `+posTerminal+` && !!document.querySelector(".pos-head .field-err")`)
		if p.str(`!`+posDialog) != "true" {
			t.Errorf("%s: kassa tanlanmagan, tölov oynasi oçildi", how)
		}
	}
	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.click("tölov", posPay)
	p.until("tölov oynasi", `!!`+posDialog)
	p.click("tasdiq", byText(".pos-pay-dialog button", `t("pos.confirm_pay")`))
	p.until("çek ötdi", `document.querySelector(".pos-status .alert.ok")?.textContent.includes(t("pos.done"))`)
	var docs []map[string]any
	a.call("GET", "/documents/PosReceipt", nil, &docs)
	if len(docs) != 1 || docs[0]["posted"] != true {
		t.Errorf("bitta ötkazilgan çek kutilgan: %v", docs)
	}
}

// 6.5 № 1: miqdor katagiga siçqonça bilan kiriladi. Avval qator bosilganda jadval qayta çizilib, katak fokusni yöqotardi.
func TestUI_PosQuantityByMouse(t *testing.T) {
	a, p := posApp(t)
	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.posAdd("Olma", "1")
	p.posAdd("Nok", "2")
	p.posTotal("32000")
	p.click("miqdor", posQty("0"))
	p.until("katak fokusda, qator tanlandi", `document.activeElement === `+posQty("0")+` && document.querySelectorAll(".pos-table tbody tr")[0].classList.contains("sel")`)
	p.typed("3")
	p.click("boşqa qator miqdori", posQty("1"))
	p.until("ikkinçi katak fokusda", `document.activeElement === `+posQty("1"))
	p.posTotal("82000")
	p.until("hisobdan keyin ham fokusda", `document.activeElement === `+posQty("1"))
	p.typed("2")
	p.key("Enter", 13)
	p.until("Enter - qidiruvga", `document.activeElement === `+posSearch)
	p.posTotal("89000")

	// Notöğri miqdor: avvalgisi qaytadi.
	p.click("miqdor", posQty("1"))
	p.typed("0")
	p.key("Enter", 13)
	p.until("rad", `document.querySelector(".pos-status").textContent.includes(t("pos.bad_qty")) && normNum(`+posQty("1")+`.value) === "2"`)

	// Miqdor yozilib darhol tölov bosilsa (sekin tarmoq), oyna yangi jami bilan oçiladi.
	p.do(`(() => { const real = window.fetch; window.fetch = async (u, o) => { if (String(u).includes("/compute")) await new Promise((r) => setTimeout(r, 400)); return real(u, o); }; })()`)
	p.click("miqdor", posQty("0"))
	p.typed("4")
	p.key("F2", 113)
	p.until("tölov oynasi yangi summa bilan", `decNorm(normNum(document.querySelector(".pos-pay-in")?.value)) === "114000" && !document.querySelector(".pos-status .alert")`)
	p.click("tasdiq", byText(".pos-pay-dialog button", `t("pos.confirm_pay")`))
	p.until("çek ötdi", `document.querySelector(".pos-status .alert.ok")?.textContent.includes(t("pos.done"))`)
	var docs []map[string]any
	a.call("GET", "/documents/PosReceipt", nil, &docs)
	if len(docs) != 1 || docs[0]["posted"] != true || docs[0]["cash"] != "114000.00" {
		t.Errorf("çek: %v", docs)
	}
}

// slowPos - şu sözli sörovlar keçikadi (sekin tarmoq); yuborilganlari sanaladi.
func (p *page) slowPos(part string, ms int) {
	p.t.Helper()
	p.do(`(() => { const real = window.realFetch || (window.realFetch = window.fetch); window.slowSent = 0;
	  window.fetch = async (u, o) => { if (String(u).includes(` + js(part) + `)) { slowSent++; await new Promise((r) => setTimeout(r, ` + js(ms) + `)); } return real(u, o); }; })()`)
}

func (p *page) posPaySum(want string) {
	p.t.Helper()
	p.until("tölov oynasi "+want, `decNorm(normNum(document.querySelector(".pos-pay-in")?.value)) === `+js(want))
}

// Tovar yozilib darhol F2 bosilsa: tovar topilişi, narxi va jami kutiladi - çek narxsiz yoki oxirgi tovarsiz ketmaydi.
func TestUI_PosPayWaitsForItem(t *testing.T) {
	a, p := posApp(t)
	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.slowPos("/on-change", 700)
	p.fill("qidiruv", posSearch, "Olma")
	p.key("Enter", 13)
	p.until("narx söralmoqda", `slowSent === 1`)
	p.key("F2", 113)
	p.posPaySum("25000")
	p.key("Escape", 27)
	p.until("oyna yopildi", `!`+posDialog)

	// Topilmagan tovar: tölov oynasi xabarni yopib qöymaydi.
	// Qidiruv javobi F2 bosilgunça ataylab uşlab turiladi: band kompyuterda javob F2 dan oldin kelib ulgurardi, unda kassir
	// xabarni körib turib tölovga ötgan böladi va oyna töğri oçiladi.
	p.do(`(() => { const go = new Promise((r) => { window.searchGo = r; }); window.searchHeld = 0;
	  window.fetch = async (u, o) => { if (String(u).includes("/catalogs/Items")) { searchHeld++; await go; } return realFetch(u, o); }; })()`)
	p.fill("qidiruv", posSearch, "yöq tovar")
	p.key("Enter", 13)
	p.until("qidiruv ketmoqda", `searchHeld > 0`)
	p.key("F2", 113)
	p.do(`searchGo()`)
	p.until("topilmadi", `document.querySelector(".pos-status").textContent.includes(t("pos.not_found", { q: "yöq tovar" }))`)
	p.until("yana biroz", `new Promise((r) => setTimeout(() => r(true), 300))`)
	if p.str(`!!`+posDialog) != "false" {
		t.Error("tovar topilmagan, tölov oynasi oçildi")
	}

	p.fill("qidiruv", posSearch, "Nok")
	p.key("Enter", 13)
	p.key("F2", 113)
	p.posPaySum("32000")
	p.click("tasdiq", byText(".pos-pay-dialog button", `t("pos.confirm_pay")`))
	p.until("çek ötdi", `document.querySelector(".pos-status .alert.ok")?.textContent.includes(t("pos.done"))`)
	var docs []map[string]any
	a.call("GET", "/documents/PosReceipt", nil, &docs)
	if len(docs) != 1 || docs[0]["posted"] != true || docs[0]["cash"] != "32000.00" {
		t.Errorf("çek: %v", docs)
	}
}

// Kassa nomi öçirilib, fokus hali şu maydonda turganda F2 bosilsa ham kassa söraladi (server rad etmaydi).
func TestUI_PosClearedHeadBeforePay(t *testing.T) {
	_, p := posApp(t)
	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.posAdd("Olma", "1")
	p.posTotal("25000")
	p.click("kassa", posTerminal)
	p.do(`(() => { const e = ` + posTerminal + `; e.value = ""; e.dispatchEvent(new Event("input", { bubbles: true })); })()`)
	p.key("F2", 113)
	p.until("kassa söraldi", `!!document.querySelector(".pos-head .field-err") || !!`+posDialog)
	if p.str(`!!`+posDialog) != "false" {
		t.Error("kassa böş, tölov oynasi oçildi")
	}
}

// Hisob kutilayotganda yoki tölov oynasi oçiq turganda boşqa sahifaga ötilsa, eski çekning oynasi u yerda qolmaydi.
func TestUI_PosDialogStaysOnItsPage(t *testing.T) {
	_, p := posApp(t)
	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.posAdd("Olma", "1")
	p.posTotal("25000")
	p.slowPos("/compute", 700)
	p.click("miqdor", posQty("0"))
	p.typed("2")
	p.key("F2", 113)
	p.until("hisob ketdi", `slowSent === 1`)
	p.do(`location.hash = "#/catalog/Items"`)
	p.until("boşqa sahifa", `!document.querySelector(".pos")`)
	p.until("hisob tugadi", `new Promise((r) => setTimeout(() => r(true), 1000))`)
	if p.str(`!!document.querySelector(".overlay")`) != "false" {
		t.Error("tölov oynasi boşqa sahifada oçildi")
	}

	p.open("/#/pos/PosReceipt")
	p.until("savat joyida", `!!`+posSearch+` && document.querySelectorAll(".pos-table tbody tr").length === 1`)
	p.posTotal("50000")
	p.click("tölov", posPay)
	p.until("tölov oynasi", `!!`+posDialog)
	p.do(`location.hash = "#/catalog/Items"`)
	p.until("boşqa sahifada oyna yöq", `!document.querySelector(".pos") && !document.querySelector(".overlay")`)
}

// Çek ötmay qolgandan keyin savat özgartirilsa, saqlangan çek ham yangilanadi: ekrandagi va bazadagi çek bir xil.
func TestUI_PosRetryAfterEdit(t *testing.T) {
	a, p := posApp(t)
	p.expectError("400", "409", "422")
	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.posAdd("Olma", "1")
	p.posAdd("Nok", "2")
	p.posTotal("32000")
	setQty := func(v, total string) {
		t.Helper()
		p.click("miqdor", posQty("0"))
		p.typed(v)
		p.key("Enter", 13)
		p.posTotal(total)
	}
	confirm := byText(".pos-pay-dialog button", `t("pos.confirm_pay")`)
	retry := byText(".pos-status button", `t("pos.retry")`)
	setQty("9000", "225007000")
	p.click("tölov", posPay)
	p.click("tasdiq", confirm)
	p.until("qoldiq yetmaydi", `!!document.querySelector(".pos-status .alert.err") && !!`+retry)

	// Savat özgargan: «Qayta uriniş» eski summa bilan yubormaydi - tölov yangidan söraladi.
	p.click("Olma qatorini öçiriş", `document.querySelector(".pos-table tbody tr .icon-btn")`)
	p.posTotal("7000")
	p.click("qayta uriniş", retry)
	p.posPaySum("7000")
	p.key("Escape", 27)
	setQty("2", "14000")
	// Fiskal javobi nomaʼlum çek özgartirilmaydi: çek çiqqan bölişi mumkin.
	p.do(`(() => { const real = window.fetch; window.puts = 0; window.unknown = true; window.fetch = async (u, o) => {
	  if (o && o.method === "PUT") puts++;
	  if (window.unknown && String(u).endsWith("/external")) return new Response(JSON.stringify({ status: "pending" }), { headers: { "Content-Type": "application/json" } });
	  return real(u, o); }; })()`)
	p.click("tölov", posPay)
	p.click("tasdiq", confirm)
	p.until("yana ötmadi", `!!`+retry)
	if got := p.str(`puts`); got != "0" {
		t.Errorf("javobi nomaʼlum çek %s marta özgartirildi", got)
	}
	p.do(`window.unknown = false`)
	p.click("tölov", posPay)
	p.posPaySum("14000")
	p.fill("naqd", `document.querySelector(".pos-pay-in")`, "20000")
	p.click("tasdiq", confirm)
	p.until("çek ötdi", `document.querySelector(".pos-status .alert.ok")?.textContent.includes(t("pos.done"))`)
	var docs []map[string]any
	a.call("GET", "/documents/PosReceipt", nil, &docs)
	if len(docs) != 1 || docs[0]["posted"] != true || docs[0]["cash"] != "14000.00" || docs[0]["total"] != "14000.00" {
		t.Errorf("çek: %v", docs)
	}
}

// Savat boşqa sahifaga ötganda, sahifa yangilanganda va tölov paytida çiqib ketilganda yöqolmaydi va ikki marta sotilmaydi.
func TestUI_PosCartKept(t *testing.T) {
	a, p := posApp(t)
	p.expectError("400", "409", "422")
	leave := func() {
		t.Helper()
		p.do(`location.hash = "#/catalog/Items"`)
		p.until("boşqa sahifa", `!document.querySelector(".pos") && !!document.querySelector("main h1")`)
	}
	back := func(rows string) {
		t.Helper()
		p.do(`location.hash = "#/pos/PosReceipt"`)
		p.until(rows+" qatorli savat", `!!`+posSearch+` && document.querySelectorAll(".pos-table tbody tr").length === `+rows)
	}
	receipts := func() (out []map[string]any) {
		t.Helper()
		a.call("GET", "/documents/PosReceipt", nil, &out)
		return out
	}
	confirm := byText(".pos-pay-dialog button", `t("pos.confirm_pay")`)
	pay := func() {
		t.Helper()
		p.click("tölov", posPay)
		p.click("tasdiq", confirm)
	}
	p.pickRef("kassa", posTerminal, "Kassa-1")
	p.posAdd("Olma", "1")
	p.posAdd("Nok", "2")
	p.posTotal("32000")
	leave()
	back("2")
	p.posTotal("32000")
	if p.str(posTerminal+`.value`) != "Kassa-1" {
		t.Error("kassa tanlovi yöqoldi")
	}
	if len(p.dialog) != 0 {
		t.Errorf("savat saqlanadi, savol kerak emas: %q", p.dialog)
	}
	p.do(`window.onbeforeunload = null; window.old = true; setTimeout(() => location.reload(), 0)`)
	p.until("sahifa yangilandi", `!window.old && document.querySelectorAll(".pos-table tbody tr").length === 2`)
	p.posTotal("32000")

	// Javob yetib kelmadi, lekin çek bazada yaratilgan: qaytadan tölov ikkinçi çek oçmaydi.
	lose := `(() => { const real = window.fetch; let n = 0; window.fetch = async (u, o) => {
	  const r = await real(u, o); if (o && o.method === "POST" && String(u).endsWith("/documents/PosReceipt") && !n++) throw new TypeError("uzildi"); return r; }; })()`
	p.do(lose)
	pay()
	p.until("aloqa uzildi", `!!document.querySelector(".pos-status .alert.err")`)
	if n := len(receipts()); n != 1 {
		t.Fatalf("yaratilgan çeklar: %d", n)
	}
	leave()
	back("2")
	p.posTotal("32000")

	// Tölov ketayotganda sahifadan çiqib qaytildi: natija kutiladi, savat böş oçiladi.
	p.do(`(() => { const real = window.fetch; window.fetch = async (u, o) => { if (String(u).endsWith("/post")) await new Promise((r) => setTimeout(r, 900)); return real(u, o); }; })()`)
	pay()
	p.until("yuborilyapti", `document.querySelector(".pos-status").textContent.includes(t("pos.sending"))`)
	leave()
	back("0")
	if docs := receipts(); len(docs) != 1 || docs[0]["posted"] != true || docs[0]["total"] != "32000.00" {
		t.Errorf("bitta ötkazilgan çek kutilgan: %v", docs)
	}

	// Saqlangan, lekin ötmagan çek hujjat formasidan ötkazilgan bölsa, savat qaytmaydi.
	p.posAdd("Olma", "1")
	p.do(`(() => { const real = window.fetch; let n = 0; window.fetch = async (u, o) => { if (String(u).endsWith("/post") && !n++) throw new TypeError("uzildi"); return real(u, o); }; })()`)
	pay()
	p.until("ötmadi", `!!document.querySelector(".pos-status .alert.err")`)
	for _, d := range receipts() {
		if d["posted"] != true {
			a.call("POST", "/documents/PosReceipt/"+d["id"].(string)+"/post", map[string]any{}, nil)
		}
	}
	leave()
	back("0")
}

// Konstantalar sahifasida yozilgani ham savolsiz yöqolmaydi.
func TestUI_ConstantsUnsaved(t *testing.T) {
	a, _ := savdoApp(t)
	p := savdoPage(t, a)
	p.open("/#/constants")
	in := `document.querySelector("main .form-grid input:not([type=hidden]):not([type=checkbox]):not(.ref-text)")`
	p.until("konstantalar", `!!`+in)
	p.fill("qiymat", in, "7")
	p.confirms(false)
	p.do(`location.hash = "#/catalog/Items"`)
	p.until("söraldi, sahifa joyida", `window.asked.length === 1 && location.hash === "#/constants" && `+in+`.value === "7"`)
	p.confirmed("form.unsaved")
}

// O178: kassir ekrani bölim menyusida birinçi band va menyudan oçiladi; boşqa bölimda yöq.
func TestUI_PosInMenu(t *testing.T) {
	a, _ := savdoApp(t)
	p := savdoPage(t, a)
	p.open("/#/")
	const pos = `document.querySelector('.nav-popover [data-key="pos/PosReceipt"]')`
	p.until("menyu", `document.querySelector('#nav [data-sub="Retail"]')`)
	p.click("kassa bölimi", `document.querySelector('#nav [data-sub="Retail"]')`)
	p.until("bölim oçildi", `document.querySelector(".nav-popover .nav-pop-cols a")`)
	if got := p.str(`document.querySelector(".nav-popover .nav-pop-cols a").getAttribute("href")`); got != "#/pos/PosReceipt" {
		t.Errorf("bölimning birinçi havolasi: %s", got)
	}
	p.click("kassir ekrani", pos)
	p.until("ekran oçildi", `document.querySelector(".pos-search")`)
	p.click("savdo bölimi", `document.querySelector('#nav a.nav-section:not([data-sub="Retail"])')`)
	p.until("boşqa bölim", `document.querySelector(".nav-popover .nav-pop-cols a") && !`+pos)

	// Yon menyu (ui.nav_style: popover emas): kassir ekranida öz bölimi oçiq va band belgilangan.
	p.do(`state.meta.ui = { ...state.meta.ui, nav_style: "" }; state.sub = ""; render()`)
	p.until("yon menyuda belgilangan", `document.querySelector('#nav .nav-section-body a')?.dataset.key === "pos/PosReceipt" && document.querySelector('#nav [data-key="pos/PosReceipt"].active')`)
}

// Esc kassada faqat qidiruvga ötkazadi (O194): "Tozalaş" tugmasida (Esc) deb yozilgan edi, kassir Esc çekni tozalaydi deb öylardi.
func TestUI_PosEscapeKeepsReceipt(t *testing.T) {
	_, p := posApp(t)
	p.posAdd("Olma", "1")
	p.click("miqdor", posQty("0"))
	p.key("Escape", 27)
	p.until("qidiruvga ötdi, qator qoldi", `document.activeElement === `+posSearch+` && document.querySelectorAll(".pos-table tbody tr").length === 1`)
	if got := p.str(`[...document.querySelectorAll(".pos button")].filter((b) => /Esc/.test(b.textContent)).map((b) => b.textContent).join()`); got != "" {
		t.Errorf("tugma bajarmaydigan klavişni aytyapti: %q", got)
	}
}
