// Package uitest - örnatilgan veb-interfeysning asosiy ssenariylari haqiqiy Chrome'da (2026-12-22).
//
// Standart holatda ÖTKAZIB YUBORILADI (Chrome talab qiladi); işga tuşiriş:
//
//	IRMOQ_UITEST=1 go test ./internal/uitest
//
// Demo sxema (cmd/irmoqdemo/schema) nusxasi va vaqtinçalik SQLite bazada, har test öz serveri bilan. Matnlar
// tarjima kaliti orqali topiladi (sahifaning öz t() funksiyasi) - sözlar özgarsa test buzilmaydi. Har test oxirida
// brauzer konsolida kutilmagan xato bölsa ham yiqiladi. Yiqilgan testning rasmi: IRMOQ_UITEST_ARTIFACTS=<papka>.
package uitest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

var browser *chrome

func TestMain(m *testing.M) {
	if os.Getenv("IRMOQ_UITEST") == "" {
		fmt.Println("uitest: IRMOQ_UITEST=1 berilmagan - brauzer testlari ötkazib yuborildi")
		os.Exit(0)
	}
	slog.SetDefault(slog.New(slog.DiscardHandler)) // har sörov yozuvi test natijasini körsatmay qöyadi
	// Ataylab yoqilgan bölsa Chrome yöqligi - xato: CI'da testlar jim ötib ketmasin.
	bin := chromePath()
	if bin == "" {
		fmt.Println("uitest: Chrome topilmadi (CHROME=<yöl> bering)")
		os.Exit(1)
	}
	var err error
	if browser, err = startChrome(bin); err != nil {
		fmt.Println("uitest:", err)
		os.Exit(1)
	}
	code := m.Run()
	browser.stop()
	os.Exit(code)
}

type app struct {
	t      *testing.T
	url    string
	schema string // sxemaning yoziladigan nusxasi (Konfigurator testi uçun)
	eng    *sqlite.Engine
}

func startApp(t *testing.T) *app { return startAppWith(t, nil) }

// startAppWith - edit sxema nusxasini yuklaşdan oldin özgartiradi.
func startAppWith(t *testing.T, edit func(schemaDir string)) *app {
	t.Helper()
	dir := testutil.TempDir(t)
	schema := filepath.Join(dir, "schema")
	if err := os.CopyFS(schema, os.DirFS("../../cmd/irmoqdemo/schema")); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(schema)
	}
	reg, err := metadata.LoadDir(schema)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := sqlite.Open(filepath.Join(dir, "irmoq.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ctx := context.Background()
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg); err != nil {
		t.Fatal(err)
	}
	if err := eng.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	srv := api.NewServer(reg, eng)
	srv.SchemaDir = schema
	srv.AuthPath = filepath.Join(dir, "auth.json")
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(func() {
		srv.StopLive() // oçiq SSE oqimlari Close'ni töxtatib turmasin
		ts.CloseClientConnections()
		ts.Close()
	})
	return &app{t: t, url: ts.URL, schema: schema, eng: eng}
}

// call - tayyorlov va natijani tekşiriş uçun API çaqiruvi (brauzersiz).
func (a *app) call(method, path string, body, out any) {
	a.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, a.url+"/api/v1"+path, rd)
	if err != nil {
		a.t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		a.t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			a.t.Fatal(err)
		}
	}
}

func (a *app) create(path string, body any) string {
	a.t.Helper()
	var r struct {
		ID string `json:"id"`
	}
	a.call("POST", path, body, &r)
	return r.ID
}

type refs struct{ item, partner string }

// seed - bitta tovar va bitta kontragent.
func (a *app) seed() refs {
	a.t.Helper()
	unit := a.create("/catalogs/Units", map[string]any{"title": "dona"})
	return refs{
		item:    a.create("/catalogs/Items", map[string]any{"title": "Olma", "unit": unit, "price": "5000.00"}),
		partner: a.create("/catalogs/Counterparties", map[string]any{"title": "Bozor MCHJ", "tin": "123456789"}),
	}
}

