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
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/internal/apicmd"
	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

var browser *chrome

func TestMain(m *testing.M) {
	if state := os.Getenv(fakeChromeEnv); state != "" {
		os.Exit(fakeChrome(state)) // chromestart_test.go
	}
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
	srv    *api.Server
	token  string // böş emas bölsa call() şu foydalanuvçi nomidan
}

func startApp(t *testing.T) *app { return startAppWith(t, nil) }

// startAppWith - edit sxema nusxasini yuklaşdan oldin özgartiradi.
func startAppWith(t *testing.T, edit func(schemaDir string)) *app {
	t.Helper()
	return startAppFrom(t, "../../cmd/irmoqdemo/schema", edit)
}

// startAppFrom - src papkadagi sxema bilan (masalan configs/savdo).
func startAppFrom(t *testing.T, src string, edit func(schemaDir string)) *app {
	t.Helper()
	dir := testutil.TempDir(t)
	schema := filepath.Join(dir, "schema")
	if err := os.CopyFS(schema, os.DirFS(src)); err != nil {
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
	srv.RunConfigTest = apicmd.RunConfigTest
	srv.AuthPath = filepath.Join(dir, "auth.json")
	ts := newTestServer(t, srv.Routes())
	t.Cleanup(func() {
		srv.StopLive() // oçiq SSE oqimlari Close'ni töxtatib turmasin
		ts.CloseClientConnections()
		ts.Close()
	})
	return &app{t: t, url: ts.URL, schema: schema, eng: eng, srv: srv}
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
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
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
	a.receiptID(r, qty, true)
}

// receiptID - kirim hujjatining id'si; post=false - qoralama.
func (a *app) receiptID(r refs, qty string, post bool) string {
	a.t.Helper()
	id := a.create("/documents/Receipt", map[string]any{
		"header":   map[string]any{"supplier": r.partner},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": qty, "price": "4000.00"}}},
	})
	if post {
		a.call("POST", "/documents/Receipt/"+id+"/post", map[string]any{}, nil)
	}
	return id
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
	// Fokusda töliq röyxat çiqadi, qidiruv natijasi uni almaştirib qatorlarni suradi: şu payt bosilsa «Hammasini körsatiş» ga tuşardi.
	p.until(what+" röyxati saralandi", `(() => { const l = [...document.querySelectorAll(".ref-item")].filter((e) => e.offsetParent); return l.length > 0 && l.every((e) => e.textContent.includes(`+js(title)+`)); })()`)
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

// Sahifadan çiqib qayta kiriş: tark etilgan sahifa jonli oqimni (/api/v1/events) uşlab turmasin. Chrome eski sahifani
// "orqaga" uçun xotirada saqlaydi, bitta serverga esa 6 ta ulaniş beradi - avval 6-kirişda dastur 15 soniyagaça qotardi.
func TestUI_ReopenDoesNotStall(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	limit := waitFor
	for i := 1; i <= 9; i++ {
		start := time.Now()
		p.open("/#/")
		p.until("oqim ulandi", `live.connectedOnce`)
		d := time.Since(start)
		if i == 1 { // bunda ulanişlar hali böş: yuklangan kompyuterda sahifaning öz tezligi şu
			limit = max(5*time.Second, 4*d)
		}
		if d > limit {
			t.Fatalf("%d-kiriş %v davom etdi", i, d.Round(time.Millisecond))
		}
	}
	// "Orqaga" bilan xotiradan qaytgan sahifada oqim yana ulanadi.
	if err := p.eval(`(window.dispatchEvent(new PageTransitionEvent("pagehide", { persisted: true })), live.old = live.ctrl, live.old.signal.aborted || Promise.reject(new Error("oqim uzilmadi")))`, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.eval(`(window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true })), null)`, nil); err != nil {
		t.Fatal(err)
	}
	p.until("oqim qayta ulandi", `live.ctrl !== live.old && !live.ctrl.signal.aborted`)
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

// Kirim asosida sotuv kiritiladi, «Структура подчиненности» oynasida ikkalasi körinadi va ota hujjatga ötiladi.
func TestUI_DocumentStructure(t *testing.T) {
	a := startApp(t)
	r := a.seed()
	receipt := a.create("/documents/Receipt", map[string]any{
		"header":   map[string]any{"supplier": r.partner},
		"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": "3", "price": "4000.00"}}},
	})
	p := newPage(t, a.url)
	p.open("/#/document/Receipt/" + receipt)
	p.click("asosida kiritiş", cmd("based_on:Sale"))
	p.until("yangi sotuv formasi", `location.hash.endsWith("/document/Sale/new")`)
	p.click("saqlaş", cmd("save"))
	p.until("sotuv saqlandi", `location.hash.includes("/document/Sale/") && !location.hash.endsWith("/new")`)
	p.click("bog'liq hujjatlar", cmd("structure"))
	p.until("daraxtda kirim va uning ostida joriy sotuv", `(() => {
	  const rows = [...document.querySelectorAll(".overlay .doc-tree-row")];
	  return rows.length === 2 && rows[0].textContent.includes(metaLbl("documents", "Receipt")) && rows[0].textContent.includes("KIR-") &&
	    rows[1].matches(".doc-tree .doc-tree .current") && rows[1].textContent.includes(metaLbl("documents", "Sale")); })()`)
	p.click("kirimga ötiş", `document.querySelector(".overlay .doc-tree-row a")`)
	p.until("kirim hujjati oçildi, oyna yopildi", `location.hash.endsWith(`+js("/document/Receipt/"+receipt)+`) && !document.querySelector(".overlay")`)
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

// Aralaş tanlovni guruhlab ötkaziş (0.58): avvaldan ötkazilgani xato emas, sabab oddiy tilda (UUID va registr nomisiz),
// röyxat yangilanadi, xulosa esa qoladi.
func TestUI_GroupPostMixed(t *testing.T) {
	a := startAppWith(t, func(dir string) {
		edit := func(file, old, new string) {
			t.Helper()
			path := filepath.Join(dir, file)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			src := strings.ReplaceAll(string(raw), "\r\n", "\n")
			if strings.Count(src, old) != 1 {
				t.Fatalf("%s: %q topilmadi", file, old)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(src, old, new, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		edit("registers/stock.yaml", "    scale: 3\n", "    scale: 3\n    non_negative: true\n")
		edit("documents/sale.yaml", "post_registers: [Stock]\n", "post_registers: [Stock]\npost_question: |\n  if !confirmed && rows[0].price > decimal(\"6000\") && rows[0].price < decimal(\"8000\") { ask(\"Narx baland. Davom etilsinmi?\") }\n")
		edit("documents/sale.yaml", "  need := {}\n", "  need := {}\n  if rows[0].price == \"9000.00\" { reject(\"Narx ruxsat etilganidan baland\") }\n")
	})
	r := a.seed()
	doc := func(name, side, qty, price, date string) string {
		t.Helper()
		return a.create("/documents/"+name, map[string]any{
			"header":   map[string]any{side: r.partner, "date": date},
			"sections": map[string]any{"rows": []any{map[string]any{"item": r.item, "quantity": qty, "price": price}}},
		})
	}
	post := func(name, id string) { a.call("POST", "/documents/"+name+"/"+id+"/post", map[string]any{}, nil) }
	post("Receipt", doc("Receipt", "supplier", "10", "4000.00", "2026-01-01T09:00:00Z"))
	posted := doc("Sale", "customer", "1", "5000.00", "2026-01-02T09:00:00Z")
	post("Sale", posted)
	draft := doc("Sale", "customer", "2", "5000.00", "2026-01-03T09:00:00Z")
	big := doc("Sale", "customer", "100", "5000.00", "2026-01-04T10:04:00Z")
	ask := doc("Sale", "customer", "1", "7000.00", "2026-01-05T09:00:00Z")
	rejected := doc("Sale", "customer", "1", "9000.00", "2026-01-06T09:00:00Z")
	marked := doc("Sale", "customer", "1", "5000.00", "2026-01-07T09:00:00Z")
	a.call("POST", "/documents/Sale/"+marked+"/deletion-mark", map[string]any{"deleted": true}, nil)
	stale := doc("Sale", "customer", "1", "5000.00", "2026-01-08T09:00:00Z")

	p := newPage(t, a.url)
	p.expectError("409")
	p.expectError("422")
	p.open("/#/document/Sale")
	p.until("röyxat oçildi", `document.querySelectorAll('main tbody input[type="checkbox"]').length === 7`)
	if err := p.eval(`(() => { window.confirm = () => false; })()`, nil); err != nil {
		t.Fatal(err)
	}
	all := `document.querySelector('main thead input[type="checkbox"]')`
	p.until("hamma hujjat röyxatda", `document.querySelectorAll('main tbody input[type="checkbox"]').length === 7`)
	post("Sale", stale) // röyxat oçilgandan keyin boşqa odam ötkazgan
	// Jadval na qator belgilanganda, na xulosa çiqqanda joyidan qimirlaydi (0.59; 1C «Окно сообщений» pastda).
	top := func() string {
		return p.str(`String(Math.round(document.querySelector("main thead").getBoundingClientRect().top + window.scrollY))`)
	}
	start := top()
	p.click("hammasini belgilaş", all)
	p.until("tugmalar faol böldi", `[...document.querySelectorAll(".group-bar button")].every((b) => !b.disabled)`)
	if got := top(); got != start {
		t.Errorf("belgilaganda jadval surildi: %s -> %s", start, got)
	}
	p.click("ötkaziş", byText(".group-bar button", `t("doc.group_post")`))
	box := `document.getElementById("group-result")`
	p.until("xulosa", box)
	text := p.str(box + `.querySelector(".group-sum").textContent`)
	want := p.str(`[t("doc.group_ok_post", { n: 1 }), t("doc.group_skip_post", { n: 2 }), t("doc.group_failed_post", { n: 2 }), t("doc.group_marked", { n: 1 }), t("doc.group_cancelled", { n: 1 })].join(", ")`)
	if text != want {
		t.Errorf("xulosa = %q, kutilgan %q", text, want)
	}
	row := func(id string) string {
		return fmt.Sprintf(`[...document.querySelectorAll("#group-result li")].find((e) => e.querySelector('a[href="#/document/Sale/%s"]'))`, id)
	}
	reason := func(id string) string {
		return p.str("(" + row(id) + `)?.querySelector(".group-reason")?.textContent || ""`)
	}
	if got := reason(big); !strings.Contains(got, "Olma") || strings.Contains(got, r.item) || strings.Contains(got, "non_negative") || strings.Contains(got, "Stock") {
		t.Errorf("qoldiq sababi = %q", got)
	}
	if got := reason(rejected); got != "Narx ruxsat etilganidan baland" {
		t.Errorf("skript sababi = %q", got)
	}
	if got := p.str("(" + row(big) + `).textContent`); !strings.Contains(got, "04.01.2026 10:04") || !strings.Contains(got, "SAL-") {
		t.Errorf("raqam va sana yöq: %q", got)
	}
	p.until("belgilangan hujjat alohida", fmt.Sprintf(`document.querySelector('#group-result .group-marked a[href="#/document/Sale/%s"]')`, marked))
	p.until("texnik matn yopiq", "("+row(big)+`).querySelector("details:not([open])")?.textContent.includes("non_negative")`)
	for _, id := range []string{posted, draft, ask, stale} {
		p.until("xato emas: "+id, "!"+row(id))
	}
	badge := func(key string, n int) {
		t.Helper()
		p.until(fmt.Sprintf("%s: %d ta", key, n), fmt.Sprintf(`[...document.querySelectorAll("main tbody tr")].filter((e) => e.textContent.includes(t(%s))).length === %d`, js(key), n))
	}
	badge("status.posted", 3)
	p.until("xulosa röyxat yangilangaç ham bor", box)
	if got := top(); got != start {
		t.Errorf("xulosa jadvalni surdi: %s -> %s", start, got)
	}
	p.until("panel ekran pastida", `Math.abs(`+box+`.getBoundingClientRect().bottom - innerHeight) < 2`)
	p.until("öşa matn burçakda takrorlanmaydi", `document.getElementById("toast").hidden`)
	// Ötmagan ikkitasi qizil va belgilangan holda qoladi: tuzatib, tugmani yana bosiş kifoya.
	ticked := `[...document.querySelectorAll("main tbody tr")].filter((e) => e.querySelector("input[type=checkbox]").checked).map((e) => e.dataset.id).sort().join()`
	red := `[...document.querySelectorAll("main tbody tr.post-failed")].map((e) => e.dataset.id).sort().join()`
	two := []string{big, rejected}
	sort.Strings(two)
	for what, js := range map[string]string{"belgilangan": ticked, "qizil": red} {
		if got := p.str(js); got != strings.Join(two, ",") {
			t.Errorf("%s qatorlar = %q, kutilgan %q", what, got, two)
		}
	}
	p.screenshot("post")
	for _, lang := range []string{"uz-Cyrl", "uz-Latn", "en", "ru"} { // eng uzun matnda ham belgilaş jadvalni surmasin
		if err := p.eval(`localStorage.setItem("irmoq_lang", `+js(lang)+`); initI18n().then(() => { state.groupResult.node = null; return render(); })`, nil); err != nil {
			t.Fatal(err)
		}
		p.until("panel matni "+lang, `i18n.lang === `+js(lang)+` && document.querySelector("#group-result strong").textContent === t("doc.group_messages") &&
		  document.querySelector(".group-bar .muted").textContent === t("doc.group_selected", { n: 2 })`)
		with := top()
		if err := p.eval(`document.querySelector(".group-bar .muted").textContent = ""`, nil); err != nil {
			t.Fatal(err)
		}
		if got := top(); got != with {
			t.Errorf("%s: belgilaş jadvalni suradi: %s -> %s", lang, got, with)
		}
		p.screenshot("post", lang)
	}
	p.click("panel qatori", "("+row(big)+`).querySelector(".group-reason")`)
	p.until("jadvalda şu hujjat ajraldi", `document.querySelector("main tr.msg-row")?.dataset.id === "`+big+`"`)
	// Bittasi boşqa joyda tuzatilib ötkazildi: u paneldan ham, belgilanganlardan ham çiqadi.
	a.call("POST", "/documents/Receipt/"+doc("Receipt", "supplier", "200", "4000.00", "2026-01-01T10:00:00Z")+"/post", map[string]any{}, nil)
	post("Sale", big)
	if err := p.eval(`render()`, nil); err != nil {
		t.Fatal(err)
	}
	badge("status.posted", 4)
	p.until("tuzatilgani paneldan çiqdi", "!"+row(big)+" && "+row(rejected))
	if got := p.str(ticked); got != rejected {
		t.Errorf("tuzatilgandan keyin belgilangan = %q", got)
	}
	p.click("panelni yopiş", box+`.querySelector(".icon-btn")`)
	p.until("panel yopildi, qizil belgi ketdi", "!"+box+` && !document.querySelector("tr.post-failed")`)

	// Bekor qiliş: 4 ta ötkazilgani çiqariladi, qolganlari ötkazilmagan - xato emas, şuning uçun panel oçilmaydi.
	p.click("hammasini belgilaş", all)
	p.click("bekor qiliş", byText(".group-bar button", `t("doc.group_unpost")`))
	p.until("bekor qiliş xulosasi", `!document.getElementById("toast").hidden && document.getElementById("toast").textContent === [t("doc.group_ok_unpost", { n: 4 }), t("doc.group_skip_unpost", { n: 3 })].join(", ") && !`+box)
	badge("status.posted", 0)
	p.screenshot("unpost")

	// Boşqa bölimga ötilsa xulosa yöqoladi.
	p.open("/#/document/Receipt")
	p.until("boşqa röyxat", `document.querySelector("main h1")?.textContent === lbl(metaOf("documents", "Receipt")) && !`+box)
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
		if err := os.WriteFile(path, append(raw, "\n    non_negative: true\nsequence: true\n"...), 0o644); err != nil {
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

// 6. Konfigurator (internet yöq holatda): obyekt nomi özgartiriladi, "▶" bilan darhol kuçga kiradi.
func TestUI_ConfiguratorRenameAndApply(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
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

// Sahifa yuklanguniça yozilgan daraxt qidiruvi (tinglovçi ulanmagan payt) ham işlaydi. Yuklama ostida yuqoridagi test
// şu sababli yiqilgan edi (2026-12-25).
func TestUI_ConfiguratorEarlySearch(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5`)
	p.until("oldindan yozilgan qidiruv", `(() => { document.getElementById("tree-search").value = "Units"; setupTreeToolbar(); return true; })()`)
	p.until("topildi", `(renderTree(), [...document.querySelectorAll("#tree .tl")].some((e) => e.textContent === "Units"))`)
}

// Kod muharriri (2026-12-26): Monaco dastur içidan yuklanadi (testda internet yopiq), xato qatorda çiqadi, maydon va
// modul funksiyalari taklif qilinadi, F12 modul faylini oçadi, "Testlar" oynasi testni bajaradi.
func TestUI_ConfiguratorCodeEditor(t *testing.T) {
	a := startApp(t)
	write := func(rel, text string) {
		t.Helper()
		f := filepath.Join(a.schema, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("modules/pay.tengo", "// split - summani n qismga böladi.\nsplit := func(total, n) {\n\treturn total\n}\nexport {split: split}\n")
	write("processors/calc.yaml", "kind: processor\nname: Calc\nparams:\n  - {name: note, type: string, length: 50}\nscript_inline: |\n  p := import(\"pay\")\n  x := p.split(10, 2)\n  log(\"ok\")\n")
	write("tests/smoke.tengo", "assert.equal(1, 1, \"bir\")\nassert.equal(1, 2, \"ikki\")\n")
	a.call("POST", "/configurator/reload", map[string]any{}, nil)

	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5`)
	p.until("fayl oçildi", `openText("processors/calc.yaml").then(() => !!(window.monaco && editor && editor.getModel()))`)

	// Xato qatorda: 8-qatorga nomaʼlum nom yoziladi.
	p.until("matn özgardi", `(editor.executeEdits("t", [{ range: new monaco.Range(8, 3, 8, 6), text: "lgo" }]), true)`)
	marks := `monaco.editor.getModelMarkers({ owner: "irmoq" })`
	p.until("belgi", marks+`.some((m) => m.startLineNumber === 8 && m.startColumn === 3 && m.message.includes("lgo"))`)
	p.until("panel", `document.querySelector("#problems .pb-row.warning .pb-loc")?.textContent === "processors/calc.yaml:8"`)
	p.until("bekor qilindi", `(editor.trigger("t", "undo"), !state.tabs.get("processors/calc.yaml").dirty)`)
	p.until("belgi yöqoldi", marks+`.length === 0 && document.getElementById("problems").hidden`)

	// Takliflar: params. - işlov parametrlari, p. - modul funksiyasi.
	sugg := func(line, col int, want string) string {
		return fmt.Sprintf(`loadLangRef().then((ref) => { const m = editor.getModel(), pos = new monaco.Position(%d, %d); return (codeSuggestions(m, pos, m.getLineContent(%d).slice(0, %d), null, ref) || []).some((x) => x.label === %q); })`, line, col, line, col-1, want)
	}
	p.until("modul taklifi", sugg(7, 10, "split"))
	// query. - metodlar va privileged; query.privileged. - oşa metodlar (qator çeklovisiz sörov).
	widget := func(text, want, not string) {
		t.Helper()
		p.until("yozildi "+text, fmt.Sprintf(`(editor.focus(), editor.executeEdits("t", [{ range: new monaco.Range(8, 3, 8, editor.getModel().getLineMaxColumn(8)), text: %q }]), editor.setPosition({ lineNumber: 8, column: %d }), editor.trigger("t", "editor.action.triggerSuggest", {}), true)`, text, 3+len(text)))
		rows := `[...document.querySelectorAll(".suggest-widget.visible .monaco-list-row .label-name")].map((x) => x.textContent)`
		p.until("taklif "+text, fmt.Sprintf(`((r) => r.includes(%q) && r.includes("run") && !r.includes(%q))(%s)`, want, not, rows))
		p.until("yopildi "+text, `(editor.trigger("t", "hideSuggestWidget", {}), !document.querySelector(".suggest-widget.visible"))`)
	}
	widget("query.", "privileged", "round")
	widget("query.privileged.", "find", "privileged")
	p.until("qaytarildi", `(editor.executeEdits("t", [{ range: new monaco.Range(8, 3, 8, editor.getModel().getLineMaxColumn(8)), text: 'log("ok")' }]), true)`)
	p.until("tarif", `definitionAt(editor.getModel(), new monaco.Position(7, 11)).then((d) => d && d.path === "modules/pay.tengo" && d.line === 2)`)
	p.until("F12", `(editor.setPosition({ lineNumber: 7, column: 11 }), editor.trigger("t", "editor.action.revealDefinition", null), true)`)
	p.until("modul oçildi", `state.activePath === "modules/pay.tengo" && editor.getPosition().lineNumber === 2`)

	// Testlar: muvaffaqiyatsiz tekşiruv nomi va kutilgan qiymat körinadi.
	p.until("test tugmasi", `!document.getElementById("testsbtn").hidden`)
	p.click("Testlar", `document.getElementById("testsbtn")`)
	p.click("test", `document.querySelector('button[data-test="smoke"]')`)
	p.until("natija", `document.querySelector(".ts-state.err") && document.querySelector(".ts-out").textContent.includes("ikki")`)
}

// Konfigurator: obyekt amallari va qidiruv (2026-12-26) - tez oçiş, matn qidiruvi, nom özgartiriş, öçiriş rad etilişi.
func TestUI_ConfiguratorObjectTools(t *testing.T) {
	a := startApp(t)
	report := "kind: report\nname: ToolTest\nsource: Register.Stock\ncolumns: [item, quantity]\n"
	if err := os.WriteFile(filepath.Join(a.schema, "reports", "tool_test.yaml"), []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && (state.files || []).length > 5`)

	// Ctrl+P: qisqartma böyiça.
	key := func(code, key string, shift bool) string {
		return fmt.Sprintf(`(document.body.dispatchEvent(new KeyboardEvent("keydown", { code: %q, key: %q, ctrlKey: true, shiftKey: %v, bubbles: true, cancelable: true })), true)`, code, key, shift)
	}
	p.until("Ctrl+P", key("KeyP", "p", false))
	p.fill("tez oçiş", `document.querySelector("[data-quick]")`, "tooltest")
	p.until("topildi", `document.querySelector(".quick-row.active b")?.textContent === "ToolTest"`)
	p.click("natija", `document.querySelector(".quick-row.active")`)
	p.until("fayl oçildi", `state.activePath === "reports/tool_test.yaml" && !!editor`)

	// Matn qidiruvi: natija bosilsa qator oçiladi.
	p.until("Ctrl+Shift+F", key("KeyF", "F", true))
	p.fill("qidiruv", `document.querySelector("#search-panel input")`, "name: ToolTest")
	p.until("natija", `document.querySelectorAll("#search-panel .us-row").length === 1`)
	p.click("qator", `document.querySelector("#search-panel .us-row")`)
	p.until("qatorga ötdi", `editor.getPosition().lineNumber === 2`)

	// Nom: oçiq tab yangi faylga almaşadi, daraxtda yangi nom.
	p.until("nom oynasi", `renameObject("report", "ToolTest").then(() => !!document.querySelector("[data-rename]"))`)
	p.fill("yangi nom", `document.querySelector("[data-rename]")`, "ToolRenamed")
	p.click("nom", `document.querySelector(".rn-line button")`)
	p.until("köçdi", `state.activePath === "reports/tool_renamed.yaml" && !state.tabs.has("reports/tool_test.yaml") && !!treeItem("report", "ToolRenamed") && !treeItem("report", "ToolTest")`)
	p.until("▶ belgisi", `document.getElementById("play").classList.contains("pending")`)

	// Öçiriş: işlatilayotgan registr öçmaydi (joylari körinadi), hisobot öçadi.
	p.expectError("400 (Bad Request)")
	p.until("öçiriş oynasi", `deleteObject("register", "Stock").then(() => document.querySelectorAll(".cfg-modal .us-row").length > 3)`)
	p.click("öçiriş", `document.querySelector("[data-delete]")`)
	p.until("rad etildi", `!!document.querySelector(".cfg-modal p.err")?.textContent && !!treeItem("register", "Stock")`)
	p.until("oyna yopildi", `(document.querySelector(".cfg-modal-head button").click(), !document.querySelector(".cfg-modal"))`)
	p.until("hisobot oynasi", `deleteObject("report", "ToolRenamed").then(() => !!document.querySelector("[data-delete]"))`)
	p.click("öçiriş", `document.querySelector("[data-delete]")`)
	p.until("öçdi", `!treeItem("report", "ToolRenamed") && !state.tabs.has("reports/tool_renamed.yaml")`)
	if _, err := os.Stat(filepath.Join(a.schema, "reports", "tool_renamed.yaml")); err == nil {
		t.Error("fayl qoldi")
	}
}

// Forma dizayneri (2026-12-26): jonli körinişda suriş va kenglik, boşqa formaga nusxa, şablon, on_change kodi.
func TestUI_ConfiguratorFormDesigner(t *testing.T) {
	a := startApp(t)
	for _, name := range []string{"sale", "receipt"} { // demo hujjatda sarlavha maydoni kam
		f := filepath.Join(a.schema, "documents", name+".yaml")
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		extra := "\nheader:\n  - {name: note_a, type: string, optional: true}\n  - {name: note_b, type: string, optional: true}\n  - {name: only_" + name + ", type: string, optional: true}\n"
		out := strings.Replace(strings.ReplaceAll(string(b), "\r\n", "\n"), "\nheader:\n", extra, 1)
		if !strings.Contains(out, "only_"+name) {
			t.Fatalf("%s: header topilmadi", name)
		}
		if err := os.WriteFile(f, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5`)
	p.until("hujjat formasi", `(openObject("document", "Sale", "forms"), true)`)
	p.until("jonli köriniş", `!!(ft && ft.frame && ft.frame.contentDocument && ft.frame.contentDocument.querySelector("[data-fpath]"))`)
	// Sun'iy siçqonça: element markazidan (yoki tutqiçdan) nuqtagaça.
	p.until("yordamçi", `(window.fdoc = () => ft.frame.contentDocument, window.fnode = (n) => ftPathOf(ftFindField(ft.layout, n)),
		window.ftFindField = (items, n) => { for (const it of items) { if (it.kind === "field" && it.name === n) return it; const r = ftFindField(it.items || [], n); if (r) return r; } return null; },
		window.fbox = (n) => fdoc().querySelector('[data-fpath="' + fnode(n) + '"]').getBoundingClientRect(),
		window.fdrag = (x1, y1, x2, y2, target) => { const w = ft.frame.contentWindow, d = fdoc();
			const ev = (type, x, y) => (target || d.elementFromPoint(x, y) || d.body).dispatchEvent(new w.PointerEvent(type, { clientX: x, clientY: y, button: 0, pointerId: 1, bubbles: true, cancelable: true }));
			ev("pointerdown", x1, y1); ev("pointermove", x1 + 10, y1 + 10); ev("pointermove", x2, y2); ev("pointerup", x2, y2); }, true)`)

	p.until("şablon", `(ftTemplate("columns"), ft.layout[0].name === "columns")`)
	p.until("körinişga yetdi", `!!fdoc().querySelector('[data-fpath="0/1"]')`)
	p.until("surildi", `(() => {
		const from = ft.layout[0].items[0].items[0].name, right = ft.layout[0].items[1];
		const to = right.items.map((x) => x.name).find((n) => fdoc().querySelector('[data-fpath="' + fnode(n) + '"]'));
		const a = fbox(from), b = fbox(to);
		window.moved = [from, to];
		fdrag(a.left + 5, a.top + 5, b.left + 5, b.bottom - 2);
		return true; })()`)
	p.until("yangi örnida", `(() => { const names = ft.layout[0].items[1].items.map((x) => x.name); return names.indexOf(moved[0]) === names.indexOf(moved[1]) + 1; })()`)
	p.until("qayta çizildi", `fdoc().querySelector(".fp-sel")?.dataset.fpath === fnode(moved[0])`)
	p.until("kenglik", `(() => {
		const el = fdoc().querySelector(".fp-sel"), r = el.getBoundingClientRect();
		el.dispatchEvent(new ft.frame.contentWindow.PointerEvent("pointermove", { clientX: r.left + 5, clientY: r.top + 5, bubbles: true }));
		const g = fdoc().querySelector(".fp-grip"), b = g.getBoundingClientRect();
		if (g.hidden) return false;
		fdrag(b.left + 4, b.top + 4, b.left - 60, b.top + 4, g);
		return true; })()`)
	p.until("kenglik yozildi", `ftFindField(ft.layout, moved[0]).width > 0`)

	// Guruh nusxasi boşqa hujjatga: undagi yöq maydonlar qöyilmaydi, saqlaş xatosiz.
	p.until("nusxa", `(ftPick("0"), ftCopy(), ft.dirty = false, true)`)
	p.until("boşqa hujjat", `(openObject("document", "Receipt", "forms"), true)`)
	p.until("dizayner", `ft && ft.name === "Receipt" && !!ft.onChange`)
	p.until("qöyildi", `(ft.layout = [], ft.sel = null, ftPaste(), ft.layout.length === 1 && ft.layout[0].items.length === 2)`)
	p.until("begona maydon yöq", `[...ftUsed().f].every((n) => ft.fields.some((f) => f.name === n)) && ftUsed().f.size > 0`)
	p.until("saqlandi", `(ftSave(), true)`)
	p.until("özgariş qolmadi", `ft && !ft.dirty`)

	// on_change kodi şu yerning özida.
	p.until("kod oynasi", `(ftHandler([...ftUsed().f][0]), window.hkey = [...ftUsed().f][0], !!document.querySelector("[data-handler-save]"))`)
	p.until("muharrir", `monaco.editor.getEditors().some((e) => e.getDomNode()?.closest(".cfg-modal"))`)
	p.until("yozildi", `(monaco.editor.getEditors().find((e) => e.getDomNode()?.closest(".cfg-modal")).setValue("// uitest\n"), true)`)
	p.click("saqlaş", `document.querySelector("[data-handler-save]")`)
	p.until("saqlandi", `!document.querySelector(".cfg-modal") && ft.onChange[hkey] === "// uitest\n"`)
	b, err := os.ReadFile(filepath.Join(a.schema, "documents", "receipt.yaml"))
	if err != nil || !strings.Contains(string(b), "// uitest") || !strings.Contains(string(b), "layout:") {
		t.Errorf("fayl: %v\n%s", err, b)
	}
}

// C-F6: xossalar oynasidagi ötkaziş skriptida boşqa turdagi skript nomi xato bölib belgilanadi, özinikisi - yöq.
func TestUI_ConfiguratorScriptPlace(t *testing.T) {
	a := startApp(t)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && (state.files || []).length > 5`)
	p.until("harakatlar", `(ow.open || openObject("document", "Sale", "scripts", "script_inline"), ow.editors.length > 0)`)
	marks := `monaco.editor.getModelMarkers({ resource: ow.editors[0].getModel().uri })`
	p.until("matn yozildi", `(ow.editors[0].setValue("x := movements\ny := catalogs\n"), true)`)
	p.until("xato belgisi", `((m) => m.length === 1 && m[0].startLineNumber === 2 && m[0].severity === monaco.MarkerSeverity.Error &&
		m[0].message === t("cfg.check_wrong_place", { name: "catalogs", where: "processor, http" }))(`+marks+`)`)
}

// Mavzu, panel ölçami, bog'lanişlar sxemasi va sörov konstruktori (2026-12-26).
func TestUI_ConfiguratorViewAndQuery(t *testing.T) {
	a := startApp(t)
	report := "kind: report\nname: QueryTest\nquery: |\n  SELECT i.title AS title FROM Catalog.Items AS i\n"
	if err := os.WriteFile(filepath.Join(a.schema, "reports", "query_test.yaml"), []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "/configurator/reload", map[string]any{}, nil)
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && (state.files || []).length > 5`)

	// Mavzu: tanlov asosiy dastur bilan bitta kalitda, muharrir ham almaşadi.
	p.until("muharrir", `openText("documents/sale.yaml").then(() => !!editor)`)
	for _, mode := range []string{"light", "dark"} {
		p.until("mavzu "+mode, fmt.Sprintf(`(localStorage.getItem("irmoq_theme") === %q || document.getElementById("themebtn").click(), document.documentElement.dataset.theme === %q)`, mode, mode))
		p.until("muharrir "+mode, fmt.Sprintf(`!!document.querySelector("#editor .monaco-editor.%s, .monaco-editor.%s")`, map[string]string{"light": "vs", "dark": "vs-dark"}[mode], map[string]string{"light": "vs", "dark": "vs-dark"}[mode]))
	}

	// Panel eni sahifa qayta oçilganda ham saqlanadi.
	width := `Math.round(document.getElementById("tree-panel").getBoundingClientRect().width)`
	p.until("kengaytirildi", `(() => { const b = document.querySelector("#tree-panel > .splitter"), r = b.getBoundingClientRect(), x = r.left + 3;
		const ev = (type, cx) => b.dispatchEvent(new PointerEvent(type, { clientX: cx, clientY: 300, button: 0, pointerId: 1, bubbles: true, cancelable: true }));
		ev("pointerdown", x); ev("pointermove", x + 60); ev("pointerup", x + 60);
		return `+width+` === 320; })()`)
	p.open("/configurator")
	p.until("saqlangan en", width+` === 320 && document.documentElement.dataset.theme === "dark" && document.querySelectorAll("#tree .tl").length > 5`)

	// Bog'lanişlar: hujjat -> registr; kartaga bosilsa öşa obyekt markazga keladi.
	p.until("sxema", `showRelations("document", "Sale").then(() => !!document.querySelector('.rel-r [data-rel="register/Stock"]'))`)
	p.click("registr", `document.querySelector('.rel-r [data-rel="register/Stock"]')`)
	p.until("registr markazda", `document.querySelector(".rel-self").dataset.rel === "register/Stock" && !!document.querySelector('.rel-l [data-rel="document/Sale"] .rel-writes') && document.querySelectorAll(".rel-line").length > 1`)
	p.until("belgilar joyida", `[...document.querySelectorAll(".rel-card")].every((c) => c.querySelector("svg"))`)
	p.click("umumiy sxema", `document.querySelector("[data-rel-all]")`)
	p.until("hujjatlar", `!document.querySelector(".rel-self") && !!document.querySelector('.rel-l [data-rel="document/Receipt"]')`)
	p.until("yopildi", `(document.querySelector(".cfg-modal-head button").click(), !document.querySelector(".cfg-modal"))`)

	// Konstruktor yasagan matnni haqiqiy dvijok qabul qiladi: har manba va har virtual jadval, hamma ustun bilan.
	p.until("sörovlar bajarildi", `(window.qcBad = undefined, (async () => {
		await loadQuerySchema();
		const now = new Date().toISOString(), vals = { AsOf: now, From: "2020-01-01T00:00:00Z", To: now }, bad = [];
		const mk = (path, virtual, period, used) => ({ path, virtual, period, alias: qcAlias(path, used), join: "LEFT", on: "" });
		const run = async (tables, agg) => {
			const fields = tables.flatMap((tb) => qcColumns(tb).map((c) => ({ expr: tb.alias + "." + c.name, alias: tb.alias + "_" + c.name, agg: agg && qcNumeric(c) ? "SUM" : "", type: c.type })));
			const query = qcText({ tables, fields, where: [], order: [{ alias: fields[0].alias, desc: true }], distinct: false, limit: 3 }), params = {};
			for (const m of query.matchAll(/&(\w+)/g)) params[m[1]] = vals[m[1]];
			try { await api("POST", "/api/v1/query", { query, params, max_rows: 5 }); } catch (e) { bad.push(query + " => " + e.message); }
		};
		let n = 0;
		const all = querySchema.relations.flatMap((r) => ["", ...(r.virtual || [])].map((v) => [r.name, v]));
		for (const [path, v] of all) {
			for (const period of path.startsWith("Register.") && /Turnover$/.test(v) ? ["", "month"] : [""]) for (const agg of [false, true]) { n++; await run([mk(path, v, period, new Set())], agg); }
		}
		for (const [path, v] of all) for (const o of ["Catalog.Items", "Register.Stock"]) { // taklif qilingan ulaş
			const x = mk(path, v, "", new Set()), y = mk(o, "", "", new Set([x.alias]));
			y.on = qcJoinOn(y, [x]);
			if (y.on) { n++; await run([x, y]); }
		}
		window.qcBad = n < 15 ? "kam: " + n : bad.join("\n");
		return true;
	})())`)
	if bad := p.str(`window.qcBad`); bad != "" {
		t.Errorf("konstruktor sörovlari:\n%s", bad)
	}

	// Hisobot: konstruktordagi tanlov sörov matni örniga tuşadi.
	p.until("hisobot", `openReportDesigner("QueryTest").then(() => !!rd && !!rdQueryEditor)`)
	p.click("konstruktor", `document.querySelector("[data-qc-open]")`)
	p.until("mavjud sörov oçildi", `document.querySelector("[data-qc-sql]")?.textContent.includes("i.title AS title")`)
	p.click("tozalaş", `document.querySelector("[data-qc-clear]")`)
	p.click("qoldiq jadvali", `document.querySelector('[data-qc-table="Register.Stock.Balance"]')`)
	p.click("tovar", `document.querySelector('[data-qc-col="s.item"]')`)
	p.click("miqdor", `document.querySelector('[data-qc-col="s.quantity_balance"]')`)
	p.click("yig'indi", `(document.querySelector('[data-qc-agg="s.quantity_balance"]').value === "SUM" || ((s) => { s.value = "SUM"; s.dispatchEvent(new Event("change")); })(document.querySelector('[data-qc-agg="s.quantity_balance"]')), document.querySelector("[data-qc-run]"))`)
	p.until("natija", `!!document.querySelector("[data-qc-ok]")`)
	p.until("almaştirişga rozi", `(window.confirm = () => true, true)`)
	p.click("qöyiş", `document.querySelector("[data-qc-insert]")`)
	p.until("matn", `rd.p.query.replace(/\s+/g, " ") === "SELECT s.item AS item, SUM(s.quantity_balance) AS quantity_balance FROM Register.Stock.Balance(&AsOf) AS s GROUP BY s.item"`)

	// Kod: Tengo'da query.run(...), YAML'dagi query: içida matnning özi.
	p.until("skript joyi", `(() => {
		const m = monaco.editor.createModel("name: X\nquery: |\n  SELECT 1\nscript_inline: |\n  a := 1\n", YAML_LANG);
		const ok = !inScript(m, 3) && inScript(m, 5) && !inScript(m, 1);
		m.dispose();
		return ok; })()`)
}

// Markdown içidagi kod bölagi (```yaml, ```json), HTML tegi va HTML çop şakli: Konfigurator tarqatmada yöq til faylini söramaydi.
// Avval AGENTS.md oçilsa yaml.js uçun 404 çiqardi, TestUI_ConfiguratorViewAndQuery ham şundan vaqti-vaqti bilan yiqilardi.
func TestUI_ConfiguratorMarkdownBlocks(t *testing.T) {
	md := "# X\n\n```yaml\nkind: catalog\n```\n\n```tengo\nreject(\"x\")\n```\n\n```json\n{\"a\": 1}\n```\n\n<style>p { color: red }</style>\n<script>let a = 1</script>\n\n# Y\n"
	a := startAppWith(t, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "BLOCKS.md"), []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	p := newPage(t, a.url)
	p.open("/configurator")
	p.until("daraxt yuklandi", `document.querySelectorAll("#tree .tl").length > 5 && (state.files || []).length > 5`)
	for _, f := range []string{"AGENTS.md", "BLOCKS.md"} {
		p.until(f, `openFile(`+js(f)+`).then(() => state.activePath === `+js(f)+` && editor.getModel().getLanguageId() === "markdown")`)
		p.until("bölaklar", `(monaco.editor.tokenize(editor.getValue(), "markdown"), true)`)
	}
	// YAML bölagi öz tilimiz bilan böyaladi, blokdan keyingi sarlavha yana Markdown.
	if got := p.str(`(() => { const l = monaco.editor.tokenize(editor.getValue(), "markdown"); return [l[3][0].type, l[3][0].language, l[7][0].language, l[11][0].language, l[17][0].type].join(" "); })()`); got != "type irmoq-yaml tengo markdown keyword.md" {
		t.Errorf("böyaş: %s", got)
	}
	p.until("HTML çop şakli", `(ow.open || openObject("document", "Sale", "templates", "InvoiceHTML"), ow.editors.some((e) => e.getValue().includes("<")))`)
	// Monaco til faylini darhol emas, böyaş paytida söraydi: hamma sörov tugagaç röyxat olinadi.
	p.until("sörovlar tinçidi", `new Promise((ok) => setTimeout(() => ok(true), 1000))`)
	if got := p.str(`performance.getEntriesByType("resource").map((e) => e.name).filter((n) => /basic-languages|vs\/language/.test(n) && !n.endsWith("/markdown.js")).join(" ")`); got != "" {
		t.Errorf("tarqatmada yöq fayl söraldi: %s", got)
	}
}
