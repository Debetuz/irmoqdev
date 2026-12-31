package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// before_delete, before_unpost va on_open. `stop` konstantasi qaysi hodisa rad etişini aytadi: "all" bölganda amal ötsa,
// demak hodisa çaqirilmagan (qayta ötkaziş, tahrir, almaşuv, bazadan öçiriş).
func eventsFS() fstest.MapFS {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	const saw = `object.number + "/" + object.state + "/" + string(object.posted) + "/" + object.date + "/" + object.note + "/" + string(len(rows)) + "/" + string(rows[0].qty + 1)`
	stop := func(name string) string {
		return "  if constants.stop == \"" + name + "\" || constants.stop == \"all\" { reject(\"" + name + ": \" + " + saw + ") }\n  user_message(\"" + name + " \" + (id != \"\" ? \"bor\" : \"yöq\") + \" \" + user)\n"
	}
	return fstest.MapFS{
		"constants/c.yaml": file("kind: constants\nconstants:\n  - {name: stop, type: string, length: 20, default: \"\"}\n"),
		"catalogs/clients.yaml": file(`kind: catalog
name: Clients
attributes:
  - {name: title, type: string, length: 50}
  - {name: region, type: string, length: 5, optional: true}
before_delete: |
  if len(query.run("SELECT d.id AS id FROM Document.Deal AS d WHERE d.client = &C AND d.posted", {C: id})) > 0 { reject("hujjati bor: " + object.title) }
  if constants.stop == "all" { reject("all") }
  user_message("client " + object.title)
`),
		"registers/turn.yaml": file("kind: register\nname: Turn\ntype: turnover\ndimensions:\n  - {name: client, type: ref, ref: Catalog.Clients}\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 2}\n"),
		"documents/deal.yaml": file(`kind: document
name: Deal
header:
  - {name: client, type: ref, ref: Catalog.Clients, optional: true}
  - {name: note, type: string, length: 40, optional: true}
  - {name: region, type: string, length: 5, optional: true}
tabular_sections:
  rows:
    - {name: qty, type: decimal, precision: 15, scale: 2}
numbering: {prefix: "D-", length: 6}
states: [draft, done]
post_registers: [Turn]
script_inline: |
  for r in rows { movements.Turn.add({client: header.client, qty: decimal(r.qty), movement_kind: "receipt"}) }
before_unpost: |
` + stop("unpost") + "before_delete: |\n" + stop("delete") + `on_open: |
  if is_new {
    set_header({note: "yangi " + user})
    set_rows("rows", [{qty: decimal("2")}])
    if header.note == "rad" { reject("oçilmasin") }
  } else {
    user_message("oçildi " + string(len(query.run("SELECT d.id AS id FROM Document.Deal AS d WHERE d.id = &I", {I: id}))) + " " + string(len(section_rows("rows"))))
    if header.note == "yoz" { set_header({note: "x"}) }
  }
`),
		"roles/north.yaml":  file("kind: role\nname: North\npermissions:\n  documents: {Deal: [read, write, post_only]}\nrow_access:\n  documents:\n    Deal:\n      - {field: region, user_attr: region}\n"),
		"roles/reader.yaml": file("kind: role\nname: Reader\npermissions:\n  documents: {Deal: [read]}\nrow_access:\n  documents:\n    Deal:\n      - {field: region, user_attr: region}\n"),
		"roles/writer.yaml": file("kind: role\nname: Writer\npermissions:\n  documents: {Deal: [write]}\n"),
	}
}

func onEventServers(t *testing.T, auth bool, run func(t *testing.T, ts *httptest.Server, srv *Server)) {
	onServers(t, eventsFS(), auth, run)
}

func onServers(t *testing.T, fs fstest.MapFS, auth bool, run func(t *testing.T, ts *httptest.Server, srv *Server)) {
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	for name, start := range map[string]func(*testing.T, func(*Server)) *httptest.Server{
		"SQLite":     func(t *testing.T, mod func(*Server)) *httptest.Server { return testServerSQLiteReg(t, reg, nil, mod) },
		"PostgreSQL": func(t *testing.T, mod func(*Server)) *httptest.Server { return testServerPostgresReg(t, reg, nil, mod) },
	} {
		t.Run(name, func(t *testing.T) {
			var srv *Server
			path := filepath.Join(t.TempDir(), "auth.json")
			ts := start(t, func(s *Server) {
				if srv = s; auth {
					s.AuthPath = path
				}
			})
			run(t, ts, srv)
		})
	}
}

