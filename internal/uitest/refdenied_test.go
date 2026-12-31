package uitest

import (
	"os"
	"path/filepath"
	"testing"
)

// deniedSchema - Bill hujjati: hamma havola maydoni ixtiyoriy, Clerk esa faqat hujjatning özini öqiydi va yozadi.
var deniedSchema = map[string]string{
	"documents/bill.yaml": `kind: document
name: Bill
synonyms: {ru: "Счёт", uz-Cyrl: "Ҳисоб-фактура", uz-Latn: "Hisob-faktura", en: "Bill"}
numbering: {prefix: "B-", length: 4}
header:
  - {name: note, type: string, length: 60, optional: true}
  - {name: partner, type: ref, ref: Catalog.Counterparties, optional: true}
  - {name: account, type: ref, ref: ChartOfAccounts.Main, optional: true}
  - {name: base, type: ref, ref: Document.Receipt, optional: true}
tabular_sections:
  rows:
    - {name: account, type: ref, ref: ChartOfAccounts.Main, optional: true}
    - {name: text, type: string, length: 60, optional: true}
`,
	"roles/clerk.yaml": "kind: role\nname: Clerk\npermissions:\n  documents:\n    Bill: [read, write]\n",
}

func deniedApp(t *testing.T, extra map[string]string) *app {
	return startAppWith(t, func(dir string) {
		for _, files := range []map[string]string{deniedSchema, extra} {
			for name, text := range files {
				if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
}

type billDoc struct {
	Header   map[string]any              `json:"header"`
	Sections map[string][]map[string]any `json:"sections"`
}

// O56a: tanlov röyxatini öqiş huquqi yöq odam boşqa maydonni özgartirib saqlasa, havola qiymatlari yöqolmaydi. Röyxat
// tarmoq xatosi sabab kelmaganda ham şunday (administratorda).
func TestUI_DeniedRefKeepsValue(t *testing.T) {
	a := deniedApp(t, nil)
	r := a.seed()
	var accounts []struct{ ID, Code string }
	a.call("GET", "/charts/Main", nil, &accounts)
	acc := ""
	for _, x := range accounts {
		if x.Code == "9410" {
			acc = x.ID
		}
	}
	base := a.receiptID(r, "1", false)
	bill := func() string {
		return a.create("/documents/Bill", map[string]any{
			"header":   map[string]any{"note": "eski", "partner": r.partner, "account": acc, "base": base},
			"sections": map[string]any{"rows": []any{map[string]any{"account": acc, "text": "qator"}}}})
	}
	ids := map[string]string{"clerk": bill(), "boss": bill()}
	tokens := a.users([][2]string{{"boss", "admin"}, {"clerk", "Clerk"}})

	for _, who := range []string{"clerk", "boss"} {
		p := newPage(t, a.url)
		p.expectError("401", "403", "ERR_FAILED", "Failed to load")
		p.open("/")
		p.do(`(localStorage.setItem("irmoq_token", ` + js(tokens[who]) + `), localStorage.setItem("irmoq_lang", "uz-Cyrl"))`)
		p.open("/?x#/")
		if who == "boss" { // huquq bor, lekin hujjatlar röyxati yetib kelmaydi
			p.do(`(() => { const real = window.fetch; window.fetch = (u, o) => /documents\/Receipt\?sort=/.test(String(u)) ? Promise.reject(new TypeError("tarmoq")) : real(u, o); })()`)
		}
		p.do(`(location.hash = "#/document/Bill/` + ids[who] + `", null)`)
		p.until(who+": forma", `document.querySelector("main form, main .form-grid") && document.querySelector("main [data-cmd=save]")`)
		p.settle()
		p.do(`(() => { const i = [...document.querySelectorAll("main input[type=text]")].find((x) => x.value === "eski"); i.value = "yangi"; i.dispatchEvent(new Event("input", { bubbles: true })); })()`)
		p.do(`document.querySelector("main [data-cmd=save]").click()`)
		var got billDoc
		for range 50 {
			a.as(tokens["boss"], "/documents/Bill/"+ids[who], &got)
			if got.Header["note"] == "yangi" {
				break
			}
			p.settle()
		}
		if got.Header["note"] != "yangi" {
			t.Errorf("%s: saqlanmadi: %s", who, p.str(`document.querySelector("main").innerText.slice(0, 600)`))
			continue
		}
		for f, want := range map[string]string{"partner": r.partner, "account": acc, "base": base} {
			if got.Header[f] != want {
				t.Errorf("%s: %s = %v, kutilgan %s", who, f, got.Header[f], want)
			}
		}
		if rows := got.Sections["rows"]; len(rows) != 1 || rows[0]["account"] != acc {
			t.Errorf("%s: qatorlar %v, hisob %s kutilgan", who, rows, acc)
		}
	}
}

// O56b: maʼlumotnomani öqiş huquqi yöq odamda `where:` bor jurnal oçiladi va şart saqlanadi (şartga mos kelmagan hujjat
// körinmaydi); hisoblar rejasiga huquqi yöq odamda provodkalar aylanmasi oçiladi, hisob örnida qisqa ID.
func TestUI_DeniedRefPages(t *testing.T) {
	a := deniedApp(t, map[string]string{
		"zz_big.yaml":      "kind: journal\nname: Big\ndocuments: [Bill]\nwhere:\n  partner: {tin: \"123456789\"}\nfilters: [partner]\ncolumns: [note, partner]\n",
		"roles/clerk.yaml": "kind: role\nname: Clerk\npermissions:\n  documents:\n    Bill: [read, write]\n  accounting_registers:\n    Journal: [read]\n",
	})
	r := a.seed()
	a.receiptID(r, "10", true)
	other := a.create("/catalogs/Counterparties", map[string]any{"title": "Boşqa", "tin": "987654321"})
	for note, partner := range map[string]string{"mos": r.partner, "begona": other} {
		a.create("/documents/Bill", map[string]any{"header": map[string]any{"note": note, "partner": partner}})
	}
	tokens := a.users([][2]string{{"boss", "admin"}, {"clerk", "Clerk"}})
	for _, who := range []string{"boss", "clerk"} {
		p := newPage(t, a.url)
		p.expectError("401")
		p.open("/")
		p.do(`(localStorage.setItem("irmoq_token", ` + js(tokens[who]) + `), localStorage.setItem("irmoq_lang", "uz-Cyrl"))`)
		p.open("/?x#/journal/Big")
		p.until(who+": jurnal", `document.querySelector("main .journal-grid")`)
		if got := p.str(`[...document.querySelectorAll("main .journal-grid tbody tr")].map((tr) => /mos|begona/.exec(tr.textContent)?.[0]).join()`); got != "mos" {
			t.Errorf("%s: jurnalda %q, faqat \"mos\" kutilgan", who, got)
		}
		p.open("/?y#/turnover/Journal")
		p.until(who+": aylanma", `document.querySelectorAll("main table.grid tbody tr").length === 2 && document.querySelector("main").textContent.replace(/\s/g, "").includes("40000")`)
		byCode := p.str(`String(document.querySelector("main table.grid tbody").textContent.includes("6010"))`)
		if byCode != map[string]string{"boss": "true", "clerk": "false"}[who] {
			t.Errorf("%s: hisob kodi körinadi: %s", who, byCode)
		}
		// Yangi hujjat: jurnaldan oçilgan forma ham xatosiz.
		p.open("/?z#/journal/Big")
		p.until(who+": jurnal", `document.querySelector("main .journal-grid")`)
		p.do(`document.querySelector('main [data-cmd="create:Bill"], main [data-cmd=create]').click()`)
		p.until(who+": yangi hujjat", `document.querySelector("main [data-cmd=save]") && !document.querySelector("main .alert.err")`)
	}
}

// O56c: öçiq opsiya yaşirgan, lekin öqiş huquqi bor hisoblar rejasi va maʼlumotnomada kod va nom körinadi, tanlov işlaydi.
func TestUI_FeatureHiddenRefLabels(t *testing.T) {
	a := deniedApp(t, map[string]string{
		"constants/zz.yaml": "kind: constants\nconstants:\n  - name: use_refs\n    type: bool\n    default: false\n    feature:\n      group: {ru: \"X\"}\n      hides: [ChartOfAccounts.Main, Catalog.Counterparties]\n",
	})
	r := a.seed()
	a.receiptID(r, "10", true)
	var accounts []struct{ ID, Code string }
	a.call("GET", "/charts/Main", nil, &accounts)
	acc := accounts[len(accounts)-1]
	id := a.create("/documents/Bill", map[string]any{"header": map[string]any{"note": "n", "partner": r.partner, "account": acc.ID}})
	p := newPage(t, a.url)
	p.open("/?x#/ledger/Journal")
	p.until("hisob kodi", `/6010/.test(document.querySelector("main table.grid tbody")?.textContent || "")`)
	p.open("/?y#/document/Bill")
	p.until("röyxatda nom va kod", `((x) => x.includes("Bozor MCHJ") && x.includes(`+js(acc.Code)+`))(document.querySelector("main tbody")?.textContent || "")`)
	p.open("/?z#/document/Bill/" + id)
	p.until("formada nom va kod", `document.querySelector("main .ref-text")?.value === "Bozor MCHJ" && !document.querySelector("main .ref-text").disabled &&
		[...document.querySelectorAll("main select")].some((s) => s.options.length > 3 && s.selectedOptions[0].textContent.startsWith(`+js(acc.Code)+`))`)
}