// receipt - ötkazilgan kirim hujjati (omborda qty dona bölişi uçun).
func (a *app) receipt(r refs, qty string) {
	a.t.Helper()
	id := a.create("/documents/Receipt", map[string]any{
		"header":   map[string]any{"supplier": r.partner},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": qty, "price": "4000.00"}}},
	})
	a.call("POST", "/documents/Receipt/"+id+"/post", map[string]any{}, nil)
}

// --- sahifa elementlari (JS ifodalari) ---

func cmd(key string) string {
	return fmt.Sprintf(`document.querySelector('main [data-cmd="%s"]')`, key)
}

func byText(sel, textExpr string) string {
	return fmt.Sprintf(`[...document.querySelectorAll(%s)].find((e) => e.offsetParent && e.textContent.trim() === %s)`, js(sel), textExpr)
}

// field - forma maydoni: yorlig'i obyekt maydonining joriy tildagi nomi bilan bir xil element yonidagi kiritiş.
func field(kind, obj, name string) string {
	list := map[string]string{"catalogs": "fields", "documents": "header"}[kind]
	return fmt.Sprintf(`(() => { const f = metaOf(%s, %s).%s.find((x) => x.name === %s);
	  const l = [...document.querySelectorAll("main label")].find((e) => e.textContent.replace("*", "").trim() === lbl(f));
	  const box = l && (l.querySelector("input:not([type=hidden]),select,textarea") ? l : l.nextElementSibling);
	  return box && (box.matches("input,select,textarea") ? box : box.querySelector("input:not([type=hidden]),select,textarea")); })()`,
		js(kind), js(obj), list, js(name))
}

// cell - tabel qismi katagi (0 dan; birinçi ustun - tartib raqami).
func cell(row, col int) string {
	return fmt.Sprintf(`document.querySelectorAll("main tbody tr")[%d]?.children[%d]?.querySelector("input:not([type=hidden])")`, row, col+1)
}

// pickRef - maʼlumotnoma maydoni: matn yoziladi, çiqqan röyxatdan şu nomli element bosiladi.
func (p *page) pickRef(what, el, title string) {
	p.t.Helper()
	p.fill(what, el, title)
	p.click(what+" röyxatidagi "+title, byText(".ref-item", js(title)))
	p.until(what+" tanlandi", "("+el+").value === "+js(title))
}

func (p *page) toast(key string) {
	p.t.Helper()
	p.until("xabar "+key, fmt.Sprintf(`!document.getElementById("toast").hidden && document.getElementById("toast").textContent.includes(t(%s))`, js(key)))
}

// ---------------------------------------------------------------------------
// Ssenariylar
// ---------------------------------------------------------------------------

// 1. Boş sahifa, menyudan röyxatga ötiş va tilni almaştiriş.
func TestUI_NavigationAndLanguage(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	p.open("/")
	p.until("menyu çizildi", `document.querySelector('#nav a[href="#/document/Sale"]') && document.querySelector('#nav a[href="#/document/Expense"]')`)
	link := `[...document.querySelectorAll("#nav a")].find((e) => e.getAttribute("href") === "#/catalog/Items")`
	p.click("menyuda tovarlar", link)
	p.until("tovarlar röyxati", `document.querySelector("main h1")?.textContent === lbl(metaOf("catalogs", "Items"))`)
	ru := p.str(`document.querySelector("main h1").textContent`)

	p.click("tizim menyusi", `document.getElementById("sys-btn")`)
	p.click("til tanlagiçi", `document.querySelector("#sys-menu #lang")`)
	// <select> röyxati brauzerning öz oynasi - bosib bölmaydi, qiymat hodisa bilan qöyiladi.
	if err := p.eval(`(() => { const s = document.getElementById("lang"); s.value = "en"; s.dispatchEvent(new Event("change")); })()`, nil); err != nil {
		t.Fatal(err)
	}
	p.until("inglizça sarlavha", `document.documentElement.lang === "en" && document.querySelector("main h1")?.textContent === "Items"`)
	if ru == "Items" {
		t.Errorf("standart til ruscha bölişi kerak edi: %q", ru)
	}
}

