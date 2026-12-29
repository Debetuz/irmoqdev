package uitest

import (
	"fmt"
	"testing"
)

const askDialog = `document.querySelector(".about-dialog[role=dialog]")`

func (p *page) paste(tsv string) {
	p.t.Helper()
	p.do(`(() => { const dt = new DataTransfer(); dt.setData("text/plain", ` + js(tsv) + `);
	  ` + secCell("Sale", 0, "quantity") + `.dispatchEvent(new ClipboardEvent("paste", { clipboardData: dt, bubbles: true, cancelable: true })); })()`)
}

// asked - savol oynasi oçildi, undagi sonlar: minglar deb öqilgani va kasr deb öqilgani.
func (p *page) asked(text, group, decimal string) {
	p.t.Helper()
	p.until("savol", askDialog)
	got := p.str(`(() => { const d = ` + askDialog + `; return [d.querySelector("h2").textContent.includes(` + js(text) + `), ...[...d.querySelectorAll("[data-decimal] b")].map((b) => b.textContent)].join("|"); })()`)
	if want := "true|" + group + "|" + decimal; got != want {
		p.t.Errorf("savol: %s, kutilgan %s", got, want)
	}
	if p.str(`String(`+askDialog+`.contains(document.activeElement) && document.activeElement.tagName !== "BUTTON")`) != "true" {
		p.t.Error("fokus savol oynasida, lekin tugmada emas bölişi kerak")
	}
}

func (p *page) answer(n int) {
	p.t.Helper()
	p.click("javob", fmt.Sprintf(askDialog+`.querySelectorAll("[data-decimal]")[%d]`, n))
	p.until("savol yopildi", `!`+askDialog)
}

// Buferdan qöyilgan "50,000" ikki xil öqiladi (O42): jadvalning özidan bilinmasa söraladi, jimgina 50 yozilmaydi.
func TestUI_PasteAmbiguousNumber(t *testing.T) {
	a := startApp(t)
	a.seed()
	for _, lang := range []string{"en", "uz-Cyrl"} {
		t.Run(lang, func(t *testing.T) {
			p := newPage(t, a.url)
			p.expectError("400")
			p.open("/")
			p.do(`localStorage.setItem("irmoq_lang", ` + js(lang) + `)`)
			p.open("/#/document/Sale/new")
			p.until("forma", secCell("Sale", 0, "quantity"))
			rows := func(want string) {
				t.Helper()
				got := p.str(`(() => { const s = metaOf("documents", "Sale").sections[0].fields, q = s.findIndex((f) => f.name === "quantity"), pr = s.findIndex((f) => f.name === "price");
				  const v = (tr, k) => decNorm(normNum(tr.children[k + 1].querySelector("input:not([type=hidden])").value));
				  return [...document.querySelectorAll("main .grid.edit tbody tr")].map((tr) => v(tr, q) + "x" + v(tr, pr)).join(" "); })()`)
				if got != want {
					t.Errorf("qatorlar: %q, kutilgan %q", got, want)
				}
			}
			before := p.str(`String(document.querySelectorAll("main .grid.edit tbody tr").length)`)

			// Voz keçiş: Escape - jadval özgarmaydi, xato ham yöq.
			p.paste("item\tquantity\tprice\nOlma\t2\t50,000\nOlma\t3\t12,000\n")
			p.asked("50,000", "50000", "50")
			p.screenshot(lang)
			p.key("Escape", 27)
			p.until("savol yopildi", `!`+askDialog)
			p.do(`new Promise((r) => setTimeout(r, 300))`) // ortiqça sörov ketsa, javobi kelib ulgursin
			if after := p.str(`String(document.querySelectorAll("main .grid.edit tbody tr").length)`); after != before || p.str(`String(!!document.querySelector("main .alert.err"))`) != "false" {
				t.Errorf("voz keçilgandan keyin qatorlar: %s, avval %s", after, before)
			}

			p.paste("item\tquantity\tprice\nOlma\t2\t50,000\nOlma\t3\t12,000\n")
			p.asked("50,000", "50000", "50")
			p.answer(0)
			p.until("ikki qator", `document.querySelectorAll("main .grid.edit tbody tr").length === 2`)
			rows("2x50000 3x12000")

			// Tiyinli son bor - savolsiz.
			p.paste("item\tquantity\tprice\nOlma\t4\t70,000\nOlma\t5\t12.50\n")
			p.until("yana ikki qator", `document.querySelectorAll("main .grid.edit tbody tr").length === 4 || `+askDialog)
			rows("2x50000 3x12000 4x70000 5x12.5")

			// Vergul - kasr.
			p.paste("item\tquantity\tprice\nOlma\t1,250\t9\n")
			p.asked("1,250", "1250", map[string]string{"en": "1.25", "uz-Cyrl": "1,25"}[lang])
			p.answer(1)
			p.until("beşinçi qator", `document.querySelectorAll("main .grid.edit tbody tr").length === 5`)
			rows("2x50000 3x12000 4x70000 5x12.5 1.25x9")
		})
	}
}

