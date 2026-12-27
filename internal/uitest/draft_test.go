package uitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Yarimta qoralama (0.60, A3): «Saqlaş» böş majburiy maydonlarni ötkazadi va qaysilari qolganini aytadi, «Ötkaziş» hammasini
// birdan belgilaydi. Şu kaliti yöq hujjat avvalgidek.
func TestUI_IncompleteDraft(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		for name, text := range errSchema {
			if name == "documents/cashout.yaml" {
				text = strings.Replace(text, "name: CashOut\n", "name: CashOut\nincomplete_drafts: true\n", 1)
				text = strings.Replace(text, "  - {name: place,", "  - {name: why, type: string, length: 20, optional: true, required_when: [{field: note, equals: urgent}], synonyms: {ru: \"Причина\", uz-Cyrl: \"Сабаб\", uz-Latn: \"Sabab\", en: \"Reason\"}}\n  - {name: place,", 1)
				text = strings.Replace(text, "{field: note}", "{field: note}, {field: why}", 1)
			}
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	a.call("POST", "/documents/CashIn/"+a.create("/documents/CashIn", map[string]any{"header": map[string]any{"place": bank, "amount": "1000", "date": "2026-03-01T10:00:00Z"}})+"/post", map[string]any{}, nil)

	p := newPage(t, a.url)
	const errBox = `document.querySelector("main .alert.err .err-text")?.textContent`
	page := func(n string) string { return `[...document.querySelectorAll("main .form-page")][` + n + `]` }
	place := page("1") + `.querySelector(".ref-field")`
	amount := page("1") + `.querySelectorAll("input:not([type=hidden])")[1]`
	marked := func(sel string) string { return sel + `.classList.contains("field-err")` }

	// Yarimta saqlaş: qatorda faqat tovar, joy va summa böş; izoh "urgent" - sabab ham kerak böladi.
	lang := func(l string) {
		t.Helper()
		if err := p.eval(`localStorage.setItem("irmoq_lang", `+js(l)+`)`, nil); err != nil {
			t.Fatal(err)
		}
	}
	p.open("/#/document/CashOut")
	lang("uz-Cyrl")
	p.open("/#/document/CashOut/new")
	p.until("forma", `i18n.lang === "uz-Cyrl" && `+cell(0, 0))
	p.fill("izoh", page("0")+`.querySelector("input")`, "urgent")
	p.pickRef("tovar", cell(0, 0), "Olma")
	p.click("saqlaş", cmd("save"))
	const left = `"Сабаб; Касса / ҳисоб; Сумма; Товарлар, 1-қатор: Миқдор"`
	p.until("saqlandi", `!location.hash.endsWith("/new") && !`+errBox)
	p.until("nimalar qolgani aytildi", `document.querySelector("#toast").textContent === "Сақланди. Тўлдирилмаган майдонлар: " + `+left)
	p.screenshot("saved")
	id := p.str(`location.hash.split("/").pop()`)
	var got struct {
		Header   map[string]any
		Sections map[string][]map[string]any
	}
	a.call("GET", "/documents/CashOut/"+id, nil, &got)
	if g := got.Sections["goods"]; got.Header["place"] != nil || got.Header["amount"] != nil || got.Header["posted"] != false || len(g) != 1 || g[0]["quantity"] != nil || g[0]["item"] == nil {
		t.Fatalf("saqlangan qoralama: %v", got)
	}

	// D-L2 va D-L4: qayta oçilgan qoralamada böş maydonlar darhol belgilangan, «yangi» yorliği qolmagan.
	p.until("qayta oçildi", cell(0, 1))
	p.until("böşlar belgilangan", marked(page("0")+`.querySelectorAll("input")[1]`)+` && `+marked(place)+` && `+marked(amount))
	p.until("yangi yorliği yöq", `!document.querySelector('#ptabs a[href$="/new"]')`)

	// Ötkaziş: hammasi birdan aytiladi va belgilanadi, birinçisiga ötiladi, hech narsa yuborilmaydi.
	p.until("qayta oçildi", cell(0, 1))
	p.click("saqlaş va ötkaziş", cmd("post"))
	p.until("sabab", errBox+` === "Тўлдирилмаган майдонлар: " + `+left)
	why := page("0") + `.querySelectorAll("input")[1]`
	p.until("hammasi belgilandi", marked(why)+` && `+marked(place)+` && `+marked(amount)+` && `+marked(cell(0, 1)+`.closest("td")`)+` && document.activeElement === `+why)
	p.screenshot("post")
	version := got.Header["version"]
	a.call("GET", "/documents/CashOut/"+id, nil, &got)
	if version == nil || got.Header["version"] != version {
		t.Errorf("rad etilgan ötkaziş hujjatni qayta saqladi: %v -> %v", version, got.Header["version"])
	}

	// Notögri yozilgan qiymat qoralamada ham xato.
	p.click("ikkinçi vkladka", `document.querySelectorAll("main .form-tab")[1]`)
	p.fill("summa", amount, "abc")
	p.click("saqlaş", cmd("save"))
	p.until("son emas", errBox+` === t("errors.enter_number", { label: "Сумма" })`)

	// Töldirilgaç ötadi.
	p.fill("summa", amount, "100")
	p.pickRef("kassa", place+`.querySelector("input")`, "Asosiy bank hisobi")
	p.click("birinçi vkladka", `document.querySelector("main .form-tab")`)
	p.fill("sabab", why, "tez")
	p.fill("miqdor", cell(0, 1), "1")
	p.click("saqlaş va ötkaziş", cmd("post"))
	p.until("ötdi", `document.querySelector("main .alert.info")?.textContent === t("doc.posted_notice")`)

	// Röyxatdan ötkaziş: matn serverdan kelgan maydonlardan tuziladi.
	half := a.create("/documents/CashOut", map[string]any{"incomplete": true, "header": map[string]any{"place": bank}, "sections": map[string]any{"goods": []any{map[string]any{}}}})
	texts := map[string]string{
		"ru":      "Не заполнены поля: Сумма; Товары, строка 1: Товар; Товары, строка 1: Количество",
		"en":      "Fields not filled in: Amount; Goods, row 1: Item; Goods, row 1: Quantity",
		"uz-Cyrl": "Тўлдирилмаган майдонлар: Сумма; Товарлар, 1-қатор: Товар; Товарлар, 1-қатор: Миқдор",
		"uz-Latn": "Töldirilmagan maydonlar: Summa; Tovarlar, 1-qator: Tovar; Tovarlar, 1-qator: Miqdor",
	}
	p.expectError("422")
	for _, l := range []string{"ru", "en", "uz-Latn", "uz-Cyrl"} {
		lang(l)
		p.open("/#/document/CashOut/" + half)
		p.until("til "+l, `i18n.lang === `+js(l)+` && state.meta`)
		var got string
		if err := p.eval(`(async () => { try { await postDocument("CashOut", `+js(half)+`, "2026-03-05T10:00:00Z"); return "ötib ketdi"; } catch (e) { return errText(e); } })()`, &got); err != nil || got != texts[l] {
			t.Errorf("%s: %q %v", l, got, err)
		}
	}

	// Kaliti yöq hujjat: saqlanmaydi, böş maydonlarning hammasi birdan aytiladi va belgilanadi.
	p.open("/#/document/CashIn/new")
	p.until("forma", `document.querySelector("main .ref-field")`)
	p.click("saqlaş", cmd("save"))
	p.until("qat'iy", errBox+`.includes("Касса / ҳисоб") && document.querySelectorAll("main .field-err").length > 1 && location.hash.endsWith("/new")`)
}