type eventsEnv struct {
	t  *testing.T
	ts *httptest.Server
}

func (e eventsEnv) call(method, path string, body any) (int, map[string]any, []string) {
	e.t.Helper()
	resp, b := doJSON(e.t, method, e.ts.URL+"/api/v1/"+path, body)
	return resp.StatusCode, b, headerMsgs(e.t, resp)
}

func (e eventsEnv) ok(what, method, path string, body any) (map[string]any, []string) {
	e.t.Helper()
	code, b, msgs := e.call(method, path, body)
	if code >= 300 {
		e.t.Fatalf("%s: %d %v", what, code, b)
	}
	return b, msgs
}

// rejected - amal skript matni bilan rad etildi, xabar ham çiqmadi.
func (e eventsEnv) rejected(what, method, path string, body any, want string) {
	e.t.Helper()
	code, b, msgs := e.call(method, path, body)
	if code != http.StatusUnprocessableEntity || b["code"] != "rejected" || !strings.Contains(fmt.Sprint(b["error"]), want) || len(msgs) != 0 {
		e.t.Errorf("%s: %d %v %v, kutilgan rad etiş %q", what, code, b, msgs, want)
	}
}

func (e eventsEnv) stop(v string) {
	e.t.Helper()
	b, _ := e.ok("konstanta", "GET", "constants", nil)
	e.ok("konstanta", "PUT", "constants", map[string]any{"values": map[string]any{"stop": v}, "version": b["version"]})
}

func (e eventsEnv) deal(client any, post bool) string {
	e.t.Helper()
	b, _ := e.ok("hujjat", "POST", "documents/Deal", map[string]any{"header": map[string]any{"client": client, "note": "n", "date": "2026-12-01T10:00:00Z"},
		"sections": map[string]any{"rows": []map[string]any{{"qty": "3.00"}}}})
	id := b["id"].(string)
	if post {
		e.ok("ötkaziş", "POST", "documents/Deal/"+id+"/post", map[string]any{})
	}
	return id
}

func (e eventsEnv) want(what, id string, posted, deleted bool) {
	e.t.Helper()
	b, _ := e.ok(what, "GET", "documents/Deal/"+id, nil)
	h := b["header"].(map[string]any)
	if h["posted"] != posted || h["deleted"] != deleted {
		e.t.Errorf("%s: posted=%v deleted=%v, kutilgan %v %v", what, h["posted"], h["deleted"], posted, deleted)
	}
	q, _ := e.ok(what, "POST", "query", map[string]any{"query": "SELECT COUNT(*) AS n FROM Register.Turn AS m WHERE m.recorder_id = &D", "params": map[string]any{"D": id}})
	if n := fmt.Sprint(q["rows"]); strings.Contains(n, "1") != posted {
		e.t.Errorf("%s: harakatlar %s, posted=%v", what, n, posted)
	}
}

func same(got []string, want ...string) bool {
	return strings.Join(got, "|") == strings.Join(want, "|")
}

