package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hisoblar rejasida faqat hisoblar röyxati turadi; aylanma-saldo (guruh jami va sana bilan) - registrning öz sahifasida.
func TestUI_ChartWithoutBalances(t *testing.T) {
	a := startApp(t)
	supplier := a.create("/catalogs/Counterparties", map[string]any{"title": "Taʼminotçi", "tin": "123456789"})
	var accounts []struct {
		ID   string `json:"id"`
		Code string `json:"code"`
	}
	a.call("GET", "/charts/Main", nil, &accounts)
	ids := map[string]string{}
	for _, x := range accounts {
		ids[x.Code] = x.ID
	}
	expense := func(code, amount, period string) {
		id := a.create("/documents/Expense", map[string]any{"header": map[string]any{"supplier": supplier, "account": ids[code], "amount": amount, "note": "n"}, "sections": map[string]any{}})
		a.call("POST", "/documents/Expense/"+id+"/post", map[string]any{"period": period}, nil)
	}
	expense("9410", "100.00", "2026-09-01T09:00:00Z")
	expense("9420", "250.50", "2026-09-10T09:00:00Z")

	p := newPage(t, a.url)
	p.open("/#/chart/Main")
	p.until("hisoblar röyxati", `document.querySelector("main h1")?.textContent === metaLbl("charts", "Main") && [...document.querySelectorAll("main tbody tr")].some((r) => r.cells[0].textContent === "9410")`)
	if got := p.str(`document.querySelectorAll("main table").length + "|" + document.querySelectorAll("main input").length`); got != "1|0" {
		t.Errorf("rejada bitta jadval bölişi va sana maydoni bölmasligi kerak: %s", got)
	}

	p.click("Aylanma-saldo", `document.querySelector('main .page-head a[href="#/ledgerbalance/Journal"]')`)
	// row - hisob qatoridagi summalar: Debet, Kredit, Saldo Dt, Saldo Kt (ajratgiç probel oddiysiga keltiriladi).
	row := func(code string) string {
		return `[...document.querySelectorAll("main tbody tr")].filter((r) => r.cells[0].textContent === "` + code + `").map((r) => [...r.cells].slice(2).map((c) => c.textContent.replace(/\s/g, " ").replace(",", ".")).join("|")).join(";")`
	}
	p.until("guruh jami", row("9400")+`.startsWith("350.5")`)
	if got := p.str(row("9410")); got != p.str(`[fmtDec("100.00"), "", fmtDec("100.00"), ""].join("|").replace(/,/g, ".")`) {
		t.Errorf("9410: %q", got)
	}
	if got := p.str(`document.querySelectorAll("main a.btn[href='#/turnover/Journal'], main a.btn[href='#/chart/Main']").length`); got != "2" {
		t.Errorf("batafsil sahifa va rejaga havolalar: %s", got)
	}

	// Sana: 5-sentabrda faqat birinçi xarajat bor.
	p.do(`state.ledgerAsOf.set("Journal", "2026-09-05T00:00:00Z"); render()`)
	p.until("sanadagi jami", row("9400")+`.startsWith("100") && !`+row("9420"))
	p.click("rejaga qaytiş", `document.querySelector('main a.btn[href="#/chart/Main"]')`)
	p.until("yana röyxat", `location.hash === "#/chart/Main" && document.querySelectorAll("main table").length === 1 && !document.querySelector("main input")`)
}

// Yangi hisob formasidagi «Balansdan taşqari» belgisi: guruh ostida uniki olinadi, ildizda faqat sxemada belgi bölsa qöyiladi.
func TestUI_OffBalanceAccountForm(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		path := filepath.Join(dir, "charts", "main.yaml")
		b, err := os.ReadFile(path)
		if err == nil {
			text := strings.ReplaceAll(string(b), "\r\n", "\n")
			err = os.WriteFile(path, []byte(strings.Replace(text, "\naccounts:\n", "\naccounts:\n  - {name: leased, code: \"001\", title: Ijara, is_group: true, off_balance: true}\n", 1)), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	parent := `document.querySelector("main form select")`
	off := `document.querySelector('main form input[title="' + t("chart.off_balance_tip") + '"]')`
	form := func(root string) {
		t.Helper()
		p.until("forma", `!!`+parent+` && !!`+off)
		for _, c := range [][2]string{{"", root}, {"9400", "false|true"}, {"001", "true|true"}, {"", root}} {
			p.do(`(() => { const s = ` + parent + `; s.value = [...s.options].find((o) => o.textContent.split(" ")[0] === ` + js(c[0]) + ` || (!` + js(c[0]) + ` && !o.value)).value; s.dispatchEvent(new Event("change", { bubbles: true })); })()`)
			if got := p.str(off + `.checked + "|" + ` + off + `.disabled`); got != c[1] {
				t.Errorf("ota %q: belgi|qulf = %s, kutilgan %s", c[0], got, c[1])
			}
		}
	}
	p.open("/#/chart/Main/new")
	form("false|false")
	p.click("öz belgisi", off)
	form("true|false")
	// Belgi faqat bazada qolgan (sxemadan olingan): server ildizdagi yangisini rad etadi, forma uni taklif ham qilmaydi.
	p.do(`metaOf("charts", "Main").off_balance_root = false; render()`)
	p.until("qayta çizildi", `!!`+off+` && `+off+`.disabled`)
	form("false|true")
}

// Bazaga yozilmagan balansdan taşqari belgilar: administrator sababini ekranda köradi, belgisi joyida bölsa heç narsa çiqmaydi.
func TestUI_ChartMarksNotice(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	box := `document.getElementById("chart-notice")`
	p.open("/#/")
	p.until("ogohlantiriş yöq", box+`.hidden`)
	a.srv.SetChartProblems([]string{"Main: 5010", "Dt 5010 Kt 8500"})
	p.open("/?2#/")
	p.until("ogohlantiriş", `!`+box+`.hidden && `+box+`.textContent.startsWith(t("chart.problems")) && `+box+`.title.includes("Dt 5010 Kt 8500")`)

	// Bartaraf bölgaç programma imkoniyatlari sahifasida saqlaş ham ogohlantirişni olib taşlaydi.
	p.do(`location.hash = "#/features"`)
	sw := `document.querySelector("main .features-row input")`
	p.until("imkoniyatlar", `!!`+sw)
	a.srv.SetChartProblems(nil)
	p.click("imkoniyat", sw)
	p.until("ogohlantiriş ketdi", box+`.hidden`)

	// SI sozlamalarini saqlaş ham metamaʼlumotni yangilaydi.
	a.srv.SetChartProblems([]string{"Main: 5010"})
	p.open("/?3#/ai")
	save := byText("main button", `t("common.save")`)
	p.until("yana bor", `!`+box+`.hidden && !!`+save)
	a.srv.SetChartProblems(nil)
	p.click("saqlaş", save)
	p.toast("common.saved")
	p.until("SI sozlamalaridan keyin ham ketdi", box+`.hidden`)
}
