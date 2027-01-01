package uitest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Ötkaziş huquqining bölaklari (0.59): yöq huquqning tugmasi körinmaydi, server rad etsa sababi 4 tilda oddiy matnda.

func rightsApp(t *testing.T) *app {
	return startAppWith(t, func(dir string) {
		files := map[string]string{}
		for name, text := range errSchema {
			files[name] = text
		}
		for name, acts := range map[string]string{"Cashier": "read, write, post_only", "Undoer": "read, unpost", "Full": "read, write, post"} {
			files["roles/"+strings.ToLower(name)+".yaml"] = "kind: role\nname: " + name + "\npermissions:\n  catalogs:\n    \"*\": [read]\n  registers:\n    \"*\": [read]\n  documents:\n    CashOut: [" + acts + "]\n"
		}
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// users - foydalanuvçilar {login, rol}, birinçisi - administrator; natija - kiriş belgilari.
func (a *app) users(list [][2]string) map[string]string {
	a.t.Helper()
	const pass = "uitest-parol-1"
	tokens := map[string]string{}
	send := func(path string, body map[string]any, out any) {
		a.t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", a.url+"/api/v1"+path, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+tokens[list[0][0]])
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			a.t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			a.t.Fatalf("%s %v: %s", path, body["name"], resp.Status)
		}
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	for _, u := range list {
		var login struct {
			Token string `json:"token"`
		}
		send("/users", map[string]any{"name": u[0], "password": pass, "roles": strings.Split(u[1], ",")}, &struct{}{})
		send("/auth/login", map[string]any{"username": u[0], "password": pass}, &login)
		tokens[u[0]] = login.Token
	}
	return tokens
}

func TestUI_PostRights(t *testing.T) {
	a := rightsApp(t)
	r := a.seed()
	bank := a.create("/catalogs/MoneyPlaces", map[string]any{"title": "Asosiy bank hisobi"})
	in := a.create("/documents/CashIn", map[string]any{"header": map[string]any{"place": bank, "amount": "1000", "date": "2026-01-01T10:00:00Z"}})
	a.call("POST", "/documents/CashIn/"+in+"/post", map[string]any{}, nil)
	now := time.Now()
	today, yesterday := now.Format("2006-01-02")+"T00:01:00Z", now.AddDate(0, 0, -1).Format("2006-01-02")+"T10:00:00Z"
	mk := func(date string, post bool) string {
		t.Helper()
		id := a.create("/documents/CashOut", map[string]any{"header": map[string]any{"place": bank, "amount": "1", "date": date},
			"sections": map[string]any{"goods": []any{map[string]any{"item": r.item, "quantity": "1"}}}})
		if post {
			a.call("POST", "/documents/CashOut/"+id+"/post", map[string]any{}, nil)
		}
		return id
	}
	draft, late, posted, undo := mk(today, false), mk(yesterday, false), mk(today, true), mk(yesterday, true)
	number := func(id string) string { // raqamda hujjat yili bor: yil boşida bugungi va keçagi hujjat har xil sanaladi
		t.Helper()
		var r struct {
			Header struct {
				Number string `json:"number"`
			} `json:"header"`
		}
		a.call("GET", "/documents/CashOut/"+id, nil, &r)
		if r.Header.Number == "" {
			t.Fatalf("%s: raqam yöq", id)
		}
		return r.Header.Number
	}
	postedNo, undoNo := number(posted), number(undo)

	tokens := a.users([][2]string{{"boss", "admin"}, {"cashier", "Cashier"}, {"undoer", "Undoer"}, {"full", "Full"}})

	p := newPage(t, a.url)
	p.expectError("401", "403")
	p.open("/")
	as := func(name, lang string) {
		t.Helper()
		if err := p.eval(fmt.Sprintf(`(localStorage.setItem("irmoq_token", %s), localStorage.setItem("irmoq_lang", %s))`, js(tokens[name]), js(lang)), nil); err != nil {
			t.Fatal(err)
		}
	}
	shown := func(what string, want string) { // körinib turgan buyruqlar
		t.Helper()
		got := p.str(`[...document.querySelectorAll("main [data-cmd]")].filter((e) => e.offsetParent && ["save", "post", "post_close", "unpost", "mark"].includes(e.dataset.cmd)).map((e) => e.dataset.cmd).join(" ")`)
		if got != want {
			t.Errorf("%s: tugmalar %q, kutilgan %q", what, got, want)
		}
	}
	form := func(id string) {
		t.Helper()
		p.open("/#/document/CashOut/" + id)
		p.until("forma", `document.querySelector("main input[type=datetime-local]")`)
	}
	disabled := `document.querySelector("main input[type=datetime-local]").disabled`

	// Kassir: bugungi hujjatni ötkazadi, keyin uni özgartira ham, bekor qila ham, belgilay ham olmaydi.
	as("cashier", "uz-Cyrl")
	form(draft)
	shown("kassir, qoralama", "post save post_close mark")
	p.click("ötkaziş", cmd("post"))
	p.until("ötkazildi, faqat köriş", `document.querySelector("main .posted-readonly")?.offsetParent && `+disabled)
	shown("kassir, ötkazilgan", "")
	p.screenshot("cashier-posted")

	// Keçagi hujjat: sababi har tilda, texnik nomsiz. Bekor qiliş va özgartiriş eski sahifadan yuborilsa ham tuşunarli.
	for lang, want := range map[string][3]string{
		"ru":      {"Нет права проводить документы прошедшей датой", "Нет права отменять проведение", "Нет права изменять проведённый документ"},
		"uz-Cyrl": {"Ўтган сана билан ҳужжат ўтказиш ҳуқуқингиз йўқ", "Ўтказишни бекор қилиш ҳуқуқингиз йўқ", "Ўтказилган ҳужжатни ўзгартириш ҳуқуқингиз йўқ"},
		"uz-Latn": {"Ötgan sana bilan hujjat ötkaziş huquqingiz yöq", "Ötkazişni bekor qiliş huquqingiz yöq", "Ötkazilgan hujjatni özgartiriş huquqingiz yöq"},
		"en":      {"You don't have the right to post documents with a past date", "You don't have the right to unpost", "You don't have the right to change a posted document"},
	} {
		as("cashier", lang)
		p.open("/")
		form(late)
		p.until("til "+lang, fmt.Sprintf(`i18n.lang === %s`, js(lang)))
		p.click("ötkaziş", cmd("post"))
		p.until("rad etildi", `document.querySelector("main .alert.err .err-text")`)
		if got := p.str(`document.querySelector("main .alert.err .err-text").textContent`); !strings.Contains(got, want[0]) || rawText.MatchString(got) {
			t.Errorf("%s, orqa sana: %q", lang, got)
		}
		for i, path := range []string{"unpost", "repost", "deletion-mark"} {
			var got string
			if err := p.eval(fmt.Sprintf(`(async () => { try { await api("POST", "/api/v1/documents/CashOut/%s/%s", { deleted: true }); return "bajarildi"; } catch (e) { return e.message; } })()`, posted, path), &got); err != nil {
				t.Fatal(err)
			}
			if w := want[1+i%2]; !strings.HasPrefix(got, w) {
				t.Errorf("%s, %s: %q, kutilgan %q", lang, path, got, w)
			}
		}
	}
	p.screenshot("cashier-backdate")

	// Röyxat: guruhlab faqat ötkaziş; ötkazilgan qator menyusida bekor qiliş ham, belgilaş ham yöq.
	menu := func(id string) string {
		t.Helper()
		p.click("qator menyusi", fmt.Sprintf(`(() => { const i = [...document.querySelectorAll("main tbody tr")].findIndex((e) => e.textContent.includes(%s)); return document.querySelectorAll("main tbody tr")[i]?.querySelector(".row-act-btn"); })()`, js(id)))
		p.until("menyu", `document.querySelector("[role=menu] button, .row-menu button")`)
		s := p.str(`[...document.querySelectorAll("[role=menu] button, .row-menu button")].map((e) => e.textContent.trim()).join("|")`)
		if err := p.eval(`document.body.click()`, nil); err != nil {
			t.Fatal(err)
		}
		return s
	}
	list := func(name string) {
		t.Helper()
		as(name, "ru")
		p.open("/")
		p.open("/#/document/CashOut")
		p.until("röyxat", `i18n.lang === "ru" && document.querySelectorAll("main tbody tr .row-act-btn").length === 4`)
	}
	list("cashier")
	p.click("hammasini belgilaş", `document.querySelector('main thead input[type="checkbox"]')`)
	if got := p.str(`[...document.querySelectorAll(".group-bar button")].map((e) => e.textContent).join("|")`); got != p.str(`t("doc.group_post")`) {
		t.Errorf("kassir, guruh tugmalari: %q", got)
	}
	p.screenshot("cashier-list")
	yes, no := p.str(`t("doc.unpost")`), p.str(`t("deletion.mark")`)
	if got := menu(postedNo); strings.Contains(got, yes) || strings.Contains(got, no) {
		t.Errorf("kassir, ötkazilgan qator: %q", got)
	}

	// Bekor qiluvçi: ötkazolmaydi va özgartirolmaydi, faqat bekor qiladi (sanasidan qatʼi nazar).
	list("undoer")
	if got := menu(undoNo); !strings.Contains(got, yes) || strings.Contains(got, no) {
		t.Errorf("bekor qiluvçi, ötkazilgan qator: %q", got)
	}
	form(undo)
	shown("bekor qiluvçi", "unpost")
	p.click("bekor qiliş", cmd("unpost"))
	p.until("bekor qilindi", `!document.querySelector('main [data-cmd="unpost"]') && document.querySelector("main input[type=datetime-local]")`)

	// `post` avvalgidek hammasini beradi.
	as("full", "ru")
	p.open("/")
	form(posted)
	shown("post", "post save post_close unpost mark")
	if p.str(disabled) != "false" {
		t.Error("post: ötkazilgan hujjat tahrirlanişi kerak")
	}
	form(late)
	p.click("ötkaziş", cmd("post"))
	p.until("keçagi ötdi", cmd("unpost"))
}

// Rol dizayneri: `post` içidagi amallar belgilangan va özgarmas; çeklaş uçun `post` olinib `post_only` belgilanadi.
func TestUI_RoleDesignerPostRights(t *testing.T) {
	a := rightsApp(t)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt", `document.querySelectorAll("#tree .tl").length > 5`)
	if err := p.eval(`openRoleDesigner("Full")`, nil); err != nil {
		t.Fatal(err)
	}
	box := func(action string) string {
		return fmt.Sprintf(`(() => { for (const b of document.querySelectorAll(".rd-block table")) { const i = [...b.querySelectorAll("th")].findIndex((e) => e.textContent === %s);
		  const tr = [...b.querySelectorAll("tr")].find((e) => e.querySelector("td.k")?.textContent === "CashOut"); if (i > 0 && tr) return tr.children[i].querySelector("input"); } return null; })()`, js(action))
	}
	p.until("post", box("post")+`?.checked`)
	for _, act := range []string{"post_only", "unpost", "edit_posted", "backdate"} {
		p.until(act+" post içida", box(act)+`.checked && `+box(act)+`.disabled && `+box(act)+`.title`)
	}
	p.until("izoh", `[...document.querySelectorAll(".rd-block th")].find((e) => e.textContent === "backdate").title.length > 10`)
	p.screenshot("implied")
	p.click("post olindi", box("post"))
	p.until("bölaklar böş va oçiq", `!`+box("unpost")+`.checked && !`+box("unpost")+`.disabled`)
	p.click("post_only", box("post_only"))
	p.click("backdate", box("backdate"))
	p.click("saqlaş", byText("#workspace button, .toolbar button", `t("cfg.save")`))
	file := filepath.Join(a.schema, "roles", "full.yaml")
	for i := 0; ; i++ {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.Join(strings.Fields(string(data)), " ")
		if strings.Contains(s, "post_only") && strings.Contains(s, "backdate") && !strings.Contains(s, "unpost") {
			break
		}
		if i > 50 {
			t.Fatalf("fayl özgarmadi: %s", data)
		}
		time.Sleep(100 * time.Millisecond)
	}
	p.screenshot("saved")
}