func TestEvents_BeforeUnpostAndDelete(t *testing.T) {
	onEventServers(t, false, func(t *testing.T, ts *httptest.Server, _ *Server) {
		e := eventsEnv{t, ts}
		c, _ := e.ok("mijoz", "POST", "catalogs/Clients", map[string]any{"title": "Acme"})
		mark, unmark := map[string]any{"deleted": true}, map[string]any{"deleted": false}
		id := e.deal(c["id"], true)
		doc := "documents/Deal/" + id

		// Rad etiş: `object` da raqam, bosqiç, posted, sana; qatorlar decimal. Hujjat va harakatlari joyida.
		e.stop("unpost")
		saw := "D-2026-000001/draft/true/2026-12-01T10:00:00Z/n/1/4"
		e.rejected("bekor qiliş", "POST", doc+"/unpost", nil, "unpost: "+saw)
		e.rejected("ötkazilganni belgilaş", "POST", doc+"/deletion-mark", mark, "unpost: "+saw)
		e.want("unpost taqiqi", id, true, false)
		e.stop("delete") // bekor qiliş mumkin, belgilaş yöq: ikkalasi birga bekor böladi
		e.rejected("belgilaş", "POST", doc+"/deletion-mark", mark, "delete: "+saw)
		e.want("delete taqiqi", id, true, false)

		// Ötdi: xabarlar tartibda - avval bekor qiliş, keyin belgi.
		e.stop("")
		if _, m := e.ok("belgilaş", "POST", doc+"/deletion-mark", mark); !same(m, "unpost bor ", "delete bor ") {
			t.Errorf("xabarlar: %q", m)
		}
		e.want("belgilandi", id, false, true)

		// Belgilangan hujjatni yana belgilaş va belgini oliş - hodisasiz.
		e.stop("all")
		e.ok("takroriy belgi", "POST", doc+"/deletion-mark", mark)
		e.ok("belgini oliş", "POST", doc+"/deletion-mark", unmark)
		e.want("belgi olindi", id, false, false)
		e.rejected("qoralama", "POST", doc+"/deletion-mark", mark, "delete: D-2026-000001/draft/false/")
		if code, b, _ := e.call("POST", doc+"/unpost", nil); code != http.StatusConflict {
			t.Errorf("ötkazilmagan hujjat: %d %v", code, b) // holat tekşiruvi skriptdan oldin
		}
		e.stop("")
		e.ok("ötkaziş", "POST", doc+"/post", map[string]any{})
		if _, m := e.ok("bekor qiliş", "POST", doc+"/unpost", nil); !same(m, "unpost bor ") {
			t.Errorf("xabarlar: %q", m)
		}
		e.want("bekor qilindi", id, false, false)

		// Maʼlumotnoma: skript bazaga sörov beradi.
		client := fmt.Sprintf("catalogs/Clients/%v", c["id"])
		e.ok("ötkaziş", "POST", doc+"/post", map[string]any{})
		e.rejected("hujjatli mijoz", "POST", client+"/deletion-mark", mark, "hujjati bor: Acme")
		e.rejected("DELETE", "POST", "query/exec", map[string]any{"query": "DELETE FROM Catalog.Clients"}, "hujjati bor: Acme")
		if b, _ := e.ok("mijoz", "GET", client, nil); b["deleted"] != false {
			t.Errorf("rad etilgan belgi yozilgan: %v", b)
		}
		e.ok("bekor qiliş", "POST", doc+"/unpost", nil)
		if _, m := e.ok("mijoz", "POST", client+"/deletion-mark", mark); !same(m, "client Acme") {
			t.Errorf("xabarlar: %q", m)
		}
		e.stop("all")
		e.ok("takroriy", "POST", client+"/deletion-mark", mark)
		e.ok("takroriy DELETE", "POST", "query/exec", map[string]any{"query": "DELETE FROM Catalog.Clients AS c WHERE c.deleted"})
		e.ok("belgini oliş", "POST", client+"/deletion-mark", unmark)

		// Sörov tilidagi DELETE hujjatlarda: bittasi rad etilsa heç biri belgilanmaydi.
		e.stop("")
		two := e.deal(nil, false)
		e.stop("delete")
		e.rejected("hujjatlar DELETE", "POST", "query/exec", map[string]any{"query": "DELETE FROM Document.Deal"}, "delete: D-2026-00000")
		e.want("birinçi", id, false, false)
		e.want("ikkinçi", two, false, false)
		e.stop("")
		e.ok("hujjatlar DELETE", "POST", "query/exec", map[string]any{"query": "DELETE FROM Document.Deal"})
		e.want("birinçi", id, false, true)

		// Bazadan butunlay öçiriş - faqat belgilanganlar, hodisa belgi qöyilganda ötgan. Takroriy DELETE da ham skript yöq.
		e.stop("all")
		e.ok("hujjatlar takroriy DELETE", "POST", "query/exec", map[string]any{"query": "DELETE FROM Document.Deal AS d WHERE d.deleted"})
		e.ok("bazadan öçiriş", "POST", "trash/delete", map[string]any{"items": []map[string]any{{"kind": "document", "name": "Deal", "id": id}}})
		if code, _, _ := e.call("GET", doc, nil); code != http.StatusNotFound {
			t.Errorf("bazadan öçirilmadi: %d", code)
		}
	})
}