// 2. Maʼlumotnoma elementi forma orqali yaratiladi va röyxatda körinadi.
func TestUI_CatalogItemCreate(t *testing.T) {
	a := startApp(t)
	a.create("/catalogs/Units", map[string]any{"title": "dona"})
	p := newPage(t, a.url)
	p.open("/#/catalog/Items/new")
	p.fill("nomi", field("catalogs", "Items", "title"), "Nok")
	p.pickRef("birligi", field("catalogs", "Items", "unit"), "dona")
	p.fill("narxi", field("catalogs", "Items", "price"), "1 234,50")
	p.click("saqlaş", cmd("save"))
	p.until("röyxatda körindi", `location.hash === "#/catalog/Items" && document.querySelector("main table")?.textContent.includes("Nok")`)

	var rows []map[string]any
	a.call("GET", "/catalogs/Items", nil, &rows)
	if len(rows) != 1 || rows[0]["price"] != "1234.50" {
		t.Fatalf("bazadagi element: %v", rows)
	}
}

// 3. Hujjat: yaratiş, ötkaziş, harakatlar, hisobotdagi qoldiq, bekor qiliş.
func TestUI_DocumentPostReportUnpost(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	p := newPage(t, a.url)
	p.open("/#/document/Receipt/new")
	p.pickRef("taʼminotçi", field("documents", "Receipt", "supplier"), "Bozor MCHJ")
	p.pickRef("tovar", cell(0, 0), "Olma")
	p.fill("miqdor", cell(0, 1), "10")
	p.fill("narx", cell(0, 2), "4000")
	p.click("saqlaş va ötkaziş", cmd("post"))
	p.toast("doc.posted_toast")
	p.until("harakatlar körindi", `document.querySelectorAll("main .effect-chip").length === 2`)
	id := p.str(`location.hash.split("/").pop()`)

	stock := func(want string) {
		t.Helper()
		var raw json.RawMessage
		a.call("GET", "/registers/Stock/balances?hide_zero=true", nil, &raw)
		if got := string(raw); (want == "") != !strings.Contains(got, r.item) || !strings.Contains(got, want) {
			t.Errorf("ombor qoldig'i %q kutilgan, javob: %s", want, got)
		}
	}
	stock("10.000")

	p.open("/#/report/StockByItem")
	p.click("hisobotni tuziş", byText("main button", `t("common.show")`))
	p.until("hisobotda tovar va qoldiq", `[...document.querySelectorAll("main tbody tr")].some((tr) => tr.textContent.includes("Olma") && tr.textContent.includes("10"))`)

	p.open("/#/document/Receipt/" + id)
	p.click("ötkazişni bekor qiliş", cmd("unpost"))
	p.toast("doc.unposted_toast")
	p.until("harakatlar yöqoldi", `!document.querySelector("main .effect-chip")`)
	stock("")
}

// 4. Qoldiqdan köp sotuv rad etiladi: sabab körinadi, hujjat qoralama bölib BIR nusxada saqlanadi.
func TestUI_RejectedSaleStaysDraft(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	a.receipt(r, "3")
	p := newPage(t, a.url)
	p.expectError("422") // rad etilgan /post sörovining konsol yozuvi
	p.open("/#/document/Sale/new")
	p.pickRef("xaridor", field("documents", "Sale", "customer"), "Bozor MCHJ")
	p.pickRef("tovar", cell(0, 0), "Olma")
	p.fill("miqdor", cell(0, 1), "5")
	p.fill("narx", cell(0, 2), "6000")
	p.click("saqlaş va ötkaziş", cmd("post"))
	p.until("rad sababi körindi", `document.querySelector("main .alert.err")?.textContent.includes("qoldiq yetarli emas")`)

	// Miqdor tuzatilib qayta ötkaziladi - ikkinçi hujjat yaratilmaydi.
	p.until("saqlangan hujjat sahifasi", `!location.hash.endsWith("/new")`)
	p.fill("miqdor", cell(0, 1), "2")
	p.click("ötkaziş", cmd("post"))
	p.toast("doc.posted_toast")
	var docs []struct {
		Posted bool `json:"posted"`
	}
	a.call("GET", "/documents/Sale", nil, &docs)
	if len(docs) != 1 || !docs[0].Posted {
		t.Fatalf("bitta ötkazilgan sotuv kutilgan: %+v", docs)
	}
}

