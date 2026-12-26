package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Yarimta qoralama öqiladigan joylar (0.60, A3 2-bosqiç): röyxat, bosma şakl, "asosida kiritiş", hisobot.
func draftViewReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	doc := func(name, extra string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("kind: document\nname: " + name + "\n" + extra + draftFields + draftPost)}
	}
	const layout = "print_forms:\n" +
		"  - {name: Plain, heading: \"[{words:amount}] [{words:sum:rows.quantity}] [{partner.title}]\"}\n" +
		"  - name: Sheet\n    layout:\n      columns: [40, 40]\n      areas:\n        - name: a\n          rows:\n            - cells: [{text: \"S={amount};\"}, {text: \"P={partner};\"}]\n" +
		"  - name: Script\n    layout:\n      columns: [80]\n      areas:\n        - name: a\n          rows:\n            - cells: [{text: \"{x}\"}]\n" +
		"      script: |\n        if header.title == \"yöl\" { reject(\"yol yoq\") }\n        sheet.put(layout.area(\"a\", {x: string(decimal(header.amount) * 2)}))\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/partners.yaml": {Data: []byte("kind: catalog\nname: Partners\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/debts.yaml": {Data: []byte("kind: register\nname: Debts\ntype: balance\ndimensions:\n  - {name: partner, type: ref, ref: Catalog.Partners}\n" +
			"lock_order: [partner]\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\nsequence: true\n")},
		"documents/plain.yaml": doc("Plain", layout),
		"documents/deal.yaml":  doc("Deal", "incomplete_drafts: true\nlist_totals: [rows.quantity]\n"+layout),
		"documents/loose.yaml": {Data: []byte("kind: document\nname: Loose\nheader:\n  - {name: amount, type: decimal, precision: 18, scale: 2, optional: true}\nprint_forms:\n  - {name: Plain, heading: \"{words:amount}\"}\n")},
		"documents/copy.yaml": {Data: []byte("kind: document\nname: Copy\nheader:\n  - {name: partner, type: ref, ref: Catalog.Partners}\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n" +
			"tabular_sections:\n  rows:\n    - {name: item, type: ref, ref: Catalog.Partners}\n    - {name: quantity, type: decimal, precision: 18, scale: 2}\nbased_on:\n  - source: Deal\n    script_inline: |\n" +
			"      if source.title == \"yöl\" { reject(\"yol yoq\") }\n      fill.header.set({partner: source.partner, amount: source.amount})\n      for r in rows { fill.rows.add({item: r.item, quantity: r.quantity}) }\n" +
			"      if source.title == \"hisob\" { fill.header.set({amount: decimal(source.amount) * 2}) }\n")},
		"reports/orders.yaml": {Data: []byte("kind: report\nname: Orders\nquery: |\n  SELECT o.partner.title AS partner, o.amount AS amount, o.amount * 2 AS twice, o.kind AS kind, o.due AS due\n  FROM Document.Deal AS o ORDER BY o.partner.title, o.amount\n  TOTALS SUM(amount), SUM(twice) BY OVERALL, partner\n")},
		"roles/clerk.yaml":    {Data: []byte("kind: role\nname: Clerk\npermissions:\n  documents: {\"*\": [read, write, post]}\n  catalogs: {\"*\": [read]}\nhidden_fields:\n  documents:\n    Deal: [amount]\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_IncompleteDraftViews(t *testing.T) {
	var srv *Server
	runIncompleteDraftViews(t, testServerSQLiteReg(t, draftViewReg(t), nil, func(s *Server) { srv = s }), &srv)
}

func TestIntegration_IncompleteDraftViews(t *testing.T) {
	var srv *Server
	runIncompleteDraftViews(t, testServerPostgresReg(t, draftViewReg(t), nil, func(s *Server) { srv = s }), &srv)
}

// blankNames - "blanks" belgisi: "title rows[1].item /2" (oxiri - hammasi neçta), belgi yöq bölsa "".
func blankNames(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	return missingNames(map[string]any{"info": m}) + fmt.Sprintf(" /%v", m["total"])
}

func draftList(t *testing.T, url string) []map[string]any {
	t.Helper()
	resp, body := getHTML(t, url)
	var out []map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d %s", url, resp.StatusCode, body)
	}
	return out
}

func runIncompleteDraftViews(t *testing.T, ts *httptest.Server, srv **Server) {
	e := &repostEnv{t: t, ts: ts, srv: *srv}
	type m = map[string]any
	partner := e.create("catalogs/Partners", m{"title": "Hamkor"})
	full := m{"partner": partner, "title": "x", "amount": "5", "due": "2026-01-01T00:00:00Z", "kind": "a", "urgent": false, "date": "2026-02-01T10:00:00Z"}
	okRows := m{"rows": []any{m{"item": partner, "quantity": "2"}}}
	half := e.create("documents/Deal", m{"incomplete": true, "header": m{"title": "", "urgent": true, "partner": partner}, "sections": m{"rows": []any{m{"item": partner, "quantity": "2"}, m{"item": partner}, m{}}}})
	empty := e.create("documents/Deal", m{"incomplete": true, "header": m{"title": "yöl", "urgent": false}})
	calc := e.create("documents/Deal", m{"incomplete": true, "header": m{"title": "hisob", "urgent": false, "partner": partner}})
	draft := e.create("documents/Deal", m{"header": full, "sections": okRows})
	done := e.create("documents/Deal", m{"header": full, "sections": okRows})
	marked := e.create("documents/Deal", m{"incomplete": true, "header": m{"title": "", "urgent": false}})
	if code, b := e.call("POST", "documents/Deal/"+done+"/post", m{}); code != 200 {
		t.Fatalf("ötkaziş: %d %v", code, b)
	}
	if code, b := e.call("POST", "documents/Deal/"+marked+"/deletion-mark", m{"deleted": true}); code >= 300 {
		t.Fatalf("belgilaş: %d %v", code, b)
	}
	// Ötkazilgan hujjatda keyingi relizda qöşilgan majburiy maydon böş bölişi mumkin - bu "yarimta" emas.
	old := e.create("documents/Deal", m{"header": full})
	if code, b := e.call("POST", "documents/Deal/"+old+"/post", m{}); code != 200 {
		t.Fatalf("ötkaziş: %d %v", code, b)
	}
	if _, err := (*srv).Store.(interface{ DB() *sql.DB }).DB().Exec("UPDATE " + postgres.DocumentTable("Deal") + " SET kind = NULL WHERE id = '" + old + "'"); err != nil {
		t.Fatal(err)
	}

	const halfBlanks, emptyBlanks = "title amount due kind reason rows[2].quantity /8", "partner amount due kind /4"
	want := map[string]string{half: halfBlanks, empty: emptyBlanks, calc: "amount due kind /3", draft: "", done: "", old: "", marked: ""}

	// 1. Röyxat: yarimta qoralama belgilangan (qatorlari ham tekşiriladi), qolganlari - yöq.
	list := draftList(t, ts.URL+"/api/v1/documents/Deal?include_deleted=true")
	if len(list) != len(want) {
		t.Fatalf("röyxat: %d ta", len(list))
	}
	for _, r := range list {
		if got := blankNames(r["_blanks"]); got != want[r["id"].(string)] {
			t.Errorf("röyxat %v: %q, kutilgan %q", r["title"], got, want[r["id"].(string)])
		}
	}
	id := e.create("documents/Plain", m{"header": full})
	if r := draftList(t, ts.URL+"/api/v1/documents/Plain")[0]; r["id"] != id || r["_blanks"] != nil {
		t.Errorf("kaliti yöq hujjat: %v", r)
	}
	// Hujjatning özi: hammasi.
	for id, w := range want {
		_, b := e.call("GET", "documents/Deal/"+id, nil)
		if id == half {
			w = "title amount due kind reason rows[2].quantity rows[3].item rows[3].quantity /8"
		}
		if got := blankNames(b["blanks"]); got != w {
			t.Errorf("hujjat: %q, kutilgan %q", got, w)
		}
	}

	// 2. Bosma şakl: böş summa "nol söm" bölmaydi, bor qismi çiqadi; kaliti yöq hujjatda avvalgidek.
	values := func(id string) string {
		_, b := e.call("GET", "documents/Deal/"+id+"/print-values?form=Plain&lang=ru", nil)
		v := b["values"].(m)
		return fmt.Sprintf("%v|%v|%v", v["words:amount"], v["words:sum:rows.quantity"], v["partner.title"])
	}
	if got := values(empty); got != "|Ноль сумов 00 тийинов|" {
		t.Errorf("böş: %q", got)
	}
	if got := values(half); !strings.HasPrefix(got, "|Два сума") || !strings.HasSuffix(got, "|Hamkor") {
		t.Errorf("yarimta: %q", got)
	}
	blankRow := e.create("documents/Deal", m{"incomplete": true, "header": m{"title": "", "urgent": false}, "sections": m{"rows": []any{m{"item": partner}}}})
	if got := values(blankRow); got != "||" {
		t.Errorf("qator böş: %q", got)
	}
	loose := e.create("documents/Loose", m{"header": m{}})
	if _, b := e.call("GET", "documents/Loose/"+loose+"/print-values?form=Plain&lang=ru", nil); b["values"].(m)["words:amount"] != "Ноль сумов 00 тийинов" {
		t.Errorf("kaliti yöq hujjatning bosma şakli özgardi: %v", b)
	}
	code, b := e.call("GET", "documents/Deal/"+half+"/print-sheet?form=Sheet", nil)
	if s := fmt.Sprint(b); code != 200 || !strings.Contains(s, "S=;") || !strings.Contains(s, "P=Hamkor;") {
		t.Errorf("varaq: %d %v", code, b)
	}
	// Skriptli şakl böş maydonda yiqildi - sababi aytiladi; muallifning rad javobi va töliq hujjatdagi xato özgarmaydi.
	code, b = e.call("GET", "documents/Deal/"+calc+"/print-sheet?form=Script", nil)
	if code != 422 || b["code"] != "incomplete_document" || missingNames(b) != "amount due kind" {
		t.Errorf("skriptli şakl: %d %v", code, b)
	}
	if !strings.Contains(fmt.Sprint(b["error"]), "decimal") {
		t.Errorf("skript xatosi yöqoldi: %v", b["error"])
	}
	if code, b = e.call("GET", "documents/Deal/"+empty+"/print-sheet?form=Script", nil); b["code"] != "rejected" {
		t.Errorf("reject: %d %v", code, b)
	}
	if code, b = e.call("GET", "documents/Deal/"+draft+"/print-sheet?form=Script", nil); code != 200 {
		t.Errorf("töliq hujjat: %d %v", code, b)
	}

	// 3. Asosida kiritiş: bor maydonlar ötadi va asos yarimtaligi aytiladi; skript yiqilsa - sababi.
	based := func(src string) (int, m) {
		return e.call("POST", "documents/Copy/based-on", m{"source": "Deal", "source_id": src})
	}
	code, b = based(half)
	h, _ := b["header"].(m)
	if code != 200 || h["partner"] != partner || h["amount"] != nil || blankNames(b["source_blanks"]) != "title amount due kind reason rows[2].quantity rows[3].item rows[3].quantity /8" {
		t.Errorf("asosida: %d %v", code, b)
	}
	if rows := b["sections"].(m)["rows"].([]any); len(rows) != 3 || rows[0].(m)["quantity"] == nil || rows[1].(m)["quantity"] != nil {
		t.Errorf("asosida qatorlar: %v", rows)
	}
	code, b = based(calc)
	if code != 422 || b["code"] != "incomplete_document" || missingNames(b) != "amount due kind" {
		t.Errorf("asosida, skript yiqildi: %d %v", code, b)
	}
	if code, b = based(empty); b["code"] != "rejected" {
		t.Errorf("asosida, reject: %d %v", code, b)
	}
	if code, b = based(draft); code != 200 || b["source_blanks"] != nil {
		t.Errorf("töliq asos: %d %v", code, b)
	}

	// 4. Hisobot: böş havolali va summali qoralama yöqolmaydi, yig'indi buzilmaydi.
	code, b = e.call("GET", "reports/Orders", nil)
	s := fmt.Sprint(b)
	if code != 200 || !strings.Contains(s, "key:Hamkor level:partner") || !strings.Contains(s, "level:OVERALL totals:[15.00 30.00]") {
		t.Fatalf("hisobot: %d %v", code, b)
	}
	code, b = e.call("POST", "query", m{"query": "SELECT COUNT(*) AS n, SUM(o.amount) AS s, SUM(o.amount * 2) AS d FROM Document.Deal AS o"})
	if code != 200 || !strings.Contains(fmt.Sprint(b["rows"]), "8 15.00 30.00") {
		t.Errorf("yig'indi: %d %v", code, b)
	}
	code, b = e.call("POST", "query", m{"query": "SELECT COUNT(*) AS n FROM Document.Deal AS x WHERE x.posted"}) // BUILD_APP.md dagi maslahat
	if code != 200 || !strings.Contains(fmt.Sprint(b["rows"]), "[2]") {
		t.Errorf("faqat ötkazilganlari: %d %v", code, b)
	}
}

// Yaşirin maydon: belgi bor, nomi yöq.
func TestSQLite_IncompleteDraftHidden(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteReg(t, draftViewReg(t), nil, func(s *Server) { s.AuthPath = path })
	e := &repostEnv{t: t, ts: ts}
	type m = map[string]any
	partner := e.create("catalogs/Partners", m{"title": "Hamkor"})
	id := e.create("documents/Deal", m{"incomplete": true, "header": m{"title": "x", "urgent": false, "partner": partner, "due": "2026-01-01T00:00:00Z", "kind": "a"}})
	if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/users", "", m{"name": "admin", "password": "Admin-12345", "roles": []string{"Clerk"}}); code >= 300 {
		t.Fatalf("admin: %d %v", code, b)
	}
	tok := rbacLogin(t, ts.URL, "admin", "Admin-12345")
	if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/users", tok, m{"name": "kotib", "password": "Kotib-12345", "roles": []string{"Clerk"}}); code >= 300 {
		t.Fatalf("kotib: %d %v", code, b)
	}
	tok = rbacLogin(t, ts.URL, "kotib", "Kotib-12345")
	code, b := rbacCall(t, http.MethodGet, ts.URL+"/api/v1/documents/Deal/"+id, tok, nil)
	if s := fmt.Sprint(b["blanks"]); code != 200 || b["blanks"] == nil || strings.Contains(s, "amount") {
		t.Errorf("yaşirin maydon: %d %v", code, b)
	}
	// Töliq hujjat yaşirin maydoni olib taşlangani uçun yarimta körinmaydi.
	if code, b = rbacCall(t, "PUT", ts.URL+"/api/v1/documents/Deal/"+id, rbacLogin(t, ts.URL, "admin", "Admin-12345"), m{"header": m{"amount": "5"}}); code >= 300 {
		t.Fatalf("töldiriş: %d %v", code, b)
	}
	if code, b = rbacCall(t, http.MethodGet, ts.URL+"/api/v1/documents/Deal/"+id, tok, nil); code != 200 || b["blanks"] != nil {
		t.Errorf("töliq hujjat: %d %v", code, b)
	}
	if code, b = rbacCall(t, http.MethodGet, ts.URL+"/api/v1/documents/Deal/"+id+"/print-sheet?form=Script", tok, nil); b["code"] == "incomplete_document" {
		t.Errorf("töliq hujjat yarimta deb aytildi: %d %v", code, b)
	}
}
