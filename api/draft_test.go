package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Töliq bölmagan qoralama (0.59, A3; 1C «Записать»): `incomplete_drafts: true` hujjat majburiy maydonlari böş holda ham
// saqlanadi, ötkaziş esa hammasini talab qiladi.
const draftFields = `header:
  - {name: partner, type: ref, ref: Catalog.Partners}
  - {name: title, type: string, length: 20}
  - {name: amount, type: decimal, precision: 18, scale: 2}
  - {name: due, type: timestamp}
  - {name: kind, type: enum, values: [a, b]}
  - {name: urgent, type: bool}
  - {name: reason, type: string, length: 20, optional: true, required_when: [{field: urgent, equals: true}]}
  - {name: sign, type: string, length: 40, optional: true}
  - {name: total, type: decimal, precision: 18, scale: 2, formula: "sum(rows.quantity)"}
tabular_sections:
  rows:
    - {name: item, type: ref, ref: Catalog.Partners}
    - {name: quantity, type: decimal, precision: 18, scale: 2}
`

const draftPost = `post_registers: [Debts]
script_inline: |
  if header.title == "yiqil" { x := decimal("son emas") }
  movements.Debts.add({movement_kind: "receipt", partner: header.partner, amount: decimal(header.amount)})
`

func draftReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	doc := func(name, extra string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("kind: document\nname: " + name + "\n" + extra + draftFields + draftPost)}
	}
	const on = "incomplete_drafts: true\n"
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/partners.yaml": {Data: []byte("kind: catalog\nname: Partners\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/debts.yaml": {Data: []byte("kind: register\nname: Debts\ntype: balance\ndimensions:\n  - {name: partner, type: ref, ref: Catalog.Partners}\n" +
			"lock_order: [partner]\nresources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\nsequence: true\n")},
		"documents/plain.yaml": doc("Plain", ""),
		"documents/order.yaml": doc("Order", on+"before_write: |\n  if object.title == \"bad\" { reject(\"yomon nom\") }\n"),
		"documents/ask.yaml":   doc("Ask", on+"post_question: |\n  ask(\"Aniqmi?\")\n"),
		"documents/bill.yaml": doc("Bill", on+"post_external:\n  transport: server\n  timeout: 1s\n  result_fields: [sign]\n"+
			"  prepare: |\n    result({sign: \"CHEK\"})\n  finish: |\n    x := 1\n"),
		"documents/billc.yaml": doc("BillC", on+"post_external:\n  transport: client\n  timeout: 1s\n  result_fields: [sign]\n"+
			"  prepare: |\n    result({sign: \"CHEK\"})\n  finish: |\n    x := 1\n"),
		"documents/contract.yaml": doc("Contract", on+"approval:\n  require_for_post: true\n  steps:\n    - {name: head, role: Manager}\n"),
		"exchange/branches.yaml":  {Data: []byte("kind: exchange_plan\nname: Branches\nsynonyms: {ru: \"Филиалы\"}\ncontent: [Catalog.Partners, Document.Order]\n")},
		"roles/manager.yaml":      {Data: []byte("kind: role\nname: Manager\npermissions:\n  documents: {\"*\": [read]}\n")},
		"processors/make.yaml": {Data: []byte("kind: processor\nname: Make\nparams:\n  - {name: partner, type: ref, ref: Catalog.Partners}\nscript_inline: |\n" +
			"  documents.Order.add({header: {partner: params.partner, title: \"\", amount: \"1\", due: \"2026-01-01T00:00:00Z\", kind: \"a\", urgent: false}, post: true})\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_IncompleteDrafts(t *testing.T) {
	var srv *Server
	runIncompleteDrafts(t, testServerSQLiteReg(t, draftReg(t), nil, func(s *Server) { srv = s }), &srv)
}

func TestIntegration_IncompleteDrafts(t *testing.T) {
	var srv *Server
	runIncompleteDrafts(t, testServerPostgresReg(t, draftReg(t), nil, func(s *Server) { srv = s }), &srv)
}

// missingNames - xato javobidagi töldirilmagan maydonlar: "title rows[1].item".
func missingNames(b map[string]any) string {
	info, _ := b["info"].(map[string]any)
	list, _ := info["fields"].([]any)
	var out []string
	for _, x := range list {
		f := x.(map[string]any)
		n := fmt.Sprint(f["field"])
		if f["section"] != nil {
			n = fmt.Sprintf("%v[%v].%v", f["section"], f["row"], n)
		}
		if f["reason"] != "required" {
			n += fmt.Sprintf("(%v)", f["reason"])
		}
		out = append(out, n)
	}
	return strings.Join(out, " ")
}

func runIncompleteDrafts(t *testing.T, ts *httptest.Server, srv **Server) {
	e := &repostEnv{t: t, ts: ts, srv: *srv}
	partner := e.create("catalogs/Partners", map[string]any{"title": "Hamkor"})
	type m = map[string]any
	full := func(over m) m {
		h := m{"partner": partner, "title": "x", "amount": "5", "due": "2026-01-01T00:00:00Z", "kind": "a", "urgent": false, "date": "2026-02-01T10:00:00Z"}
		for k, v := range over {
			h[k] = v
		}
		return h
	}
	okRows := m{"rows": []any{m{"item": partner, "quantity": "2"}}}
	want := func(what string, code int, b m, wantCode int, wantErr, wantFields string) {
		t.Helper()
		if code != wantCode || (wantErr != "" && b["code"] != wantErr) || missingNames(b) != wantFields {
			t.Errorf("%s: %d %v (kutilgan %d %s, maydonlar %q, keldi %q)", what, code, b, wantCode, wantErr, wantFields, missingNames(b))
		}
	}
	posted := func(doc, id string) bool { return e.get(doc, id)["posted"] == true }

	// 1. Yarimta qoralama saqlanadi: maydon umuman berilmagan, null va "" bir xil. Sana özi qöyiladi.
	code, b := e.call("POST", "documents/Order", m{"incomplete": true, "header": m{"partner": nil, "title": "", "urgent": false},
		"sections": m{"rows": []any{m{"item": "", "quantity": nil}, m{"item": partner}}}})
	if code != http.StatusCreated {
		t.Fatalf("yarimta qoralama: %d %v", code, b)
	}
	id := b["id"].(string)
	_, got := e.call("GET", "documents/Order/"+id, nil)
	h := got["header"].(m)
	if h["partner"] != nil || h["title"] != "" || h["amount"] != nil || h["due"] != nil || h["kind"] != nil || h["posted"] != false || h["date"] == nil {
		t.Errorf("saqlangan qoralama: %v", h)
	}
	if n := fmt.Sprint(h["total"]); n != "0" && n != "0.00" {
		t.Errorf("böş ustun yig'indisi: %v", h["total"])
	}

	// 2. Ötkaziş hammasini birdan aytadi, hujjat qoralama bölib qoladi.
	code, b = e.call("POST", "documents/Order/"+id+"/post", m{})
	want("ötkaziş", code, b, 422, "incomplete_document", "partner title amount due kind rows[1].item rows[1].quantity rows[2].quantity")
	if f, _ := b["info"].(m)["field"].(m); f["field"] != "partner" {
		t.Errorf("birinçi maydon: %v", b["info"])
	}
	// Yarmi töldirildi (yana qoralama), şartli majburiy maydon ham talab qilinadi.
	code, b = e.call("PUT", "documents/Order/"+id, m{"incomplete": true, "header": full(m{"title": "", "urgent": true}), "sections": okRows})
	if code >= 300 {
		t.Fatalf("qoralamani tahrirlaş: %d %v", code, b)
	}
	code, b = e.call("POST", "documents/Order/"+id+"/post", m{})
	want("şartli majburiy", code, b, 422, "incomplete_document", "title reason")
	// Hammasi töldirilgaç ötadi.
	if code, b = e.call("PUT", "documents/Order/"+id, m{"header": m{"title": "n", "reason": "r"}}); code >= 300 {
		t.Fatalf("töldiriş: %d %v", code, b)
	}
	if code, b = e.call("POST", "documents/Order/"+id+"/post", m{}); code != 200 || !posted("Order", id) {
		t.Fatalf("töliq hujjat: %d %v", code, b)
	}

	// 3. Notögri qiymat qoralamada ham rad etiladi; yozişdan oldingi tekşiruv işlaydi; sana böş bölmaydi.
	for what, head := range map[string]m{
		"son emas": {"amount": "abc"}, "sana emas": {"due": "kecha"}, "röyxatda yöq": {"kind": "z"}, "havola emas": {"partner": "yöq"},
		"yöq yozuv": {"partner": "00000000-0000-0000-0000-0000000000ff"}, "notaniş maydon": {"nima": "1"}, "before_write": {"title": "bad"},
		"böş sana": {"date": nil}, "böş bool": {"urgent": nil},
	} {
		if _, has := head["urgent"]; !has {
			head["urgent"] = false
		}
		if code, b := e.call("POST", "documents/Order", m{"incomplete": true, "header": head}); code < 400 || code >= 500 {
			t.Errorf("%s: %d %v", what, code, b)
		}
	}

	// 4. Belgisiz sörov avvalgidek qat'iy; ruxsat bermagan hujjatda belgi - xato.
	code, b = e.call("POST", "documents/Order", m{"header": m{"title": "x", "urgent": false}})
	want("belgisiz", code, b, 400, "", "")
	code, b = e.call("POST", "documents/Plain", m{"incomplete": true, "header": full(nil)})
	want("ruxsatsiz hujjat", code, b, 400, "", "")
	if !strings.Contains(fmt.Sprint(b["error"]), "incomplete_drafts") {
		t.Errorf("sabab aytilmadi: %v", b)
	}
	if code, _ := e.call("POST", "documents/Order", m{"incomplete": "ha", "header": full(nil)}); code != 400 {
		t.Errorf("notögri belgi: %d", code)
	}
	plain := e.create("documents/Plain", m{"header": full(m{"title": ""})}) // böş matn avvalgidek ötadi
	if code, b := e.call("POST", "documents/Plain/"+plain+"/post", m{}); code != 200 {
		t.Errorf("kalitsiz hujjat özgardi: %d %v", code, b)
	}

	// 5. Ötkazilgan hujjatni tahrirlaş qat'iy, xatoda hujjat eski mazmuni bilan ötkazilgan qoladi.
	if code, b := e.call("PUT", "documents/Order/"+id, m{"incomplete": true, "header": m{"title": ""}}); code != 409 {
		t.Errorf("ötkazilganni qoralama qilib saqlaş: %d %v", code, b)
	}
	if code, b := e.call("POST", "documents/Order/"+id+"/repost", m{"incomplete": true, "header": m{"title": ""}}); code != 400 {
		t.Errorf("repost belgi bilan: %d %v", code, b)
	}
	code, b = e.call("POST", "documents/Order/"+id+"/repost", m{"header": m{"title": ""}})
	want("repost böş matn bilan", code, b, 422, "incomplete_document", "title")
	if h := e.get("Order", id); h["posted"] != true || h["title"] != "n" {
		t.Errorf("hujjat buzildi: %v", h)
	}

	// Xato ötkazişning özida çiqsa, eski hujjat (kalitdan oldin böş matn bilan ötkazilgan) ham joyiga qaytadi.
	raw := func(id string, fields m) {
		t.Helper()
		if err := e.srv.Store.Update(t.Context(), postgres.DocumentTable("Order"), id, fields, -1); err != nil {
			t.Fatal(err)
		}
	}
	raw(id, m{"title": ""})
	if code, b := e.call("POST", "documents/Order/"+id+"/repost", m{"header": m{"title": "yiqil"}}); code < 400 || b["code"] == "incomplete_document" {
		t.Errorf("yiqiladigan tahrir: %d %v", code, b)
	}
	if h := e.get("Order", id); h["posted"] != true || h["title"] != "" {
		t.Errorf("eski hujjat joyiga qaytmadi: %v", h)
	}

	draft := func(doc string, head m) string {
		t.Helper()
		return e.create("documents/"+doc, m{"incomplete": true, "header": head})
	}
	// 6. Savol, taşqi tizim va kelişuv töliq bölmagan hujjatda işga tuşmaydi.
	code, b = e.call("POST", "documents/Ask/"+draft("Ask", full(m{"title": ""}))+"/post", m{"interactive": true})
	want("savoldan oldin", code, b, 422, "incomplete_document", "title")
	ask := e.create("documents/Ask", m{"header": full(nil)})
	if code, b := e.call("POST", "documents/Ask/"+ask+"/post", m{"interactive": true, "confirmed": true}); code != 200 {
		t.Fatalf("savolli hujjat: %d %v", code, b)
	}
	code, b = e.call("POST", "documents/Ask/"+ask+"/repost", m{"interactive": true, "header": m{"title": ""}})
	want("tahrir savolidan oldin", code, b, 422, "incomplete_document", "title")
	for _, doc := range []string{"Bill", "BillC"} {
		bill := draft(doc, full(m{"title": ""}))
		path := "/post"
		if doc == "BillC" {
			path = "/external/prepare"
		}
		code, b = e.call("POST", "documents/"+doc+"/"+bill+path, m{})
		want(doc, code, b, 422, "incomplete_document", "title")
		if h := e.get(doc, bill); h["sign"] != "" {
			t.Errorf("%s: çek çiqib ketdi: %v", doc, h)
		}
	}
	code, b = e.call("POST", "documents/Contract/"+draft("Contract", full(m{"title": ""}))+"/approval/submit", m{})
	want("kelişuv", code, b, 422, "incomplete_document", "title")

	// 7. Guruhlab ötkaziş: sababi röyxatda, qolganlari ötadi.
	bad, good := draft("Order", full(m{"kind": nil})), draft("Order", full(nil))
	j := e.job(m{"documents": []string{"Order"}})
	r, _ := j["result"].(m)
	failed, _ := r["failed_list"].([]any)
	if r["posted"] != float64(1) || len(failed) != 1 || failed[0].(m)["id"] != bad || failed[0].(m)["code"] != "incomplete_document" || missingNames(failed[0].(m)) != "kind" || !posted("Order", good) {
		t.Errorf("guruhlab ötkaziş: %v", j)
	}
	r, _ = e.job(m{"documents": []string{"Ask"}})["result"].(m)
	if failed, _ := r["failed_list"].([]any); len(failed) != 1 || failed[0].(m)["code"] != "incomplete_document" { // savoldan oldin
		t.Errorf("guruhlab ötkaziş, savolli hujjat: %v", r)
	}
	// İşlov yaratgan hujjat ham.
	if code, b := e.call("POST", "processors/Make/run", m{"params": m{"partner": partner}}); code != 200 || !strings.Contains(fmt.Sprint(b), "majburiy maydonlar") {
		t.Errorf("işlov: %d %v", code, b)
	}

	// 8. Kalitdan yoki yangi majburiy maydondan oldin ötkazilgan hujjatda böş joy bölişi mumkin: qayta ötkaziş uni qoralamaga aylantirib qöymaydi.
	old := e.create("documents/Order", m{"header": full(nil)})
	if code, b := e.call("POST", "documents/Order/"+old+"/post", m{}); code != 200 {
		t.Fatalf("eski hujjat: %d %v", code, b)
	}
	raw(old, m{"title": "", "due": nil}) // NULL - maydon keyingi relizda qöşilgan
	if code, b := e.call("POST", "repost", m{"from": "2026-01-01T00:00:00Z"}); code != 200 || b["done"] != true || !posted("Order", old) {
		t.Errorf("qayta ötkaziş: %d %v", code, b)
	}
	// Töxtagan navbatdagi hujjat qoralama emas: yarimta saqlanmaydi, aks holda navbat uni böş maydonlar bilan ötkazardi.
	q := []queueItem{{"Order", old, "2026-02-01T10:00:00Z"}}
	stopQueue(t, &savdoEnv{ts: ts}, e.srv, q)
	code, b = e.call("PUT", "documents/Order/"+old, m{"incomplete": true, "header": m{"title": "n", "kind": nil}, "sections": m{"rows": []any{m{"item": partner}}}})
	want("navbatdagi hujjat", code, b, 422, "incomplete_document", "due kind rows[1].quantity")
	if h := e.get("Order", old); h["title"] != "" || h["kind"] != "a" {
		t.Errorf("navbatdagi hujjat özgardi: %v", h)
	}
	if code, b := e.call("PUT", "documents/Order/"+old, m{"incomplete": true, "header": m{"title": "n", "due": "2026-01-01T00:00:00Z"}}); code >= 300 {
		t.Errorf("navbatdagi hujjatni töldiriş: %d %v", code, b)
	}
	if code, b := e.call("PUT", "documents/Order/"+bad, m{"incomplete": true, "header": m{"title": ""}}); code >= 300 {
		t.Errorf("navbatda yöq qoralama: %d %v", code, b)
	}
	if code, b := e.call("POST", "repost", m{"continue": true}); code != 200 || !posted("Order", old) {
		t.Errorf("navbat davomi: %d %v", code, b)
	}
}

// Bazalar orasidagi almaşuv: çala qoralama boricha ötadi (xabarni töxtatib qöymaydi), manbada ötkazilgan hujjat esa böş
// matni bölsa ham qabul qiluvçida ötkaziladi.
func TestSQLite_IncompleteDraftExchange(t *testing.T) {
	var srv *Server
	reg := draftReg(t)
	runIncompleteDraftExchange(t, testServerSQLiteReg(t, reg, nil, func(s *Server) { srv = s }), &srv, testServerSQLiteReg(t, reg, nil, nil))
}

func TestIntegration_IncompleteDraftExchange(t *testing.T) {
	var srv *Server
	reg := draftReg(t)
	runIncompleteDraftExchange(t, testServerSQLiteReg(t, reg, nil, func(s *Server) { srv = s }), &srv, testServerPostgresReg(t, reg, nil, nil))
}

func runIncompleteDraftExchange(t *testing.T, hq *httptest.Server, srv **Server, br *httptest.Server) {
	type m = map[string]any
	H, B := hq.URL+"/api/v1", br.URL+"/api/v1"
	exDo(t, "hq self", "PUT", H+"/exchange/Branches/self", m{"code": "HQ", "title": "Markaz"})
	exDo(t, "br self", "PUT", B+"/exchange/Branches/self", m{"code": "B1", "title": "Filial"})
	exDo(t, "hq node", "PUT", H+"/exchange/Branches/nodes/B1", m{"title": "Filial", "url": br.URL}, http.StatusCreated)
	exDo(t, "br node", "PUT", B+"/exchange/Branches/nodes/HQ", m{"title": "Markaz"}, http.StatusCreated)

	partner := exDo(t, "hamkor", "POST", H+"/catalogs/Partners", m{"title": "Hamkor"})["id"]
	old := exDo(t, "hujjat", "POST", H+"/documents/Order", m{"header": m{"partner": partner, "title": "x", "amount": "5", "due": "2026-01-01T00:00:00Z", "kind": "a", "urgent": false}})["id"].(string)
	exDo(t, "ötkaziş", "POST", H+"/documents/Order/"+old+"/post", m{})
	if err := (*srv).Store.Update(t.Context(), postgres.DocumentTable("Order"), old, m{"title": "", "due": nil}, -1); err != nil {
		t.Fatal(err)
	}
	half := exDo(t, "çala qoralama", "POST", H+"/documents/Order", m{"incomplete": true, "header": m{"urgent": false}, "sections": m{"rows": []any{m{"item": partner}}}})["id"].(string)
	exDo(t, "sync", "POST", H+"/exchange/Branches/nodes/B1/sync", m{})

	head := func(id string) m {
		return exDo(t, "filialda", "GET", B+"/documents/Order/"+id, nil)["header"].(m)
	}
	if h := head(old); h["posted"] != true || h["title"] != "" {
		t.Errorf("ötkazilgan hujjat: %v", h)
	}
	if h := head(half); h["posted"] != false || h["partner"] != nil || h["amount"] != nil {
		t.Errorf("çala qoralama: %v", h)
	}
}