// Tizim bajaradigan bekor qilişlar hodisani çaqirmaydi: hujjat ötkazilganiça qoladi yoki boşqa bazada tekşirilgan.
// Sörov tilidagi DELETE: skript xabari yozuv bazaga tuşgaç çiqadi. Quruq bajarişda va bitta qator rad etilib hammasi bekor
// bölganda - yöq, qaysi qator oldin kelganidan qatʼi nazar.
func TestEvents_QueryDeleteMessages(t *testing.T) {
	onEventServers(t, false, func(t *testing.T, ts *httptest.Server, _ *Server) {
		e := eventsEnv{t, ts}
		ids := map[string]any{}
		for _, n := range []string{"A", "B", "C"} {
			c, _ := e.ok(n, "POST", "catalogs/Clients", map[string]any{"title": n})
			ids[n] = c["id"]
		}
		e.deal(ids["B"], true)
		e.rejected("hammasi", "POST", "query/exec", map[string]any{"query": "DELETE FROM Catalog.Clients"}, "hujjati bor: B")
		free := map[string]any{"query": "DELETE FROM Catalog.Clients AS c WHERE c.title <> 'B'", "dry_run": true}
		if _, m := e.ok("quruq", "POST", "query/exec", free); len(m) != 0 {
			t.Errorf("quruq bajarişda xabar: %q", m)
		}
		free["dry_run"] = false
		if _, m := e.ok("öçiriş", "POST", "query/exec", free); len(m) != 2 || !strings.HasPrefix(m[0], "client ") {
			t.Errorf("xabarlar: %q", m)
		}
	})
}

// Minglab yozuvning xabarlari javob sarlavhasiga sig'adi: ortig'i soni bilan aytiladi, bitta uzun xabar qisqaradi.
func TestFitMessages(t *testing.T) {
	many := slices.Repeat([]string{"Хабар матни"}, 5000)
	if got := fitMessages(many); len(got) != 101 || got[100] != "... (+4900)" {
		t.Errorf("köp xabar: %d ta, oxirgisi %q", len(got), got[len(got)-1])
	}
	long := strings.Repeat("ў", 30000)
	for _, in := range [][]string{{long}, {long, "b"}, {"a", long}, slices.Repeat([]string{strings.Repeat("я", 1000)}, 90)} {
		got := fitMessages(in)
		b, _ := json.Marshal(got)
		if n := len(url.QueryEscape(string(b))); n > 80<<10 || len(got) == 0 {
			t.Errorf("%d ta xabar: %d bayt", len(got), n)
		}
	}
	if got := fitMessages([]string{long, "b"}); len(got) != 2 || got[1] != "... (+1)" {
		t.Errorf("uzun xabardan keyin: %d ta", len(got))
	}
	if in := []string{"a", "b"}; !same(fitMessages(in), in...) {
		t.Error("oddiy xabarlar özgardi")
	}
}

func TestEvents_SystemUnpostIsSilent(t *testing.T) {
	onEventServers(t, false, func(t *testing.T, ts *httptest.Server, _ *Server) {
		e := eventsEnv{t, ts}
		c, _ := e.ok("mijoz", "POST", "catalogs/Clients", map[string]any{"title": "Acme"})
		id := e.deal(c["id"], true)
		e.stop("all")
		b, m := e.ok("ötkazilganni tahrirlaş", "POST", "documents/Deal/"+id+"/repost", map[string]any{"header": map[string]any{"note": "m"}})
		if len(m) != 0 {
			t.Errorf("tahrir xabari: %q %v", m, b)
		}
		e.ok("qayta ötkaziş", "POST", "repost", map[string]any{"from": "2026-11-01T00:00:00Z"})
		e.want("tahrir va qayta ötkazişdan keyin", id, true, false)
	})
}

