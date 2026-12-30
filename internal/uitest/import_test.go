package uitest

import "testing"

// Import oynasidagi keçikkan javoblar (O47): fayl öqilayotganda avvalgisi yozilmaydi, tekşiruv paytida sozlama özgarmaydi,
// özgargan sozlamada eski natija qolmaydi.

func openImport(t *testing.T) (*app, *page, string, string) {
	a := startApp(t)
	a.create("/catalogs/Units", map[string]any{"title": "dona"})
	p := newPage(t, a.url)
	p.expectError("400")
	p.open("/#/catalog/Items")
	p.click("yana", `document.querySelector("main .cmd-more summary")`)
	p.click("import", byText("main button", `t("import.from_excel")`))
	p.until("fayl maydoni", `document.querySelector(".overlay input[type=file]")`)
	return a, p, byText(".overlay button", `t("import.check")`), byText(".overlay button", `t("import.run")`)
}

// importFile - böş matn: foydalanuvçi fayl tanlaşdan voz keçdi.
func (p *page) importFile(csv string) {
	p.do(`(() => { const dt = new DataTransfer(); const text = ` + js(csv) + `; if (text) dt.items.add(new File([text], "f.csv", { type: "text/csv" }));
	  const f = document.querySelector(".overlay input[type=file]"); f.files = dt.files; f.dispatchEvent(new Event("change")); })()`)
}

// hold - manzilida part bor sörovlar javobi release(n) gaça uşlab turiladi (n - neçançi sörov, 0 dan); holds - soni.
func (p *page) hold(part string) {
	p.do(`(() => { const real = window.fetch; window.gates = []; window.fetch = async (u, o) => {
	  if (!String(u).includes(` + js(part) + `)) return real(u, o);
	  const res = await real(u, o); await new Promise((go) => gates.push(go)); return res; }; })()`)
}

const importText = `document.querySelector(".overlay").textContent`

// Yangi fayl öqilayotganda avvalgi faylning jadvali va «Yuklaş» tugmasi yöq; keçikkan birinçi javob ikkinçisini almaştirmaydi.
func TestUI_ImportFileWhileReading(t *testing.T) {
	_, p, _, run := openImport(t)
	p.importFile("title,unit\nAnor,dona\n")
	p.until("birinçi jadval", run+` && `+importText+`.includes("Anor")`)
	p.hold("/import/parse")
	p.importFile("title,unit\nBehi,dona\n")
	p.until("ikkinçi sörov", `gates.length === 1`)
	if p.str(`String(!!`+run+`)`) != "false" {
		t.Error("fayl öqilayotganda avvalgisini yuklaş mumkin")
	}
	p.importFile("title,unit\nGilos,dona\n")
	p.until("uçinçi sörov", `gates.length === 2`)
	p.do(`gates[1]()`)
	p.until("oxirgi fayl", run+` && `+importText+`.includes("Gilos")`)
	p.do(`gates[0]()`)
	p.settle()
	if p.str(`String(`+importText+`.includes("Gilos") && !`+importText+`.includes("Behi"))`) != "true" {
		t.Error("keçikkan javob oxirgi faylni almaştirdi")
	}
	p.importFile("")
	p.until("fayl olib taşlandi", `!`+run)
}

// Tekşiruv ketayotganda ustun, sarlavha va fayl özgarmaydi; tugagaç özgarsa, eski «Xato yöq» yöqoladi.
func TestUI_ImportCheckedSettings(t *testing.T) {
	_, p, check, run := openImport(t)
	p.importFile("title,unit,x1,price\nAnor,dona,\"50,000\",5\n")
	p.until("jadval", check)
	p.hold("/import")
	p.click("tekşiriş", check)
	p.until("sörov", `gates.length === 1`)
	if n := p.str(`String([...document.querySelectorAll(".overlay input, .overlay select, .overlay .form-actions button")].filter((x) => !x.disabled).length)`); n != "0" {
		t.Errorf("tekşiruv paytida %s ta maydon oçiq", n)
	}
	p.do(`gates[0]()`)
	ok := `document.querySelector(".overlay .alert.info")`
	p.until("xatosiz", ok)
	if n := p.str(`String([...document.querySelectorAll(".overlay input, .overlay select, .overlay button")].filter((x) => x.disabled).length)`); n != "0" {
		t.Errorf("tekşiruvdan keyin %s ta maydon yopiq", n)
	}
	p.do(`(() => { const s = [...document.querySelectorAll(".overlay select")].find((s) => s.value === "3"); s.value = "2"; s.dispatchEvent(new Event("change", { bubbles: true })); })()`)
	p.until("eski natija olindi", `!`+ok+` && `+run)

	// Oyna yopilgandan keyin kelgan javob savol bermaydi.
	p.click("tekşiriş", check)
	p.until("ikkinçi sörov", `gates.length === 2`)
	p.key("Escape", 27)
	p.until("oyna yopildi", `!document.querySelector(".overlay")`)
	p.do(`gates[1]()`)
	p.settle()
	if p.str(`String(!!`+askDialog+`)`) != "false" {
		t.Error("yopilgan oyna savol berdi")
	}
}

// settle - javob qayta işlanişiga vaqt beradi (heç narsa bölmasligi tekşirilayotganda kutadigan belgi yöq).
func (p *page) settle() { p.do(`new Promise((r) => setTimeout(r, 300))`) }

// Bir xil sarlavhali ustunlar tanlovda va jadvalda raqami bilan farqlanadi.
func TestUI_ImportSameHeaders(t *testing.T) {
	_, p, check, _ := openImport(t)
	p.importFile("title,price,Price,\nAnor,5,7,x\n")
	p.until("jadval", check)
	want := p.str(`((c) => ["title", "price (" + c(2) + ")", "Price (" + c(3) + ")", c(4)].join("|"))((n) => t("import.column", { n }))`)
	for what, list := range map[string]string{"jadval": `".overlay table.grid th"`, "tanlov": `".overlay .form-grid select option:not([value=''])"`} {
		if got := p.str(`[...document.querySelectorAll(` + list + `)].slice(0, 4).map((x) => x.textContent).join("|")`); got != want {
			t.Errorf("%s: %s, kutilgan %s", what, got, want)
		}
	}
}

// Ikki ustunda sonlar bir xil: birinçisi haqidagi javob ikkinçisiga ötmaydi, sarlavha belgisi özgarsa ham qaytadan söraladi.
func TestUI_ImportSameColumnsAskAgain(t *testing.T) {
	a, p, check, run := openImport(t)
	p.importFile("title,unit,price,price\nAnor,dona,\"50,000\",\"50,000\"\n")
	p.until("jadval", check)
	p.click("tekşiriş", check)
	p.asked("50,000", "50000", "50")
	p.answer(1)
	p.until("xatosiz", `document.querySelector(".overlay .alert.info")`)
	p.do(`(() => { const s = [...document.querySelectorAll(".overlay select")].find((s) => s.value === "2"); s.value = "3"; s.dispatchEvent(new Event("change", { bubbles: true })); })()`)
	p.click("yuklaş", run)
	p.asked("50,000", "50000", "50")
	p.answer(0)
	p.until("yuklandi", `!document.querySelector(".overlay")`)
	var list []map[string]any
	a.call("GET", "/catalogs/Items", nil, &list)
	if len(list) != 1 || list[0]["price"] != "50000.00" {
		t.Errorf("yozilgan: %v", list)
	}
}
