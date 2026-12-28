package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeJournal - namuna sxemasiga test jurnalini qöşadi.
func writeJournal(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "zz_"+name+".yaml"), []byte("kind: journal\nname: "+name+"\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// stockNonNegative - `non_negative` yozilmagan registrda kirimni bekor qilişga eski tösiq qoladi (AGENTS 57).
func stockNonNegative(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "registers", "stock.yaml")
	b, err := os.ReadFile(path)
	if err == nil {
		err = os.WriteFile(path, []byte(strings.Replace(string(b), "  - name: quantity", "  - name: quantity\n    non_negative: true", 1)), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// Jurnalda öçirişga belgilangan hujjat (2026-12-28): hujjat röyxatidagidek qator çizilgan holda joyida qoladi, menyuda
// belgini olib taşlaş çiqadi, «Belgilanganlarni körsatiş» ikkalasida bitta sozlama, pastdagi jamiga qöşilmaydi.
func TestUI_JournalMarkedRow(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		stockNonNegative(t, dir)
		writeJournal(t, dir, "WithTotals", "documents: [Receipt, Sale]\nperiod: all\nsummary: {register: Stock, resource: quantity}\n")
		writeJournal(t, dir, "Plain", "documents: [Receipt]\n")
	})
	r := a.seed()
	receipt := func(at, qty string) string {
		id := a.create("/documents/Receipt", map[string]any{"header": map[string]any{"supplier": r.partner, "date": at},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": qty, "price": "4000.00"}}}})
		a.call("POST", "/documents/Receipt/"+id+"/post", map[string]any{}, nil)
		return id
	}
	receipt("2026-01-10T09:00:00Z", "10")
	receipt("2026-01-11T09:00:00Z", "7")

	p := newPage(t, a.url)
	rows := func(cls string) string {
		return `document.querySelectorAll("main .grid tbody tr` + cls + `").length`
	}
	first := `[...document.querySelectorAll("main .grid tbody tr")].find((e) => e.textContent.includes("10.01.2026"))`
	item := func(key string) string { return byText(`[role=menuitem]`, `t(`+js(key)+`)`) }
	total := func(want string) string {
		return `[...document.querySelectorAll("main .jsum-cell b")].map((e) => parseFloat(e.textContent.replace(/\s/g, "").replace(",", "."))).join() === ` + js(want)
	}

	p.open("/#/journal/WithTotals")
	p.until("ikki kirim va jami 17", rows("")+` === 2 && `+total("0,17,0,17"))
	p.click("qator menyusi", first+`.querySelector(".row-act-btn")`)
	p.click("belgilaş", item("deletion.mark"))
	p.until("qator çizilgan holda joyida qoldi", rows("")+` === 2 && `+rows(".deleted")+` === 1 && `+first+`.classList.contains("deleted")`)
	p.until("çizilgan va ✕ belgili", `getComputedStyle(`+first+`.cells[1]).textDecorationLine === "line-through" && `+first+`.cells[0].textContent.includes("✕")`)
	p.until("belgilangani jamida yöq", total("0,7,0,7"))
	p.screenshot("marked")

	// Tanlov ikkala röyxatda bitta: jurnalda yaşirilsa, hujjat röyxati va ikkinçi jurnalda ham yaşirin.
	toggle := `document.querySelector("main .cmd-more .toggle input")`
	p.click("yana", `document.querySelector("main .cmd-more summary")`)
	p.click("belgilanganlarni yaşiriş", toggle)
	p.until("jurnalda yaşirildi", rows("")+` === 1 && !`+toggle+`.checked`)
	for _, path := range []string{"/#/document/Receipt", "/#/journal/Plain"} {
		p.open(path)
		p.until(path+": yaşirin", `location.hash === `+js(path[1:])+` && `+rows("")+` === 1 && !!`+toggle+` && !`+toggle+`.checked`)
	}
	p.click("yana", `document.querySelector("main .cmd-more summary")`)
	p.click("belgilanganlarni körsatiş", toggle)
	p.until("davrsiz jurnalda ham çizilgan qator", rows("")+` === 2 && `+rows(".deleted")+` === 1`)
	p.open("/#/journal/WithTotals")
	p.until("birinçi jurnalda ham qaytdi", rows("")+` === 2 && `+rows(".deleted")+` === 1`)

	p.click("çizilgan qator menyusi", first+`.querySelector(".row-act-btn")`)
	p.until("ötkaziş yöq", item("deletion.unmark")+` && !`+item("deletion.mark")+` && !`+item("doc.post_action"))
	p.click("belgini olib taşlaş", item("deletion.unmark"))
	p.until("qator oddiy holatga qaytdi", rows("")+` === 2 && `+rows(".deleted")+` === 0`)
}
