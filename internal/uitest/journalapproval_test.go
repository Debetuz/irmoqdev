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

// Jurnal menyusi kelişuv va töxtagan navbat bilan birga (0.62): jurnaldan ötkaziş ham kelişuvni talab qiladi va sababini aytadi;
// navbat töxtaganda menyu işlaydi, öçirişga belgilangan hujjat navbatdan çiqadi va davom ettirilganda qayta ötmaydi.
func TestUI_JournalApprovalAndQueue(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		stockNonNegative(t, dir)
		writeJournal(t, dir, "Work", "documents: [Purchase, Sale]\nperiod: all\n")
		for name, text := range map[string]string{
			"documents/purchase.yaml": `kind: document
name: Purchase
synonyms: {ru: "Закупка", uz-Cyrl: "Харид", uz-Latn: "Xarid", en: "Purchase"}
header:
  - {name: amount, type: decimal, precision: 15, scale: 2, synonyms: {ru: "Сумма", uz-Cyrl: "Сумма", uz-Latn: "Summa", en: "Amount"}}
approval:
  require_for_post: true
  steps:
    - {name: head, role: Manager, synonyms: {ru: "Руководитель", uz-Cyrl: "Раҳбар", uz-Latn: "Rahbar", en: "Head"}}
script_inline: |
  x := 1
`,
			"roles/manager.yaml": "kind: role\nname: Manager\npermissions:\n  documents: {Purchase: [read]}\n",
			"roles/clerk.yaml":   "kind: role\nname: Clerk\npermissions:\n  documents: {Purchase: [read, write, post], Sale: [read, write, post]}\n  catalogs: {\"*\": [read]}\n  registers: {\"*\": [read]}\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
	r := a.seed()
	a.receipt(r, "10")
	purchase := func(day string) string {
		return a.create("/documents/Purchase", map[string]any{"header": map[string]any{"amount": "100", "date": "2026-03-" + day + "T10:00:00Z"}})
	}
	sale := func(day, qty string) string {
		return a.create("/documents/Sale", map[string]any{"header": map[string]any{"customer": r.partner, "date": "2026-03-" + day + "T10:00:00Z"},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": qty, "price": "5000.00"}}}})
	}
	// Har hujjat öz kunida: jurnal qatori sana böyiça topiladi.
	buy, waiting := purchase("01"), purchase("02")
	queued, big := sale("03", "1"), sale("04", "100")
	tokens := a.users([][2]string{{"boss", "admin"}, {"clerk", "Clerk"}, {"mgr", "Manager"}})
	send := func(who, method, path string, body map[string]any) { // boşqa oynadan
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, a.url+"/api/v1/documents/"+path, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+tokens[who])
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %s", method, path, resp.Status)
		}
	}
	approve := func(id string) {
		t.Helper()
		send("clerk", "POST", "Purchase/"+id+"/approval/submit", map[string]any{})
		var doc struct{ Header map[string]any }
		a.as(tokens["mgr"], "/documents/Purchase/"+id, &doc)
		send("mgr", "POST", "Purchase/"+id+"/approval/decide", map[string]any{"decision": "approve", "version": doc.Header["version"]})
	}
	stored := func(what, doc, id string, posted, deleted bool) {
		t.Helper()
		var d struct{ Header map[string]any }
		a.as(tokens["boss"], "/documents/"+doc+"/"+id, &d)
		if d.Header["posted"] != posted || (d.Header["deleted"] == true) != deleted {
			t.Errorf("%s: posted=%v, deleted=%v (kutilgan %v, %v)", what, d.Header["posted"], d.Header["deleted"], posted, deleted)
		}
	}
	login := func(name, path string) *page {
		t.Helper()
		p := newPage(t, a.url)
		p.expectError("401", "409", "422")
		p.open("/")
		if err := p.eval(fmt.Sprintf(`(localStorage.setItem("irmoq_token", %s), localStorage.setItem("irmoq_lang", "uz-Cyrl"))`, js(tokens[name])), nil); err != nil {
			t.Fatal(err)
		}
		p.open("/#/")
		p.open(path)
		return p
	}
	row := func(day string) string {
		return `[...document.querySelectorAll("main .journal-grid tbody tr")].find((e) => e.textContent.includes("` + day + `.03.2026"))`
	}
	item := func(key string) string { return byText(`[role=menuitem]`, `t(`+js(key)+`)`) }
	const toast = `document.getElementById("toast")`
	menu := func(p *page, day, key string) {
		t.Helper()
		p.do(`(` + toast + `.hidden = true)`) // oldingi xabar yangisi deb öqilmasin
		// Ötkazişdan keyin jurnal özi yangilanadi va endi oçilgan menyuni yopib qöyişi mumkin: oçiş va tanlaş bitta qadamda.
		p.until(day+": "+key, `(() => { const e = `+item(key)+`; if (e) { e.click(); return true; } `+row(day)+`?.querySelector(".row-act-btn").click(); return false; })()`)
	}
	noPost := func(p *page, day string) {
		t.Helper()
		p.until(day+": ötkaziş yöq", `(() => { if (`+item("deletion.unmark")+`) return !`+item("doc.post_action")+`; `+row(day)+`?.querySelector(".row-act-btn").click(); return false; })()`)
	}
	says := func(p *page, what string, keys ...string) {
		t.Helper()
		expr := `!` + toast + `.hidden`
		for _, k := range keys {
			expr += ` && ` + toast + `.textContent.includes(t(` + js(k) + `))`
		}
		p.until(what, expr)
	}

	// 1) Jurnaldan ötkaziş: kelişilmagan, keyin kelişuvdan keyin özgargan hujjat ötmaydi. Jurnal oçiq turadi, özgariş boşqa oynadan.
	clerk := login("clerk", "/#/journal/Work")
	clerk.until("jurnal", `document.querySelectorAll("main .journal-grid tbody tr").length === 4`)
	menu(clerk, "01", "doc.post_action")
	says(clerk, "kelişilmagan", "err.approval_required")
	clerk.screenshot("kelisilmagan")
	stored("kelişilmagan", "Purchase", buy, false, false)
	approve(buy)
	send("clerk", "PUT", "Purchase/"+buy, map[string]any{"header": map[string]any{"amount": "900"}})
	menu(clerk, "01", "doc.post_action")
	says(clerk, "kelişuvdan keyin özgargan", "err.approval_changed")
	stored("özgargan", "Purchase", buy, false, false)
	approve(buy)
	menu(clerk, "01", "doc.post_action")
	says(clerk, "kelişilgani ötdi", "doc.posted_toast")
	stored("kelişilgan", "Purchase", buy, true, false)

	// 2) Öçirişga belgilaş: ötkaziş bekor bölib qator çizilgan holda qoladi. Mazmun özgarmagan - belgi olingaç kelişuv öz küçida.
	menu(clerk, "01", "deletion.mark")
	says(clerk, "belgilandi", "doc.marked_unposted_toast")
	clerk.until("çizilgan", row("01")+`?.classList.contains("deleted")`)
	stored("belgilangan", "Purchase", buy, false, true)
	noPost(clerk, "01")
	menu(clerk, "01", "deletion.unmark")
	clerk.until("oddiy qator", row("01")+` && !`+row("01")+`.classList.contains("deleted")`)
	menu(clerk, "01", "doc.post_action")
	says(clerk, "yana ötdi", "doc.posted_toast")
	stored("belgisi olingan", "Purchase", buy, true, false)

	// 3) Navbat töxtagan, unda kelişilgan xarid va sotuv turibdi.
	approve(waiting)
	entry := func(doc, id, day string) string {
		return fmt.Sprintf(`{"doc":%q,"id":%q,"period":"2026-03-%sT10:00:00Z","date":"2026-03-%sT10:00:00Z"}`, doc, id, day, day)
	}
	if err := a.eng.SetSetting(t.Context(), "repost_queue", `{"from":"2026-03-01T00:00:00Z","all":true,"items":[`+
		entry("Purchase", waiting, "02")+`,`+entry("Sale", queued, "03")+`]}`); err != nil {
		t.Fatal(err)
	}
	const notice = `document.getElementById("repost-notice")`
	left := func(p *page, n int) {
		t.Helper()
		p.until(fmt.Sprintf("eslatmada %d ta", n), notice+`?.offsetParent && `+notice+`.textContent === t("repost.stopped_user", { n: `+fmt.Sprint(n)+` })`)
	}
	clerk.open("/#/")
	clerk.open("/#/journal/Work")
	left(clerk, 2)
	menu(clerk, "04", "doc.post_action")
	says(clerk, "qoldiq yetmadi, navbat eslatildi", "errmsg.queue_stopped", "errmsg.contact_admin")
	clerk.screenshot("navbat")
	stored("qoldiq yetmagan", "Sale", big, false, false)
	menu(clerk, "03", "deletion.mark")
	says(clerk, "navbatdagi belgilandi", "deletion.marked_toast")
	clerk.until("navbatdagi çizilgan", row("03")+`?.classList.contains("deleted")`)
	left(clerk, 1)
	noPost(clerk, "03")
	clerk.screenshot("belgilangan")

	// 4) Administrator navbatni davom ettiradi: kelişilgan xarid ötadi, belgilangan sotuv joyida qoladi.
	boss := login("boss", "/#/repost")
	boss.click("davom etiş", byText("main button", `t("repost.continue")`))
	boss.until("tugadi", `document.getElementById("repost-status").textContent.includes(t("repost.ok")) && `+notice+`.hidden`)
	stored("navbatdagi xarid", "Purchase", waiting, true, false)
	stored("navbatdagi belgilangan", "Sale", queued, false, true)
	clerk.until("xodimda eslatma ketdi", notice+`.hidden`)
	clerk.until("jurnal özi yangilandi", row("02")+`?.cells[0].textContent.includes("✓")`)
	menu(clerk, "02", "doc.unpost")
	says(clerk, "bekor qilindi", "doc.unposted_toast")
	stored("jurnaldan bekor", "Purchase", waiting, false, false)
}
