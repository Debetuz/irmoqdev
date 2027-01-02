package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Xato xabarlari (0.58): körinadigan matn sinonim va nomlar bilan, texnik matn va kod «Batafsil» ostida, forma xato
// maydonni belgilab unga ötadi. Sxema demo ustiga qöşiladi: pul joyi, manfiy bölmaydigan qoldiq, çiqim hujjati (kassa ekrani bilan).
var errSchema = map[string]string{
	"catalogs/moneyplaces.yaml": `kind: catalog
name: MoneyPlaces
synonyms: {ru: "Места денег", uz-Cyrl: "Пул жойлари", uz-Latn: "Pul joylari", en: "Money places"}
attributes:
  - {name: title, type: string, length: 40, synonyms: {ru: "Наименование", uz-Cyrl: "Номи", uz-Latn: "Nomi", en: "Name"}}
  - {name: code, type: string, length: 5, optional: true, required_when: [{field: kind, equals: bank}], synonyms: {ru: "Код", uz-Cyrl: "Код", uz-Latn: "Kod", en: "Code"}}
  - {name: kind, type: enum, values: [bank, cash], optional: true, synonyms: {ru: "Вид", uz-Cyrl: "Тури", uz-Latn: "Turi", en: "Kind"}}
  - {name: about, type: string, format: richtext, length: 20, optional: true, synonyms: {ru: "Описание", uz-Cyrl: "Тавсиф", uz-Latn: "Tavsif", en: "Description"}}
indexes:
  - {fields: [title], unique: true}
`,
	"registers/moneyledger.yaml": `kind: register
name: MoneyLedger
synonyms: {ru: "Деньги", uz-Cyrl: "Пул", uz-Latn: "Pul", en: "Money"}
type: balance
dimensions:
  - {name: place, type: ref, ref: Catalog.MoneyPlaces, synonyms: {ru: "Касса / счёт", uz-Cyrl: "Касса / ҳисоб", uz-Latn: "Kassa / hisob", en: "Cash / account"}}
lock_order: [place]
resources:
  - {name: amount, type: decimal, precision: 18, scale: 2, non_negative: true, synonyms: {ru: "Сумма", uz-Cyrl: "Сумма", uz-Latn: "Summa", en: "Amount"}}
sequence: true
`,
	"documents/cashin.yaml": `kind: document
name: CashIn
synonyms: {ru: "Приход денег", uz-Cyrl: "Пул кирими", uz-Latn: "Pul kirimi", en: "Money receipt"}
numbering: {prefix: "IN-", length: 4}
header:
  - {name: place, type: ref, ref: Catalog.MoneyPlaces, synonyms: {ru: "Касса / счёт", uz-Cyrl: "Касса / ҳисоб", uz-Latn: "Kassa / hisob", en: "Cash / account"}}
  - {name: amount, type: decimal, precision: 18, scale: 2, synonyms: {ru: "Сумма", uz-Cyrl: "Сумма", uz-Latn: "Summa", en: "Amount"}}
  - {name: basis, type: string, optional: true, synonyms: {ru: "Основание", uz-Cyrl: "Асос", uz-Latn: "Asos", en: "Basis"}}
post_registers: [MoneyLedger]
script_inline: |
  movements.MoneyLedger.add({movement_kind: "receipt", place: header.place, amount: decimal(header.amount)})
`,
	"documents/cashout.yaml": `kind: document
name: CashOut
synonyms: {ru: "Расход денег", uz-Cyrl: "Пул чиқими", uz-Latn: "Pul çiqimi", en: "Money payment"}
section_synonyms:
  goods: {ru: "Товары", uz-Cyrl: "Товарлар", uz-Latn: "Tovarlar", en: "Goods"}
numbering: {prefix: "OUT-", length: 4}
header:
  - {name: note, type: string, length: 60, optional: true, synonyms: {ru: "Комментарий", uz-Cyrl: "Изоҳ", uz-Latn: "Izoh", en: "Note"}}
  - {name: place, type: ref, ref: Catalog.MoneyPlaces, synonyms: {ru: "Касса / счёт", uz-Cyrl: "Касса / ҳисоб", uz-Latn: "Kassa / hisob", en: "Cash / account"}}
  - {name: amount, type: decimal, precision: 18, scale: 2, synonyms: {ru: "Сумма", uz-Cyrl: "Сумма", uz-Latn: "Summa", en: "Amount"}}
tabular_sections:
  goods:
    - {name: item, type: ref, ref: Catalog.Items, synonyms: {ru: "Товар", uz-Cyrl: "Товар", uz-Latn: "Tovar", en: "Item"}}
    - {name: quantity, type: decimal, precision: 18, scale: 3, synonyms: {ru: "Количество", uz-Cyrl: "Миқдор", uz-Latn: "Miqdor", en: "Quantity"}}
    - {name: total, type: decimal, precision: 18, scale: 2, formula: "quantity * 500", synonyms: {ru: "Всего", uz-Cyrl: "Жами", uz-Latn: "Jami", en: "Total"}}
pos: {section: goods, item: item, quantity: quantity, amount: total, payments: [amount], head: [place]}
form:
  layout:
    - pages: tabs
      items:
        - page: main
          items: [{field: note}, {section: goods}]
        - page: extra
          items: [{field: place}, {field: amount}]
post_registers: [MoneyLedger]
script_inline: |
  if header.note == "stop" {
      reject("Muallif matni: UUID emas, posting: ham emas")
  }
  movements.MoneyLedger.add({movement_kind: "expense", place: header.place, amount: decimal(header.amount)})
`,
}