// Guruhlab ötkaziş xronologik, bekor qiliş teskari tartibda (0.56.1): röyxatda yangisi tepada turadi.
func TestUI_GroupPostOrder(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	names := map[string]string{} // id -> nom
	for _, d := range []struct{ name, date string }{
		{"A", "2026-02-10T09:00:00Z"}, {"B", "2026-02-10T09:00:00Z"}, {"C", "2026-01-05T09:00:00Z"}, {"D", "2026-03-01T09:00:00Z"},
	} {
		names[a.create("/documents/Receipt", map[string]any{
			"header":   map[string]any{"supplier": r.partner, "date": d.date},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "1", "price": "4000.00"}}},
		})] = d.name
	}
	order := func() string {
		t.Helper()
		var rows []map[string]any
		a.call("GET", "/documents/Receipt", nil, &rows)
		sort.Slice(rows, func(i, j int) bool { return fmt.Sprint(rows[i]["updated_at"]) < fmt.Sprint(rows[j]["updated_at"]) })
		out := ""
		for _, row := range rows {
			out += names[fmt.Sprint(row["id"])]
		}
		return out
	}
	p := newPage(t, a.url)
	p.open("/#/document/Receipt")
	run := func(key, badge string) {
		t.Helper()
		all := `document.querySelector('main thead input[type="checkbox"]')`
		p.until("röyxat", all)
		p.click("hammasini belgilaş", all)
		p.click(key, byText(".group-bar button", "t("+js(key)+")"))
		p.until("natija "+key, fmt.Sprintf(`[...document.querySelectorAll("main tbody tr")].filter((e) => e.textContent.includes(t(%s))).length === 4`, js(badge)))
	}
	run("doc.group_post", "status.posted")
	if got := order(); got != "CABD" {
		t.Errorf("ötkaziş tartibi = %s (kutilgan CABD)", got)
	}
	run("doc.group_unpost", "status.draft")
	if got := order(); got != "DBAC" {
		t.Errorf("bekor qiliş tartibi = %s (kutilgan DBAC)", got)
	}
}