func TestEvents_ExchangeIsSilent(t *testing.T) {
	edit := func(fs fstest.MapFS) {
		fs["constants/stop.yaml"] = &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n  - {name: stop, type: bool, default: false}\n")}
		fs["exchange/branches.yaml"] = &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: Branches\ncontent: [Document.CashIn]\n")}
		f := fs["documents/cashin.yaml"]
		if f == nil {
			t.Fatalf("CashIn fayli topilmadi: %v", fs)
		}
		fs["documents/cashin.yaml"] = &fstest.MapFile{Data: append(append([]byte{}, f.Data...),
			"before_unpost: |\n  if constants.stop { reject(\"unpost\") }\nbefore_delete: |\n  if constants.stop { reject(\"delete\") }\n"...)}
	}
	onExchangeBasesWith(t, edit, func(t *testing.T, hq, br *repostEnv) {
		br.ok("PUT", "constants", map[string]any{"values": map[string]any{"stop": true}})
		a, b := hq.doc("CashIn", "10", "2026-01-05T10:00:00Z", true), hq.doc("CashIn", "20", "2026-01-06T10:00:00Z", true)
		send(hq, br)
		br.want("CashIn", a, "posted=true amount=10.00")
		hq.ok("POST", "documents/CashIn/"+a+"/unpost", nil)
		hq.ok("POST", "documents/CashIn/"+b+"/deletion-mark", map[string]any{"deleted": true})
		send(hq, br)
		br.want("CashIn", a, "posted=false amount=10.00")
		if h := br.get("CashIn", b); h["posted"] != false || h["deleted"] != true {
			t.Errorf("belgi kelmadi: %v", h)
		}
		if code, r := br.call("POST", "documents/CashIn/"+a+"/deletion-mark", map[string]any{"deleted": true}); code != http.StatusUnprocessableEntity {
			t.Errorf("filialda qölda belgilaş rad etilişi kerak: %d %v", code, r) // sinov eskirmagani: skript işlaydi
		}
	})
}

// Skript körgan hujjat bilan bekor qilinadigani bitta versiya: orada boşqa odam saqlasa amal töxtaydi.
func TestEvents_ScriptSeesWhatIsChanged(t *testing.T) {
	onEventServers(t, false, func(t *testing.T, ts *httptest.Server, srv *Server) {
		e := eventsEnv{t, ts}
		c, _ := e.ok("mijoz", "POST", "catalogs/Clients", map[string]any{"title": "Acme"})
		doc, _ := srv.reg().Document("Deal")
		id := e.deal(c["id"], true)
		other := func(map[string]any) error {
			e.ok("boşqa odam", "POST", "documents/Deal/"+id+"/repost", map[string]any{"header": map[string]any{"note": "boşqa"}})
			return nil
		}
		ctx := document.WithSchema(context.Background(), srv.reg())
		if err := document.Unpost(document.WithBefore(ctx, document.Before{Unpost: other}), srv.Store, doc, id); !errors.Is(err, storage.ErrStaleState) {
			t.Errorf("Unpost: %v", err)
		}
		if err := document.SetDeletionMark(document.WithBefore(ctx, document.Before{Delete: other}), srv.Store, doc, id, true); !errors.Is(err, storage.ErrStaleState) {
			t.Errorf("SetDeletionMark: %v", err)
		}
		e.want("orada saqlangan", id, true, false)
	})
}