// CSV importi: tekşiruvda berilgan javob yuklaşda ham işlatiladi, qayta tekşiruv qaytadan söraydi; savoldagi Escape
// import oynasini yopmaydi.
func TestUI_ImportAmbiguousNumber(t *testing.T) {
	a := startApp(t)
	a.create("/catalogs/Units", map[string]any{"title": "dona"})
	p := newPage(t, a.url)
	p.expectError("400")
	p.open("/#/catalog/Items")
	p.click("yana", `document.querySelector("main .cmd-more summary")`)
	p.click("import", byText("main button", `t("import.from_excel")`))
	p.until("fayl maydoni", `document.querySelector(".overlay input[type=file]")`)
	p.do(`(() => { const dt = new DataTransfer(); dt.items.add(new File(["title,unit,price\nAnor,dona,\"50,000\"\n"], "narx.csv", { type: "text/csv" }));
	  const f = document.querySelector(".overlay input[type=file]"); f.files = dt.files; f.dispatchEvent(new Event("change")); })()`)
	check, run := byText(".overlay button", `t("import.check")`), byText(".overlay button", `t("import.run")`)
	p.until("jadval", check)
	p.click("tekşiriş", check)
	p.asked("50,000", "50000", "50")
	p.key("Escape", 27)
	p.until("faqat savol yopildi", `!`+askDialog+` && `+check+` && !document.querySelector(".overlay .alert")`)
	for range 2 {
		p.click("tekşiriş", check)
		p.asked("50,000", "50000", "50")
		p.answer(0)
		p.until("xatosiz", `document.querySelector(".overlay .alert.info")`)
		p.do(`document.querySelector(".overlay .alert.info").remove()`)
	}
	p.click("yuklaş", run)
	p.until("yuklandi", `!document.querySelector(".overlay") || `+askDialog)
	if p.str(`String(!!`+askDialog+`)`) != "false" {
		t.Fatal("yuklaşda yana söraldi")
	}
	var list []map[string]any
	a.call("GET", "/catalogs/Items", nil, &list)
	if len(list) != 1 || list[0]["price"] != "50000.00" {
		t.Errorf("yozilgan: %v", list)
	}
}

// «Tekşiriş»dagi javob faqat öşa qatorlarniki: ustun mosligi özgarsa «Yuklaş» yangi son haqida qaytadan söraydi.
func TestUI_ImportRemappedColumnAsksAgain(t *testing.T) {
	a := startApp(t)
	a.create("/catalogs/Units", map[string]any{"title": "dona"})
	p := newPage(t, a.url)
	p.expectError("400")
	p.open("/#/catalog/Items")
	p.click("yana", `document.querySelector("main .cmd-more summary")`)
	p.click("import", byText("main button", `t("import.from_excel")`))
	p.until("fayl maydoni", `document.querySelector(".overlay input[type=file]")`)
	p.do(`(() => { const dt = new DataTransfer(); dt.items.add(new File(["title,unit,price,narx2\nAnor,dona,\"5,000\",\"60,000\"\n"], "narx.csv", { type: "text/csv" }));
	  const f = document.querySelector(".overlay input[type=file]"); f.files = dt.files; f.dispatchEvent(new Event("change")); })()`)
	check, run := byText(".overlay button", `t("import.check")`), byText(".overlay button", `t("import.run")`)
	p.until("jadval", check)
	p.click("tekşiriş", check)
	p.asked("5,000", "5000", "5")
	p.answer(1)
	p.until("xatosiz", `document.querySelector(".overlay .alert.info")`)
	p.do(`(() => { const s = [...document.querySelectorAll(".overlay select")].find((s) => s.value === "2"); s.value = "3"; s.dispatchEvent(new Event("change", { bubbles: true })); })()`)
	p.click("yuklaş", run)
	p.asked("60,000", "60000", "60")
	p.answer(0)
	p.until("yuklandi", `!document.querySelector(".overlay")`)
	var list []map[string]any
	a.call("GET", "/catalogs/Items", nil, &list)
	if len(list) != 1 || list[0]["price"] != "60000.00" {
		t.Errorf("yozilgan: %v", list)
	}
}