// Ketma-ketlikni tiklaş (0.56.2): öz vaqtida qoldiq yetmagan hujjat qolganlarini töxtatmaydi va oxirida ögohlantiriş
// bölib çiqadi; 0.56.1 qoldirgan navbat «Davom etiş» bilan tugaydi, haqiqatan ötmaydigani yolğiz qoladi.
func TestUI_Repost(t *testing.T) {
	a := startAppWith(t, func(dir string) { // demoda qoldiq faqat bugungi sanada (skriptda) tekşiriladi
		path := filepath.Join(dir, "registers", "stock.yaml")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(raw, "\n    non_negative: true\n"...), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	r := a.seed()
	doc := func(name, side, qty, date string, post bool) string {
		t.Helper()
		id := a.create("/documents/"+name, map[string]any{
			"header":   map[string]any{side: r.partner, "date": date},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": qty, "price": "4000.00"}}},
		})
		if post {
			a.call("POST", "/documents/"+name+"/"+id+"/post", map[string]any{}, nil)
		}
		return id
	}
	doc("Receipt", "supplier", "10", "2026-01-10T15:45:00Z", true)
	early := doc("Sale", "customer", "5", "2026-01-10T10:04:00Z", true)
	doc("Sale", "customer", "2", "2026-01-20T09:00:00Z", true)

	p := newPage(t, a.url)
	late := fmt.Sprintf(`document.querySelector('#repost-late a[href="#/document/Sale/%s"]')`, early)
	run, cont := byText("main button", `t("repost.run")`), byText("main button", `t("repost.continue")`)
	p.open("/#/repost")
	p.click("qayta ötkaziş", run)
	p.until("kun içidagi tartib ogohlantirişi", late+` && document.querySelectorAll("#repost-late a").length === 1 && !document.getElementById("repost-failed")`)
	p.until("tepadagi holat yangilandi", `document.getElementById("repost-status").textContent === t("repost.ok")`)
	p.click("hujjatga ötiş", late)
	p.until("hujjat oçildi", fmt.Sprintf(`location.hash === "#/document/Sale/%s" && document.querySelector('main [data-cmd="unpost"]')`, early))
	p.open("/#/")
	p.open("/#/repost")
	p.until("natija qaytib kelganda ham bor", late)
	p.until("natija vaqti mahalliy soatda", `(async () => { const at = (await api("GET", "/api/v1/repost")).last.at; return document.querySelector("main").textContent.includes(t("repost.last", { date: localTime(at) })); })()`)

	// 0.56.1 qoldirgan töxtagan navbat: ikki qoralama, birinçisi hamma qoldiqdan köp.
	big := doc("Sale", "customer", "100", "2026-02-01T09:00:00Z", false)
	small := doc("Sale", "customer", "1", "2026-02-02T09:00:00Z", false)
	queue := fmt.Sprintf(`{"from":"2026-02-01T09:00:00Z","items":[{"doc":"Sale","id":%q,"period":"2026-02-01T09:00:00Z"},{"doc":"Sale","id":%q,"period":"2026-02-02T09:00:00Z"}]}`, big, small)
	for k, v := range map[string]string{"repost_queue": queue, "sequence_from": "2026-02-01T09:00:00Z"} {
		if err := a.eng.SetSetting(context.Background(), k, v); err != nil {
			t.Fatal(err)
		}
	}
	p.open("/#/")
	p.open("/#/repost")
	p.click("davom etiş", cont)
	p.until("faqat haqiqatan ötmaydigani qoldi", fmt.Sprintf(`document.querySelectorAll("#repost-failed a").length === 1 && document.querySelector('#repost-failed a[href="#/document/Sale/%s"]')`, big))
	p.until("davom tugmasi qoldi", cont+" && !"+run)
	p.until("holatda bitta hujjat", `document.getElementById("repost-status").textContent.includes(t("repost.pending", { n: 1 }))`)
	posted := func(id string) bool {
		t.Helper()
		var d struct {
			Header struct {
				Posted bool `json:"posted"`
			} `json:"header"`
		}
		a.call("GET", "/documents/Sale/"+id, nil, &d)
		return d.Header.Posted
	}
	if posted(big) || !posted(small) || !posted(early) {
		t.Errorf("ötkazilgan: katta=%v kiçik=%v erta=%v", posted(big), posted(small), posted(early))
	}

	// Boşqa sahifada boşlangan qayta ötkaziş: tugmalar yöq, tugagaç sahifa özi yangilanadi.
	if err := p.eval(`(() => { const orig = window.fetch; window.busy = true; window.fetch = async (...x) => {
	  const res = await orig(...x);
	  if (!String(x[0].url || x[0]).endsWith("/api/v1/repost") || !window.busy) return res;
	  const b = await res.json(); b.running = true; return new Response(JSON.stringify(b), { status: 200, headers: { "Content-Type": "application/json" } });
	}; location.hash = "#/"; })()`, nil); err != nil {
		t.Fatal(err)
	}
	p.until("boş sahifa", `!document.getElementById("repost-failed")`)
	if err := p.eval(`location.hash = "#/repost"`, nil); err != nil {
		t.Fatal(err)
	}
	p.until("jarayon ketmoqda", `document.getElementById("repost-running") && ![...document.querySelectorAll("main button")].some((e) => e.offsetParent)`)
	if err := p.eval(`window.busy = false`, nil); err != nil {
		t.Fatal(err)
	}
	p.until("tugagaç natija", `!document.getElementById("repost-running") && document.getElementById("repost-failed")`)
}

// 5. Kiriş oynasi va rol: notöğri parol rad etiladi, omborçi faqat öz bölimlarini köradi.
func TestUI_LoginAndRole(t *testing.T) {
	a := startApp(t)
	// Birinçi foydalanuvçi administrator böladi va kirişni yoqadi; keyingisini şu administrator yaratadi.
	const pass = "uitest-parol-1"
	a.call("POST", "/users", map[string]any{"name": "boss", "password": pass, "roles": []string{"admin"}}, nil)
	var login struct {
		Token string `json:"token"`
	}
	a.call("POST", "/auth/login", map[string]any{"username": "boss", "password": pass}, &login)
	body, _ := json.Marshal(map[string]any{"name": "keeper", "password": pass, "roles": []string{"Storekeeper"}})
	req, _ := http.NewRequest("POST", a.url+"/api/v1/users", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+login.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		t.Fatalf("omborçi yaratilmadi: %s", resp.Status)
	}

	p := newPage(t, a.url)
	p.expectError("401")
	p.open("/")
	user, pw := `document.querySelector(".login-card input[type=text]")`, `document.querySelector(".login-card input[type=password]")`
	submit := `document.querySelector(".login-card button[type=submit]")`
	p.fill("login", user, "keeper")
	p.fill("parol", pw, "notögri-parol")
	p.click("kiriş", submit)
	p.until("rad etildi", `document.querySelector(".login-card .alert.err")?.offsetParent`)
	p.fill("parol", pw, pass)
	p.click("kiriş", submit)
	p.until("omborçi kirdi", `!document.querySelector(".login-card") && document.querySelector(".user-chip")?.textContent === "keeper"`)
	p.until("kirim menyuda", `document.querySelector('#nav a[href="#/document/Receipt"]')`)
	for _, h := range []string{"#/document/Sale", "#/document/Expense"} {
		if p.str(fmt.Sprintf(`!!document.querySelector('#nav a[href="%s"]')`, h)) != "false" {
			t.Errorf("omborçi menyusida %s bölmasligi kerak", h)
		}
	}
}

// 6. Konfigurator (Monaco'siz, internet yöq holatda): obyekt nomi özgartiriladi, "▶" bilan darhol kuçga kiradi.
func TestUI_ConfiguratorRenameAndApply(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	p.expectError("cdn.jsdelivr.net") // Monaco CDN'dan yuklanadi, testda internet ataylab yopiq
	p.open("/configurator")
	p.fill("daraxt qidiruvi", `document.getElementById("tree-search")`, "Units")
	p.click("Units", `[...document.querySelectorAll("#tree .tl")].find((e) => e.textContent === "Units")`)
	syn := `[...document.querySelectorAll("#objwin .ow-row")].find((e) => e.querySelector("label")?.textContent === "ru")?.querySelector("input")`
	p.fill("ruscha nomi", syn, "Единицы (тест)")
	p.click("saqlaş", `document.querySelector("#objwin .ow-save")`)
	p.until("saqlandi", `document.querySelector("#objwin .ow-save").disabled && document.getElementById("status").textContent`)
	data, err := os.ReadFile(filepath.Join(a.schema, "catalogs", "units.yaml"))
	if err != nil || !strings.Contains(string(data), "Единицы (тест)") {
		t.Fatalf("fayl özgarmadi: %v\n%s", err, data)
	}
	p.click("▶", `document.getElementById("play")`)
	p.until("sxema qöllandi", `fetch("/api/v1/metadata").then((r) => r.json()).then((m) => m.catalogs.find((c) => c.name === "Units").synonyms.ru === "Единицы (тест)")`)
}
