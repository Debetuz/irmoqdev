package uitest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Qayta ötkaziş navbati töxtagan (0.62): xodim sababni va kimga murojaat qilişni köradi (4 tilda), guruhlab ötkaziş navbatdagi
// hujjatlarga tegmaydi, administrator esa «Davom etiş» sahifasiga yönaltiriladi.
func TestUI_RepostStopped(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		stock := filepath.Join(dir, "registers", "stock.yaml")
		raw, err := os.ReadFile(stock)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(stock, append(raw, "\n    non_negative: true\n"...), 0o644); err != nil {
			t.Fatal(err)
		}
		role := "kind: role\nname: Clerk\npermissions:\n  documents: {Sale: [read, write, post]}\n  catalogs: {\"*\": [read]}\n  registers: {\"*\": [read]}\n"
		if err := os.WriteFile(filepath.Join(dir, "roles", "clerk.yaml"), []byte(role), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	a.receipt(r, "10")
	sale := func(qty string) string {
		t.Helper()
		return a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner, "date": "2026-03-05T09:00:00Z"},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": qty, "price": "5000.00"}}}})
	}
	one, two, free, big := sale("1"), sale("2"), sale("3"), sale("100")
	item := func(id string) string {
		return fmt.Sprintf(`{"doc":"Sale","id":%q,"period":"2026-03-05T09:00:00Z","date":"2026-03-05T09:00:00Z"}`, id)
	}
	if err := a.eng.SetSetting(t.Context(), "repost_queue", `{"from":"2026-03-01T00:00:00Z","all":true,"items":[`+item(one)+`,`+item(two)+`]}`); err != nil {
		t.Fatal(err)
	}
	tokens := a.users([][2]string{{"boss", "admin"}, {"clerk", "Clerk"}})
	login := func(name string) *page {
		t.Helper()
		p := newPage(t, a.url)
		p.expectError("401", "409", "422")
		p.open("/")
		if err := p.eval(fmt.Sprintf(`(localStorage.setItem("irmoq_token", %s), localStorage.setItem("irmoq_lang", "uz-Cyrl"))`, js(tokens[name])), nil); err != nil {
			t.Fatal(err)
		}
		p.open("/#/")
		p.open("/#/document/Sale")
		p.until("röyxat", `document.querySelectorAll("main tbody tr").length === 4`)
		return p
	}
	const notice = `document.getElementById("repost-notice")`
	posted := func(id string) (ok bool) {
		t.Helper()
		var d struct {
			Header struct {
				Posted bool `json:"posted"`
			} `json:"header"`
		}
		a.as(tokens["boss"], "/documents/Sale/"+id, &d)
		return d.Header.Posted
	}
	group := func(p *page) {
		t.Helper()
		p.click("hammasini belgilaş", `document.querySelector("main thead input[type=checkbox]")`)
		p.click("tanlanganlarni ötkaziş", byText("main button", `t("doc.group_post")`))
	}

	clerk := login("clerk")
	for lang, want := range map[string][2]string{
		"uz-Cyrl": {"Қайта ўтказиш навбати тўхтаган, 2 та ҳужжат вақтинча ўтказилмаган, қолдиқлар тўлиқ эмас. Администраторга мурожаат қилинг.", "Қайта ўтказиш навбати тўхтаган, бу ҳужжат шу навбатда турибди. Администраторга мурожаат қилинг"},
		"uz-Latn": {"Qayta ötkaziş navbati töxtagan, 2 ta hujjat vaqtinça ötkazilmagan, qoldiqlar töliq emas. Administratorga murojaat qiling.", "Qayta ötkaziş navbati töxtagan, bu hujjat şu navbatda turibdi. Administratorga murojaat qiling"},
		"ru":      {"Перепроведение остановлено, временно не проведено документов: 2, остатки неполные. Обратитесь к администратору.", "Перепроведение остановлено, этот документ стоит в его очереди. Обратитесь к администратору"},
		"en":      {"The repost has stopped, documents temporarily unposted: 2, balances are incomplete. Contact the administrator.", "The repost has stopped and this document is in its queue. Contact the administrator"},
	} {
		if err := clerk.eval(`localStorage.setItem("irmoq_lang", `+js(lang)+`)`, nil); err != nil {
			t.Fatal(err)
		}
		clerk.open("/#/")
		clerk.open("/#/document/Sale")
		clerk.until("eslatma "+lang, notice+`?.offsetParent && `+notice+`.textContent === `+js(want[0])+` && !`+notice+`.querySelector("a")`)
		var got string
		if err := clerk.eval(fmt.Sprintf(`(async () => { try { await api("POST", "/api/v1/documents/Sale/%s/post", { group: true }); return "ötdi"; } catch (e) { return e.message; } })()`, one), &got); err != nil || got != want[1] {
			t.Errorf("%s: %q %v, kutilgan %q", lang, got, err, want[1])
		}
		clerk.screenshot("clerk", lang)
	}

	// Guruh: navbatdagi ikkitasiga tegilmaydi, oddiysi ötadi, kattasida qoldiq yetmaydi va navbat eslatiladi.
	if err := clerk.eval(`localStorage.setItem("irmoq_lang", "uz-Cyrl")`, nil); err != nil {
		t.Fatal(err)
	}
	clerk.open("/#/")
	clerk.open("/#/document/Sale")
	clerk.until("til", `i18n.lang === "uz-Cyrl" && document.querySelectorAll("main tbody tr").length === 4`)
	group(clerk)
	reason := func(id string) string {
		return fmt.Sprintf(`document.querySelector('#group-result li[data-id="%s"] .group-reason')?.textContent`, id)
	}
	clerk.until("sabablar", reason(one)+`?.includes("навбатда турибди") && `+reason(two)+`?.includes("Администраторга мурожаат қилинг") && `+
		reason(big)+`?.includes("етмайди") && `+reason(big)+`.includes("Қайта ўтказиш навбати тўхтаган")`)
	clerk.screenshot("clerk-group")
	if posted(one) || posted(two) || !posted(free) || posted(big) {
		t.Errorf("ötkazilgan: navbatdagilar %v %v, oddiy %v, katta %v", posted(one), posted(two), posted(free), posted(big))
	}

	// Administrator: şu sababning özida sahifaga havola, u yerda «Davom etiş».
	boss := login("boss")
	boss.until("eslatma", notice+`?.offsetParent && `+notice+`.querySelector('a[href="#/repost"]') && !`+notice+`.textContent.includes("мурожаат")`)
	group(boss)
	link := fmt.Sprintf(`document.querySelector('#group-result li[data-id="%s"] a[href="#/repost"]')`, one)
	boss.until("havola", link+` && !`+reason(one)+`.includes("мурожаат")`)
	boss.screenshot("boss-group")
	boss.click("sahifaga", link)
	boss.click("davom etiş", byText("main button", `t("repost.continue")`))
	boss.until("tugadi", `document.getElementById("repost-status").textContent.includes(t("repost.ok")) && `+notice+`.hidden`)
	if !posted(one) || !posted(two) {
		t.Error("navbat ötmadi")
	}
	clerk.until("xodimda eslatma ketdi", notice+`.hidden`)
}