// Balansdan taşqari hisobli kiçik reja: provodka tomonlari xatosi uçun (entry_sides).
func init() {
	errSchema["charts/offbook.yaml"] = `kind: chart_of_accounts
name: OffBook
accounts:
  - {name: cash, code: "5010", title: Kassa}
  - {name: leased, code: "001", title: Ijaradagi mulk, off_balance: true}
`
	errSchema["accounting_registers/offbook.yaml"] = `kind: accounting_register
name: OffBook
chart: OffBook
resources:
  - {name: amount, type: decimal, precision: 18, scale: 2}
`
	errSchema["documents/offentry.yaml"] = `kind: document
name: OffEntry
synonyms: {ru: "Операция", uz-Cyrl: "Операция", uz-Latn: "Operatsiya", en: "Entry"}
header:
  - {name: debit, type: ref, ref: ChartOfAccounts.OffBook, optional: true}
  - {name: credit, type: ref, ref: ChartOfAccounts.OffBook, optional: true}
post_ledgers: [OffBook]
script_inline: |
  entries.OffBook.add({debit: header.debit, credit: header.credit, amount: decimal("10")})
`
}

func errApp(t *testing.T) *app { return errAppWith(t, nil) }

// errAppWith - errApp, fayllardan bir qismi boşqa matn bilan.
func errAppWith(t *testing.T, change map[string]string) *app {
	return startAppWith(t, func(dir string) {
		for name, text := range errSchema {
			if v, ok := change[name]; ok {
				text = v
			}
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// rawText - foydalanuvçi matnida bölmasligi kerak bölgan texnik bölaklar.
var rawText = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}|posting:|document:|non_negative|header|maydoni "|E-[0-9A-Z]{6}|MoneyLedger|MoneyPlaces|CashOut|CashIn|HTTP \d|…[0-9a-f]{8}|undefined|\{[a-z]+\}`)

// Har xato turi haqiqiy server javobi bilan, 4 tilda: matn oddiy tilda, texnik matn va kod yöqolmagan.
func TestUI_ErrorTexts(t *testing.T) {
	a := errApp(t)
	r := a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	in := a.create("/documents/CashIn", map[string]any{"header": map[string]any{"place": bank, "amount": "1000", "date": "2026-03-01T10:00:00Z"}})
	a.call("POST", "/documents/CashIn/"+in+"/post", map[string]any{}, nil)
	out := func(amount, note, date string) string {
		t.Helper()
		return a.create("/documents/CashOut", map[string]any{"header": map[string]any{"place": bank, "amount": amount, "note": note, "date": date},
			"sections": map[string]any{"goods": []any{map[string]any{"item": r.item, "quantity": "1"}}}})
	}
	spent := out("400", "", "2026-03-02T10:00:00Z")
	a.call("POST", "/documents/CashOut/"+spent+"/post", map[string]any{}, nil)
	over := out("76000600", "", "2026-03-03T10:00:00Z")
	stop := out("1", "stop", "2026-03-03T10:00:00Z")
	old := out("1", "", "2026-01-15T10:00:00Z")
	a.create("/documents/CashIn", map[string]any{"header": map[string]any{"place": bank, "amount": "1", "date": "2026-03-04T10:00:00Z", "basis": strings.Repeat("a", 32768)}})
	a.call("PUT", "/settings/lock-date", map[string]any{"date": "2026-01-31"}, nil)

	var chart []struct{ ID, Code string }
	a.call("GET", "/charts/OffBook", nil, &chart)
	acc := map[string]string{}
	for _, c := range chart {
		acc[c.Code] = c.ID
	}
	entry := func(debit, credit string) string {
		t.Helper()
		h := map[string]any{"date": "2026-03-04T10:00:00Z"}
		if debit != "" {
			h["debit"] = acc[debit]
		}
		if credit != "" {
			h["credit"] = acc[credit]
		}
		return "/documents/OffEntry/" + a.create("/documents/OffEntry", map[string]any{"header": h}) + "/post"
	}
	a.call("POST", entry("001", ""), map[string]any{}, nil)
	head := map[string]any{"place": bank, "amount": "1"}
	goods := func(rows ...any) map[string]any { return map[string]any{"goods": rows} }
	okRow := map[string]any{"item": r.item, "quantity": "1"}
	cases := []struct {
		name, method, path string
		body               any
		want               string // uz-Cyrl; böş - faqat umumiy tekşiruv
		tech               string // «Batafsil»dagi bölak
	}{
		{"yetişmovçilik", "POST", "/documents/CashOut/" + over + "/post", map[string]any{}, "«Asosiy bank hisobi»да етмайди: Сумма, етишмаяпти 76 000 000", "non_negative"},
		{"sarlavha maydoni", "POST", "/documents/CashOut", map[string]any{"header": map[string]any{"amount": "1"}}, "«Касса / ҳисоб» майдони тўлдирилмаган", `header maydoni "place" berilmagan`},
		{"qator maydoni", "POST", "/documents/CashOut", map[string]any{"header": head, "sections": goods(okRow, okRow, map[string]any{"item": r.item})}, "«Товарлар» жадвали, 3-қатор: «Миқдор» тўлдирилмаган", `maydon "quantity" berilmagan`},
		{"notögri son", "POST", "/documents/CashOut", map[string]any{"header": head, "sections": goods(map[string]any{"item": r.item, "quantity": "abc"})}, "«Товарлар» жадвали, 1-қатор: «Миқдор» майдонидаги қиймат нотўғри", "quantity"},
		{"yöq yozuvga havola", "POST", "/documents/CashOut", map[string]any{"header": map[string]any{"place": "01900000-0000-7000-8000-000000000001", "amount": "1"}}, "«Касса / ҳисоб» майдонида танланган элемент топилмади, бошқасини танланг", "01900000-0000-7000-8000-000000000001"},
		{"maʼlumotnoma maydoni", "POST", "/catalogs/MoneyPlaces", map[string]any{"code": "1"}, "«Номи» майдони тўлдирилмаган", `maydon "title" berilmagan`},
		{"uzun matn", "POST", "/catalogs/MoneyPlaces", map[string]any{"title": "x", "about": strings.Repeat("a", 21)}, "«Тавсиф» майдонидаги матн жуда узун: кўпи билан 20 та белги", "about"},
		{"şartli majburiy", "POST", "/catalogs/MoneyPlaces", map[string]any{"title": "x", "kind": "bank"}, "«Код» майдони тўлдирилмаган", "code"},
		{"takror qiymat", "POST", "/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"}, "Қиймат бошқа ёзувда банд: Номи «Asosiy bank hisobi»", ""},
		{"keyingi hujjat", "POST", "/documents/CashIn/" + in + "/unpost", nil, "Бу ҳужжатга «Пул чиқими № OUT-2026-0001 02.03.2026 10:00» таянади. Аввал унинг ўтказилишини бекор қилинг", ""},
		{"yopilgan davr", "POST", "/documents/CashOut/" + old + "/post", map[string]any{}, "Давр 31.01.2026 гача (шу кун ҳам) ёпилган, ҳужжат санаси 15.01.2026", ""},
		{"sörov matni", "POST", "/query", map[string]any{"query": "SELECT x FROM"}, "Сўров матнида хато: 1-қатор", ""},
		{"Excel katagi", "GET", "/documents/CashIn?format=xlsx&lang=uz-Cyrl", nil, "«Асос» устуни, варақнинг 3-қатори: матн Excel катагига сиғмайди (кўпи билан 32 767 та белги). Уни қисқартиринг", "32767"},
		{"hisob kodi", "POST", "/charts/Main", map[string]any{"code": "4010", "name": "x", "title": "x", "account_type": "active"}, "4010 кодли ҳисоб аллақачон мавжуд", "4010"},
		{"notögri sörov", "POST", "/documents/CashOut", map[string]any{"header": map[string]any{"yoq": "1"}}, "Амални бажариб бўлмади, сабаби «Батафсил» остида", "yoq"},
		{"parol", "POST", "/users", map[string]any{"name": "x", "password": "123"}, "Парол 8 тадан 72 тагача белгидан иборат бўлиши керак", "72"},
		{"topilmadi", "GET", "/documents/CashOut/01900000-0000-7000-8000-000000000001", nil, "Топилмади", ""},
		{"provodka: aralaş", "POST", entry("5010", "001"), map[string]any{}, "5010 - баланс ҳисоби, 001 эса балансдан ташқари", ""},
		{"provodka: bir tomon", "POST", entry("", "5010"), map[string]any{}, "5010 ҳисоби учун иккинчи ҳисоб танланмаган", ""},
		{"provodka: hisob yöq", "POST", entry("", ""), map[string]any{}, "Проводкада ҳисоб танланмаган", ""},
		{"reject", "POST", "/documents/CashOut/" + stop + "/post", map[string]any{}, "Muallif matni: UUID emas, posting: ham emas", ""},
	}
	p := newPage(t, a.url)
	p.expectError("400", "404", "409", "422")
	for _, lang := range []string{"ru", "uz-Cyrl", "uz-Latn", "en"} {
		p.open("/#/document/CashOut")
		if err := p.eval(fmt.Sprintf(`localStorage.setItem("irmoq_lang", %s)`, js(lang)), nil); err != nil {
			t.Fatal(err)
		}
		p.open("/#/document/CashOut")
		p.until("til "+lang, fmt.Sprintf(`i18n.lang === %s && state.meta`, js(lang)))
		for _, c := range cases {
			body := "undefined"
			if c.body != nil {
				body = js(c.body)
			}
			var got struct{ Text, Tech, Code string }
			if err := p.eval(fmt.Sprintf(`(async () => { try { await api(%s, "/api/v1" + %s, %s); return { Text: "xato yöq" }; } catch (e) {
			  const box = errorBox(e); const d = box.querySelector("details"); const tech = d ? d.querySelector("div").textContent : ""; const open = d && d.open; if (d) d.remove();
			  return { Text: box.textContent, Tech: open ? "OCIQ" : tech, Code: e.incident || "" }; } })()`, js(c.method), js(c.path), body), &got); err != nil {
				t.Fatal(c.name, err)
			}
			if lang == "uz-Cyrl" {
				t.Logf("%s: %s", c.name, got.Text)
				if c.want != "" && !strings.HasPrefix(strings.ReplaceAll(got.Text, "\u00a0", " "), c.want) {
					t.Errorf("%s: %q, kutilgan %q", c.name, got.Text, c.want)
				}
			}
			if got.Text == "" || got.Text == "xato yöq" || c.name != "reject" && rawText.MatchString(got.Text) {
				t.Errorf("%s, %s: matnda texnik bölak: %q", lang, c.name, got.Text)
			}
			if !strings.Contains(got.Tech, c.tech) || got.Code != "" && !strings.Contains(got.Tech, got.Code) || got.Tech == "" {
				t.Errorf("%s, %s: «Batafsil»da texnik matn yoki kod yöq: %q (%s)", lang, c.name, got.Tech, got.Code)
			}
		}
		// Barça xato kodlari: server qanday matn yubormasin, u körinadigan qismga tuşmaydi.
		var bad []string
		if err := p.eval(`(async () => { const out = [];
		  const codes = ["", "yangi_kod", ...Object.keys(i18n.cat).filter((k) => k.startsWith("err.")).map((k) => k.slice(4))];
		  if (codes.length < 40) out.push("kodlar topilmadi: " + codes.length);
		  for (const code of codes) for (const info of [null, { restricted: true }]) { if (code === "rejected") continue;
		    const e = await apiError({ code, error: "posting: CashOut 01900000-0000-7000-8000-000000000001: header non_negative", incident: "E-ABC123", info }, 400);
		    const tech = (e.tech || []).join(" ");
		    if (/posting|CashOut|0190|header|non_neg|E-ABC/.test(e.message) || !e.message) out.push(code + ": " + e.message);
		    if (!tech.includes("E-ABC123") || tech.includes("posting") !== !info) out.push(code + " tech: " + tech);
		  } return out; })()`, &bad); err != nil {
			t.Fatal(err)
		}
		if len(bad) > 0 {
			t.Errorf("%s: %s", lang, strings.Join(bad, "\n"))
		}
	}
}

// Ötkazilgan hujjat tahriri rad etildi yoki javobi kelmadi (0.63): formada hujjatning holati va keyingi qadam foydalanuvçi
// tilida, serverning lotinça matni faqat «Batafsil»da. Javoblar server beradigan şaklda (editFailure, api/doc_edit.go).
func TestUI_EditErrorTexts(t *testing.T) {
	a := errApp(t)
	r := a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	in := a.create("/documents/CashIn", map[string]any{"header": map[string]any{"place": bank, "amount": "1000", "date": "2026-03-01T10:00:00Z"}})
	a.call("POST", "/documents/CashIn/"+in+"/post", map[string]any{}, nil)
	id := a.create("/documents/CashOut", map[string]any{"header": map[string]any{"place": bank, "amount": "400", "date": "2026-03-02T10:00:00Z"},
		"sections": map[string]any{"goods": []any{map[string]any{"item": r.item, "quantity": "1"}}}})
	a.call("POST", "/documents/CashOut/"+id+"/post", map[string]any{}, nil)

	cases := []struct {
		name, code string
		status     int
		info       map[string]any
		want       string // uz-Cyrl
	}{
		{"javob kelmadi", "internal", 500, map[string]any{"commit": "unknown"}, "База жавоб бермади: ўзгариш ёзилган-ёзилмагани номаълум. Ҳужжатни қайта очиб текширинг, текширмасдан қайта сақламанг"},
		{"yozilmadi", "busy", 503, map[string]any{"commit": "rolled_back"}, "Ўзгариш ёзилмади, ҳужжат аввалги ҳолатида. Қайта уриниб кўринг"},
		{"muddat tugadi", "busy", 503, map[string]any{"edit": "retry_or_unpost"}, "Ўзгариш ёзилмади. Бироздан кейин қайта уриниб кўринг; такрорланса, ҳужжат ўтказилишини бекор қилинг, ўзгартиринг ва қайта ўтказинг"},
		{"taşqi tasdiq yöq", "already_posted", 409, map[string]any{"edit": "unpost_first"}, "Ўзгариш ёзилмади: ҳужжатда ташқи тизим тасдиғи йўқ. Ўтказилишини бекор қилинг, ўзгартиринг ва қайта ўтказинг"},
		{"baza band", "busy", 503, nil, "База бошқа амал билан банд"},
	}
	p := newPage(t, a.url)
	p.expectError("500", "503", "409")
	const sent = "tahrir yozilmadi: server matni"
	for _, lang := range []string{"uz-Cyrl", "uz-Latn", "ru", "en"} {
		p.open("/#/document/CashOut")
		p.do(fmt.Sprintf(`localStorage.setItem("irmoq_lang", %s)`, js(lang)))
		p.open("/#/document/CashOut/" + id)
		p.until("til "+lang, fmt.Sprintf(`i18n.lang === %s && dirtyGuard && dirtyGuard.snap !== null`, js(lang)))
		p.do(`(() => { const real = window.fetch; window.fetch = async (u, o) => String(u).endsWith("/repost")
		  ? new Response(JSON.stringify(reply.body), { status: reply.status, headers: { "Content-Type": "application/json" } }) : real(u, o); })()`)
		seen := map[string]string{}
		for _, c := range cases {
			body := map[string]any{"code": c.code, "error": sent, "detail": "document: Document.CashOut " + id, "incident": "E-ABC123"}
			if c.info != nil {
				body["info"] = c.info
			}
			p.do(fmt.Sprintf(`(document.querySelector("main .alert.err")?.remove(), window.reply = { status: %d, body: %s })`, c.status, js(body)))
			p.click(c.name, cmd("post"))
			p.until(c.name, `document.querySelector("main .alert.err .err-text")`)
			got := strings.ReplaceAll(p.str(`document.querySelector("main .alert.err .err-text").textContent`), "\u00a0", " ")
			if lang == "uz-Cyrl" && !strings.HasPrefix(got, c.want) {
				t.Errorf("%s: %q, kutilgan %q", c.name, got, c.want)
			}
			if strings.Contains(got, "server matni") || rawText.MatchString(got) || strings.Contains(got, "errmsg.") {
				t.Errorf("%s, %s: matnda texnik bölak: %q", lang, c.name, got)
			}
			if old := seen[got]; old != "" {
				t.Errorf("%s: %s va %s bir xil: %q", lang, old, c.name, got)
			}
			seen[got] = c.name
			if tech := p.str(`document.querySelector("main .alert.err details div")?.textContent`); !strings.Contains(tech, sent) || !strings.Contains(tech, id) || !strings.Contains(tech, "E-ABC123") {
				t.Errorf("%s, %s: «Batafsil»: %q", lang, c.name, tech)
			}
			p.screenshot(lang, strings.ReplaceAll(c.name, " ", "-"))
		}
	}
}

// Forma xato maydonga ötadi: yopiq vkladka oçiladi, maydon belgilanadi va fokus oladi, tuzatilgaç belgi ketadi.
func TestUI_ErrorMarksField(t *testing.T) {
	a := errApp(t)
	a.seed()
	a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	p := newPage(t, a.url)
	p.expectError("400", "422")
	p.open("/#/document/CashOut/new")
	place := `[...document.querySelectorAll("main .form-page")][1].querySelector(".ref-field")`
	p.until("forma", cell(0, 0))
	p.click("saqlaş", cmd("save"))
	p.until("sabab", `document.querySelector("main .alert.err .err-text")?.textContent.includes(lbl(metaOf("documents", "CashOut").header.find((f) => f.name === "place"))) && document.querySelectorAll("main .field-err").length > 1`)
	p.until("ikkinçi vkladka oçildi va maydon belgilandi", place+`.classList.contains("field-err") && `+place+`.offsetParent && `+place+`.contains(document.activeElement)`)
	p.screenshot("header")
	p.pickRef("kassa", place+`.querySelector("input")`, "Asosiy bank hisobi")
	p.until("belgi ketdi", `!`+place+`.classList.contains("field-err")`)
	p.fill("summa", `[...document.querySelectorAll("main .form-page")][1].querySelectorAll("input:not([type=hidden])")[1]`, "76000000")

	// Tabel qismi: birinçi vkladkadagi qator, raqami bilan.
	p.click("birinçi vkladka", `document.querySelector("main .form-tab")`)
	p.pickRef("tovar", cell(0, 0), "Olma")
	p.click("saqlaş", cmd("save"))
	want := p.str(`lbl(metaOf("documents", "CashOut").sections[0].fields[1])`)
	p.until("qator sababi", `document.querySelector("main .alert.err .err-text")?.textContent.includes(`+js(want)+`)`)
	p.until("katak belgilandi", cell(0, 1)+`.closest("td").classList.contains("field-err") && document.activeElement === `+cell(0, 1))
	p.screenshot("row")
	// Server topgan xato (brauzer tekşiruvidan ötgan): böş qator yuborilmaydi, ekrandagi raqam va katak töğri bölişi kerak.
	p.fill("miqdor", cell(0, 1), "1")
	p.click("saqlaş va ötkaziş", cmd("post"))
	p.until("saqlandi, ötmadi", `!location.hash.endsWith("/new") && document.querySelector("main .alert.err .err-text")?.textContent.startsWith(t("doc.saved_not_posted"))`)
	got := p.str(`document.querySelector("main .alert.err .err-text").textContent`)
	if !strings.Contains(got, "«Asosiy bank hisobi»") || rawText.MatchString(got) {
		t.Errorf("ötkaziş sababi: %q", got)
	}
	p.click("Batafsil", `document.querySelector("main .alert.err details summary")`)
	p.until("texnik matn", `document.querySelector("main .alert.err details[open] div")?.textContent.includes("non_negative")`)
	p.screenshot("post")

	// Server xatosi maʼlumotnoma formasida: şartli majburiylikni (required_when) faqat server tekşiradi.
	p.open("/#/catalog/MoneyPlaces/new")
	p.fill("nomi", field("catalogs", "MoneyPlaces", "title"), "Kassa")
	p.until("tur tanlandi", `(() => { const s = `+field("catalogs", "MoneyPlaces", "kind")+`; if (!s) return false; s.value = "bank"; s.dispatchEvent(new Event("change", { bubbles: true })); return true; })()`)
	p.click("saqlaş", cmd("save"))
	code := field("catalogs", "MoneyPlaces", "code")
	p.until("maʼlumotnoma maydoni", code+`?.classList.contains("field-err") && document.activeElement === `+code+` && getComputedStyle(`+code+`).outlineStyle === "solid"`)
	p.until("sabab", `document.querySelector("main .alert.err .err-text")?.textContent === t("errmsg.required", { label: lbl(metaOf("catalogs", "MoneyPlaces").fields[1]) })`)
	p.screenshot("catalog")
}

// Kassa ekrani va qayta ötkaziş natijasi şu matnlarni işlatadi.
func TestUI_ErrorPosAndRepost(t *testing.T) {
	a := errApp(t)
	r := a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	p := newPage(t, a.url)
	p.expectError("400", "422")
	pay := func() {
		t.Helper()
		p.click("tölov", `document.querySelector(".pos-pay")`)
		p.fill("summa", `document.querySelector(".pos-pay-in")`, "500")
		p.click("tasdiqlaş", `document.querySelector(".pos-pay-dialog .btn.primary")`)
	}
	p.open("/#/pos/CashOut")
	p.fill("qidiruv", `document.querySelector(".pos-search")`, "Olma")
	p.click("Enter örniga", `(document.querySelector(".pos-search").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true })), document.querySelector(".pos-search"))`)
	p.until("çek qatori", `document.querySelector(".pos tbody tr")`)
	p.click("tölov", `document.querySelector(".pos-pay")`) // kassa tanlanmagan: tölov oynasi oçilmaydi
	text := `document.querySelector(".pos-status .alert.err")?.firstChild.textContent`
	p.until("sarlavha sababi", text+` === t("errmsg.required", { label: lbl(metaOf("documents", "CashOut").header[1]) })`)
	place := `document.querySelector(".pos .ref-field")`
	p.until("kassa maydoni belgilandi", place+`.classList.contains("field-err")`)
	p.screenshot("pos-field")
	p.pickRef("kassa", place+`.querySelector("input")`, "Asosiy bank hisobi")
	pay()
	p.until("qoldiq sababi", text+`?.includes("Asosiy bank hisobi")`)
	if got := p.str(text); rawText.MatchString(got) {
		t.Errorf("kassa: %q", got)
	}
	p.until("Batafsil", `document.querySelector(".pos-status details")?.textContent.includes("non_negative")`)
	p.screenshot("pos-stock")

	// Kirim keyinroq yozilgan: çiqim öz vaqtida yetmaydi (late), sababi yonida; keyin haqiqiy yetişmovçilik (failed).
	mk := func(name, amount, date string) string {
		t.Helper()
		body := map[string]any{"header": map[string]any{"place": bank, "amount": amount, "date": date}}
		if name == "CashOut" {
			body["sections"] = map[string]any{"goods": []any{map[string]any{"item": r.item, "quantity": "1"}}}
		}
		id := a.create("/documents/"+name, body)
		a.call("POST", "/documents/"+name+"/"+id+"/post", map[string]any{}, nil)
		return id
	}
	mk("CashIn", "1000", "2026-03-10T15:00:00Z")
	mk("CashOut", "400", "2026-03-10T10:00:00Z")
	p.do(`location.hash = "#/repost"`) // töla savat bilan sahifani tark etiş söraladi (O151), ilova içida - yöq
	p.fill("sana", `document.querySelector("main input[type=datetime-local]")`, "")
	p.click("qayta ötkaziş", byText("main button", `t("repost.run")`))
	p.until("late sababi", `document.querySelector("#repost-late .group-reason")?.textContent.includes("Asosiy bank hisobi") && document.querySelector("#repost-late details").textContent.includes("non_negative")`)
	if got := p.str(`document.querySelector("#repost-late .group-reason").textContent`); rawText.MatchString(got) {
		t.Errorf("late: %q", got)
	}
	p.screenshot("repost")
}

// Orqa sanali çiqim (0.59): hujjat ötadi, foydalanuvçi darhol ogohlantiriş köradi - forma, qator menyusi va guruhlab
// ötkazişda. Sana tuzatilib saqlansa ogohlantiriş yöqoladi. Texnik nom körinmaydi, matn 4 tilda.
func TestUI_PastShortage(t *testing.T) {
	a := errApp(t)
	r := a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	mk := func(name, amount, date string) string {
		t.Helper()
		body := map[string]any{"header": map[string]any{"place": bank, "amount": amount, "date": date}}
		if name == "CashOut" {
			body["sections"] = map[string]any{"goods": []any{map[string]any{"item": r.item, "quantity": "1"}}}
		}
		return a.create("/documents/"+name, body)
	}
	a.call("POST", "/documents/CashIn/"+mk("CashIn", "50000", "2026-03-10T15:00:00Z")+"/post", map[string]any{}, nil)

	p := newPage(t, a.url)
	msg := `document.querySelector("#user-msgs .user-msg.warn")`
	post := cmd("post")
	want := map[string]string{
		"ru":      "Проверьте время поступления: оно должно быть раньше расхода.\nПо «Asosiy bank hisobi» не хватает остатка: Сумма, недостаёт 700",
		"uz-Cyrl": "Кирим вақтини текширинг: кирим чиқимдан олдин бўлиши керак.\n«Asosiy bank hisobi»да етмайди: Сумма, етишмаяпти 700",
		"uz-Latn": "Kirim vaqtini tekşiring: kirim çiqimdan oldin bölişi kerak.\n«Asosiy bank hisobi»da yetmaydi: Summa, yetişmayapti 700",
		"en":      "Check the receipt time: the receipt must be earlier than the expense.\nNot enough at \"Asosiy bank hisobi\": Amount, short by 700",
	}
	var last string
	for i, lang := range []string{"en", "ru", "uz-Latn", "uz-Cyrl"} {
		last = mk("CashOut", "700", fmt.Sprintf("2026-03-0%dT10:00:00Z", 9-i)) // har keyingisi oldinroq: yetişmovçilik har safar 700
		p.open("/#/document/CashOut")
		if err := p.eval(fmt.Sprintf(`localStorage.setItem("irmoq_lang", %s)`, js(lang)), nil); err != nil {
			t.Fatal(err)
		}
		p.open("/#/document/CashOut/" + last)
		p.until("til "+lang, fmt.Sprintf(`i18n.lang === %s && state.meta`, js(lang)))
		p.click("ötkaziş", post)
		p.until("ogohlantiriş", msg)
		got := strings.ReplaceAll(p.str(msg+`.querySelector("span").firstChild.textContent`), "\u00a0", " ")
		if !strings.Contains(got, want[lang]) || rawText.MatchString(got) {
			t.Errorf("%s: %q, kutilgan %q", lang, got, want[lang])
		}
	}
	p.until("hujjat ötkazilgan", cmd("unpost"))
	p.screenshot("form")

	// Sana tuzatildi va saqlandi (qayta ötkazildi): ogohlantiriş ketadi.
	if err := p.eval(`(() => { const e = document.querySelector("main input[type=datetime-local]"); e.value = "2026-03-11T10:00"; e.dispatchEvent(new Event("input", { bubbles: true })); e.dispatchEvent(new Event("change", { bubbles: true })); })()`, nil); err != nil {
		t.Fatal(err)
	}
	p.click("saqlaş", cmd("save"))
	p.until("tuzatilgaç ogohlantiriş yöq", "!"+msg)

	// Qator menyusi.
	menu := mk("CashOut", "5", "2026-03-01T10:00:00Z")
	late := mk("CashOut", "6", "2026-03-01T11:00:00Z")
	good := mk("CashOut", "7", "2026-03-12T10:00:00Z")
	p.open("/#/document/CashOut")
	rowOf := `[...document.querySelectorAll("main tbody tr")].find((e) => e.textContent.includes("01.03.2026 10:00"))`
	p.click("qator menyusi", rowOf+`?.querySelector(".row-act-btn")`)
	p.click("menyudan ötkaziş", byText("[role=menu] button, .row-menu button", `t("doc.post_action")`))
	p.until("menyudan ogohlantiriş", msg+`?.querySelector('a[href="#/document/CashOut/`+menu+`"]')`)
	p.screenshot("row")

	// Guruhlab: bitta xulosa, har hujjat uçun alohida xabar emas.
	p.open("/#/document/CashOut")
	all := `document.querySelector('main thead input[type="checkbox"]')`
	p.click("hammasini belgilaş", all)
	p.click("ötkaziş", byText(".group-bar button", `t("doc.group_post")`))
	line := func(id string) string {
		return fmt.Sprintf(`document.querySelector('#group-result .group-past a[href="#/document/CashOut/%s"]')`, id)
	}
	p.until("xulosada keçikkan hujjat", line(late))
	if got := p.str(line(late) + `.closest("li").textContent`); !strings.Contains(got, "«Asosiy bank hisobi»да етмайди") || rawText.MatchString(got) {
		t.Errorf("guruh xulosasi: %q", got)
	}
	p.until("yaxşi hujjat ogohlantirişda yöq", "!"+line(good))
	p.screenshot("group")

	// Registrni körmaydigan foydalanuvçi (`restricted`) va işlov natijasi: böş joy yoki "undefined" emas, umumiy matn.
	if err := p.eval(`warnPastShort("CashOut", "x", { warnings: [{ code: "past_shortage", info: { restricted: true } }] })`, nil); err != nil {
		t.Fatal(err)
	}
	p.until("umumiy matn", msg+`?.querySelector("span").firstChild.textContent === t("doc.past_short")`)
	if err := p.eval(`window.__note = pastShortNote({ warnings: [{ code: "past_shortage", info: { shortage: { register: "MoneyLedger", resource: "amount", missing: "5.00", dims: [{ name: "place", value: "`+bank+`" }] } } }] })`, nil); err != nil {
		t.Fatal(err)
	}
	p.until("işlov natijasidagi matn", `window.__note.textContent.endsWith("«Asosiy bank hisobi»да етмайди: Сумма, етишмаяпти 5")`)

}

// Kirim keyinga surilsa yoki bekor qilinsa, undan keyingi çiqim minusda qoladi (O31): ogohlantiriş formada, qator menyusida,
// öçirişga belgilaşda va guruhlab bekor qilişda; minus boşlangan payt körinadi, matn 4 tilda.
func TestUI_PastNegative(t *testing.T) {
	// Tartib qoidasi (sequence) keyingi harakat bölsa bekor qilişni taqiqlaydi: bu yerda oddiy qoldiq registri kerak.
	const reg = "registers/moneyledger.yaml"
	a := errAppWith(t, map[string]string{reg: strings.Replace(errSchema[reg], "sequence: true\n", "", 1)})
	r := a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	mk := func(name, amount, date string) string {
		t.Helper()
		body := map[string]any{"header": map[string]any{"place": bank, "amount": amount, "date": date}}
		if name == "CashOut" {
			body["sections"] = map[string]any{"goods": []any{map[string]any{"item": r.item, "quantity": "1"}}}
		}
		id := a.create("/documents/"+name, body)
		a.call("POST", "/documents/"+name+"/"+id+"/post", map[string]any{}, nil)
		return id
	}
	in := mk("CashIn", "900", "2026-03-01T09:00:00Z")
	mk("CashOut", "700", "2026-03-05T10:00:00Z")
	mk("CashIn", "50000", "2026-03-10T09:00:00Z")

	p := newPage(t, a.url)
	msg := `document.querySelector("#user-msgs .user-msg.warn")`
	text := msg + `?.querySelector("span").firstChild.textContent`
	// Saqlaş tugab, forma qayta çizilgunça kutiladi: aks holda keyingi qadam eski formaga tuşadi yoki sörovni uzadi.
	save := func(what, date string) {
		t.Helper()
		p.do(`(() => { const e = document.querySelector("main input[type=datetime-local]"); e.dataset.old = "1"; e.value = "` + date + `"; e.dispatchEvent(new Event("input", { bubbles: true })); e.dispatchEvent(new Event("change", { bubbles: true })); })()`)
		p.click(what, cmd("save"))
		p.until(what+": forma yangilandi", `(() => { const e = document.querySelector("main input[type=datetime-local]"); return e && !e.dataset.old && e.value.startsWith("`+date[:10]+`"); })()`) // soat almaşişi mumkin: boşqa kunga ötsa 12:00
	}
	want := map[string]string{
		"ru":      "Проверьте дату поступления и расходы после него.\n05.03.2026 10:00: По «Asosiy bank hisobi» не хватает остатка: Сумма, недостаёт 700",
		"uz-Cyrl": "Кирим санасини ва ундан кейинги чиқимларни текширинг.\n05.03.2026 10:00: «Asosiy bank hisobi»да етмайди: Сумма, етишмаяпти 700",
		"uz-Latn": "Kirim sanasini va undan keyingi çiqimlarni tekşiring.\n05.03.2026 10:00: «Asosiy bank hisobi»da yetmaydi: Summa, yetişmayapti 700",
		"en":      "Check the receipt date and the expenses after it.\n2026-03-05 10:00: Not enough at \"Asosiy bank hisobi\": Amount, short by 700",
	}
	for _, lang := range []string{"en", "ru", "uz-Latn", "uz-Cyrl"} {
		p.open("/#/document/CashIn")
		if err := p.eval(fmt.Sprintf(`localStorage.setItem("irmoq_lang", %s)`, js(lang)), nil); err != nil {
			t.Fatal(err)
		}
		p.open("/#/document/CashIn/" + in)
		p.until("til "+lang, fmt.Sprintf(`i18n.lang === %s && state.meta && %s`, js(lang), cmd("save")))
		save("saqlaş", "2026-03-08T09:00")
		p.until("ogohlantiriş", msg)
		got := strings.ReplaceAll(p.str(text), "\u00a0", " ")
		if !strings.HasSuffix(got, want[lang]) || rawText.MatchString(got) {
			t.Errorf("%s: %q, kutilgan %q", lang, got, want[lang])
		}
		save("sanani qaytariş", "2026-03-01T09:00")
		p.until("tuzatilgaç ogohlantiriş yöq", "!"+msg)
	}

	short := text + `?.includes("05.03.2026 10:00: «Asosiy bank hisobi»да етмайди: Сумма, етишмаяпти 700")`
	repost := func() {
		t.Helper()
		a.call("POST", "/documents/CashIn/"+in+"/post", map[string]any{}, nil)
		p.open("/#/document/CashIn")
		p.until("röyxat", `document.querySelector("main tbody tr")`)
	}
	p.open("/#/document/CashIn/" + in)
	p.click("bekor qiliş", cmd("unpost"))
	p.until("bekor qilişda ogohlantiriş", short)
	p.until("bekor bölgan", cmd("post"))
	p.screenshot("unpost")
	p.click("qayta ötkaziş", cmd("post"))
	p.until("qayta ötgaç ogohlantiriş yöq", "!"+msg)
	p.until("ötkazilgan", cmd("unpost"))
	p.click("belgilaş", cmd("mark"))
	p.until("belgilaşda ogohlantiriş", short)
	a.call("POST", "/documents/CashIn/"+in+"/deletion-mark", map[string]any{"deleted": false}, nil)

	repost()
	row := `[...document.querySelectorAll("main tbody tr")].find((e) => e.textContent.includes("01.03.2026 09:00"))`
	p.click("qator menyusi", row+`?.querySelector(".row-act-btn")`)
	p.click("menyudan bekor qiliş", byText("[role=menu] button, .row-menu button", `t("doc.unpost")`))
	p.until("menyudan ogohlantiriş", short)

	repost()
	p.click("belgilaş", row+`?.querySelector('input[type="checkbox"]')`)
	p.click("guruhlab bekor qiliş", byText(".group-bar button", `t("doc.group_unpost")`))
	line := `document.querySelector('#group-result .group-past a[href="#/document/CashIn/` + in + `"]')`
	p.until("guruh xulosasi", line)
	if got := p.str(`document.querySelector("#group-result .group-past").textContent`); !strings.Contains(got, "Бекор қилинди, лекин олдинги саналарда қолдиқ минусга тушди (1 та ҳужжат)") || !strings.Contains(got, "05.03.2026 10:00: «Asosiy bank hisobi»да етмайди") {
		t.Errorf("guruh xulosasi: %q", got)
	}
	p.screenshot("group")
	if err := p.eval(`warnPastShort("CashIn", "x", { warnings: [{ code: "past_negative", info: { restricted: true } }] })`, nil); err != nil {
		t.Fatal(err)
	}
	p.until("umumiy matn", `[...document.querySelectorAll("#user-msgs .user-msg.warn")].some((e) => e.querySelector("span").firstChild.textContent === t("doc.past_negative"))`)
}
