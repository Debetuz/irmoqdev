package uitest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Kelişuv hujjat mazmuniga bog'langan (0.62): tasdiqlovçi eski oynadan körmagan mazmunni tasdiqlay olmaydi, tasdiqdan keyin
// özgargan hujjat ötmaydi va sababi 4 tilda aytiladi.
func TestUI_ApprovalBound(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		for name, text := range map[string]string{
			"documents/purchase.yaml": `kind: document
name: Purchase
synonyms: {ru: "Закупка", uz-Cyrl: "Харид", uz-Latn: "Xarid", en: "Purchase"}
header:
  - {name: title, type: string, length: 50, synonyms: {ru: "Название", uz-Cyrl: "Номи", uz-Latn: "Nomi", en: "Title"}}
  - {name: amount, type: decimal, precision: 15, scale: 2, synonyms: {ru: "Сумма", uz-Cyrl: "Сумма", uz-Latn: "Summa", en: "Amount"}}
approval:
  require_for_post: true
  steps:
    - {name: head, role: Manager, synonyms: {ru: "Руководитель", uz-Cyrl: "Раҳбар", uz-Latn: "Rahbar", en: "Head"}}
script_inline: |
  x := 1
`,
			"roles/manager.yaml": "kind: role\nname: Manager\npermissions:\n  documents: {Purchase: [read]}\n",
			"roles/clerk.yaml":   "kind: role\nname: Clerk\npermissions:\n  documents: {Purchase: [read, write, post]}\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	id := a.create("/documents/Purchase", map[string]any{"header": map[string]any{"title": "Qoğoz", "amount": "100", "date": "2026-03-01T10:00:00Z"}})
	tokens := a.users([][2]string{{"boss", "admin"}, {"clerk", "Clerk"}, {"mgr", "Manager"}})
	send := func(method, tail string, body map[string]any) { // kotib boşqa kompyuterdan
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, a.url+"/api/v1/documents/Purchase/"+id+tail, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+tokens["clerk"])
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %s", method, tail, resp.Status)
		}
	}
	stored := func(what, status string, posted bool, amount string) {
		t.Helper()
		var st struct{ Status string }
		var doc struct{ Header map[string]any }
		a.as(tokens["boss"], "/documents/Purchase/"+id+"/approval", &st)
		a.as(tokens["boss"], "/documents/Purchase/"+id, &doc)
		if st.Status != status || doc.Header["posted"] != posted || doc.Header["amount"] != amount {
			t.Errorf("%s: kelişuv %q, posted=%v, summa=%v (kutilgan %q, %v, %s)", what, st.Status, doc.Header["posted"], doc.Header["amount"], status, posted, amount)
		}
	}
	lang := func(p *page, l string) {
		t.Helper()
		if err := p.eval(`localStorage.setItem("irmoq_lang", `+js(l)+`)`, nil); err != nil {
			t.Fatal(err)
		}
	}
	const card = `document.querySelector(".approval-card")`
	amount := `document.querySelectorAll("main .form-page input, main .grid-form input, main input:not([type=hidden])")`
	open := func(p *page) {
		t.Helper()
		p.open("/#/")
		p.open("/#/document/Purchase/" + id)
		p.until("forma", card+`?.querySelector(".approval-head") && dirtyGuard !== undefined`)
		p.do(`(window.prompt = () => "")`)
	}
	login := func(name string) *page {
		t.Helper()
		p := newPage(t, a.url)
		p.expectError("401", "409")
		p.open("/")
		if err := p.eval(fmt.Sprintf(`(localStorage.setItem("irmoq_token", %s), localStorage.setItem("irmoq_lang", "uz-Cyrl"))`, js(tokens[name])), nil); err != nil {
			t.Fatal(err)
		}
		open(p)
		return p
	}
	btn := func(n int) string { return card + `.querySelectorAll(".approval-head button")[` + fmt.Sprint(n) + `]` }
	sum := `[...` + amount + `].find((e) => normNum(e.value) !== "" && !isNaN(Number(normNum(e.value))))`

	// 1) Rahbar 100 lik hujjatni oçib turibdi, kotib uni 900 qilib qayta yubordi. Kartada tugmalar bor, formada esa eski summa.
	send("POST", "/approval/submit", map[string]any{})
	mgr := login("mgr")
	send("PUT", "", map[string]any{"header": map[string]any{"amount": "900"}})
	send("POST", "/approval/submit", map[string]any{})
	mgr.until("karta yangilandi", card+`.textContent.includes("(2-")`)
	mgr.click("kelişiş", btn(0))
	mgr.until("rad etildi", `document.querySelector("#toast").textContent.includes(t("err.stale_state"))`)
	mgr.screenshot("eski-oyna")
	stored("eski oynadan", "pending", false, "900.00")
	open(mgr)
	mgr.click("kelişiş", btn(0))
	mgr.until("kelişildi", card+`.querySelector(".badge.ok")`)
	stored("yangi oynadan", "approved", false, "900.00")

	// 2) Kotib kelişilgan hujjatni özgartirdi: karta va ötkaziş sababni aytadi, hujjat ötmaydi.
	clerk := login("clerk")
	clerk.fill("summa", sum, "950")
	clerk.click("saqlaş", cmd("save"))
	clerk.until("karta", card+`?.querySelector(".approval-changed")?.textContent === t("err.approval_changed")`)
	for l, want := range map[string]string{
		"uz-Cyrl": "Ҳужжат тасдиқлангандан кейин ўзгарган, қайта юборинг", "uz-Latn": "Hujjat tasdiqlangandan keyin özgargan, qayta yuboring",
		"ru": "Документ изменён после согласования, отправьте его повторно", "en": "The document was changed after approval, submit it again",
	} {
		lang(clerk, l)
		open(clerk)
		clerk.until(l, `i18n.lang === `+js(l)+` && `+card+`.querySelector(".approval-changed")?.textContent === `+js(want))
		clerk.click("ötkaziş", cmd("post"))
		clerk.until(l+": ötmadi", `document.querySelector("main .alert.err")?.textContent.includes(`+js(want)+`)`)
		clerk.screenshot(l)
	}
	stored("özgargan hujjat", "", false, "950.00")

	// 3) Qayta yuboriş, kelişiş, ötkaziş. Ötkazilganini boşqa summa bilan qayta ötkazib bölmaydi - eski mazmuni qoladi.
	lang(clerk, "uz-Cyrl")
	open(clerk)
	clerk.click("yuboriş", btn(0))
	clerk.until("yuborildi", card+`.querySelector(".badge.warn") && !`+card+`.querySelector(".approval-changed")`)
	open(mgr)
	mgr.click("kelişiş", btn(0))
	mgr.until("kelişildi", card+`.querySelector(".badge.ok")`)
	clerk.click("ötkaziş", cmd("post"))
	clerk.until("ötdi", cmd("unpost"))
	stored("qayta kelişilgan", "approved", true, "950.00")
	clerk.fill("summa", sum, "990")
	clerk.click("saqlaş", cmd("save"))
	clerk.until("rad etildi", `document.querySelector("main .alert.err")?.textContent.includes(t("err.approval_posted"))`)
	clerk.screenshot("otkazilgan")
	stored("ötkazilganini tahrirlaş", "approved", true, "950.00")
}