func TestEvents_Rights(t *testing.T) {
	onEventServers(t, true, func(t *testing.T, ts *httptest.Server, _ *Server) {
		const pw = "correct-horse-1"
		call := func(what, method, path, token string, body any, want int) map[string]any {
			t.Helper()
			code, m := rbacCall(t, method, ts.URL+"/api/v1/"+path, token, body)
			if code != want {
				t.Errorf("%s: %d %v, kutilgan %d", what, code, m, want)
			}
			return m
		}
		call("administrator", "POST", "users", "", map[string]any{"name": "evboss", "password": pw}, http.StatusCreated)
		admin := rbacLogin(t, ts.URL, "evboss", pw)
		user := func(name, role string) string {
			t.Helper()
			call(name, "POST", "users", admin, map[string]any{"name": name, "password": pw, "roles": []string{role}, "attrs": map[string]string{"region": "N"}}, http.StatusCreated)
			return rbacLogin(t, ts.URL, name, pw)
		}
		north, reader, writer := user("evnorth", "North"), user("evreader", "Reader"), user("evwriter", "Writer")
		c := call("mijoz", "POST", "catalogs/Clients", admin, map[string]any{"title": "Acme"}, http.StatusCreated)
		deal := func(region string) string {
			t.Helper()
			id, _ := call("hujjat", "POST", "documents/Deal", admin, map[string]any{"header": map[string]any{"client": c["id"], "region": region, "note": "n"},
				"sections": map[string]any{"rows": []map[string]any{{"qty": "1.00"}}}}, http.StatusCreated)["id"].(string)
			return id
		}
		own, alien := deal("N"), deal("S")

		// Huquq skriptdan oldin: ruxsati yöq odam skript matnini (hujjat mazmunini) körmaydi.
		call("ötkaziş", "POST", "documents/Deal/"+own+"/post", admin, map[string]any{}, http.StatusOK)
		call("konstanta", "PUT", "constants", admin, map[string]any{"values": map[string]any{"stop": "all"}}, http.StatusOK)
		call("unpost huquqisiz", "POST", "documents/Deal/"+own+"/unpost", north, nil, http.StatusForbidden)
		call("unpost huquqisiz belgi", "POST", "documents/Deal/"+own+"/deletion-mark", north, map[string]any{"deleted": true}, http.StatusForbidden)
		call("begona hujjat", "POST", "documents/Deal/"+alien+"/deletion-mark", north, map[string]any{"deleted": true}, http.StatusNotFound)
		call("administrator ham skriptga böysunadi", "POST", "documents/Deal/"+own+"/unpost", admin, nil, http.StatusUnprocessableEntity)

		// on_open: yangi hujjat - yoziş huquqi, saqlangani - öqiş huquqi va öz qatori.
		open := func(id string) map[string]any { return map[string]any{"id": id, "header": map[string]any{"note": "n"}} }
		if m := call("yangi", "POST", "documents/Deal/on-open", north, open(""), http.StatusOK); m["header"].(map[string]any)["note"] != "yangi evnorth" {
			t.Errorf("yangi hujjat: %v", m)
		}
		call("faqat yozuvçi, yangi", "POST", "documents/Deal/on-open", writer, open(""), http.StatusOK)
		call("faqat yozuvçi, saqlangan", "POST", "documents/Deal/on-open", writer, open(own), http.StatusForbidden)
		call("öquvçi, yangi", "POST", "documents/Deal/on-open", reader, open(""), http.StatusForbidden)
		call("öquvçi, öz hujjati", "POST", "documents/Deal/on-open", reader, open(own), http.StatusOK)
		call("öquvçi, begona", "POST", "documents/Deal/on-open", reader, open(alien), http.StatusNotFound)
		call("tokensiz", "POST", "documents/Deal/on-open", "", open(""), http.StatusUnauthorized)
	})
}

func TestEvents_OnOpen(t *testing.T) {
	onEventServers(t, false, func(t *testing.T, ts *httptest.Server, _ *Server) {
		e := eventsEnv{t, ts}
		open := func(id, note string) map[string]any {
			return map[string]any{"id": id, "header": map[string]any{"note": note, "date": "2026-12-01T10:00:00Z"}, "sections": map[string]any{"rows": []map[string]any{{"qty": "1"}}}}
		}
		b, m := e.ok("yangi", "POST", "documents/Deal/on-open", open("", ""))
		secs := fmt.Sprint(b["sections"])
		if b["header"].(map[string]any)["note"] != "yangi " || !strings.Contains(secs, "replace:true") || !strings.Contains(secs, "qty:2") || len(m) != 0 {
			t.Errorf("yangi hujjat: %v %q", b, m)
		}
		e.rejected("reject", "POST", "documents/Deal/on-open", open("", "rad"), "oçilmasin")
		id := e.deal(nil, false)
		b, m = e.ok("saqlangan", "POST", "documents/Deal/on-open", open(id, "n"))
		if len(b["header"].(map[string]any)) != 0 || b["sections"] != nil || len(m) != 0 || fmt.Sprint(b["messages"]) != "[oçildi 1 1]" {
			t.Errorf("saqlangan hujjat: %v %q", b, m)
		}
		if code, b, _ := e.call("POST", "documents/Deal/on-open", open(id, "yoz")); code < 400 || !strings.Contains(fmt.Sprint(b), "is_new") {
			t.Errorf("saqlangan hujjatda set_header: %d %v", code, b)
		}
		if code, _, _ := e.call("POST", "documents/Deal/on-open", open("0197f000-0000-7000-8000-000000000000", "")); code != http.StatusNotFound {
			t.Errorf("yöq hujjat: %d", code)
		}
		meta, _ := e.ok("metadata", "GET", "metadata", nil)
		if d := meta["documents"].([]any)[0].(map[string]any); d["on_open"] != true || d["postable"] == false {
			t.Errorf("metadata: %v %v", d["on_open"], d["postable"])
		}
	})
}
