package api

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage"
)

// Sanagaça tiklaş va belgini qölda olib taşlaş (0.59). Partiya nomi - header.note: FIFO tartibi testda aniq körinsin.
func namedBatches(fs fstest.MapFS) {
	f := fs["documents/receipt.yaml"]
	f.Data = []byte(strings.Replace(string(f.Data), "batch: document_id", "batch: header.note", 1))
}

func (e *repostEnv) receipt(batch, qty, date string) string {
	e.t.Helper()
	id := e.create("documents/Receipt", map[string]any{"header": map[string]any{"item": e.item, "quantity": qty, "note": batch, "date": date}})
	if code, b := e.call("POST", "documents/Receipt/"+id+"/post", map[string]any{}); code != 200 {
		e.t.Fatalf("kirim: %d %v", code, b)
	}
	return id
}

// batchOf - sotuv qaysi partiyadan olgan.
func (e *repostEnv) batchOf(id string) string {
	e.t.Helper()
	recs, err := e.srv.Store.Find(e.t.Context(), storage.Query{Table: "register_batches", Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
	if err != nil || len(recs) != 1 {
		e.t.Fatalf("harakatlar: %v %v", recs, err)
	}
	return recs[0].Fields["batch"].(string)
}

func (e *repostEnv) broken() string {
	e.t.Helper()
	_, st := e.call("GET", "repost", nil)
	s, _ := st["sequence_from"].(string)
	return s
}

func TestSQLite_RepostToDate(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, namedBatches), nil, func(s *Server) { srv = s })
	runRepostToDate(t, newRepostEnv(t, ts, srv))
}

func TestIntegration_RepostToDate(t *testing.T) {
	var srv *Server
	ts := testServerPostgresReg(t, repostReg(t, namedBatches), nil, func(s *Server) { srv = s })
	runRepostToDate(t, newRepostEnv(t, ts, srv))
}

func runRepostToDate(t *testing.T, e *repostEnv) {
	e.receipt("b0", "10", "2026-01-02T09:00:00Z")
	e.receipt("b1", "10", "2026-01-05T09:00:00Z")
	feb := e.doc("Sale", "8", "2026-02-10T09:00:00Z", true) // b0 ning 8 tasini oldi
	jan := e.doc("Sale", "5", "2026-01-31T18:00:00Z", true) // orqa sana: b0 da 2 ta qolgani uçun b1 dan oldi
	if e.batchOf(feb) != "b0" || e.batchOf(jan) != "b1" || e.broken() != "2026-01-31T18:00:00Z" {
		t.Fatalf("boşlang'iç holat: feb %s, jan %s, belgi %s", e.batchOf(feb), e.batchOf(jan), e.broken())
	}
	febVersion := e.get("Sale", feb)["version"]
	run := func(body map[string]any) map[string]any {
		t.Helper()
		code, res := e.call("POST", "repost", body)
		if code != 200 || res["done"] != true {
			t.Fatalf("%v: %d %v", body, code, res)
		}
		return res
	}

	// Yanvar oxirigaça: yanvar sotuvi fevral sotuvi yeb qöygan qoldiqni emas, yanvardagini körişi kerak.
	res := run(map[string]any{"from": "2026-01-01T00:00:00Z", "to": "2026-01-31"})
	if late, _ := res["late"].([]any); res["reposted"] != float64(3) || len(late) != 0 {
		t.Errorf("yanvar: %v", res)
	}
	if got := e.batchOf(jan); got != "b0" {
		t.Errorf("yanvar sotuvi %s dan oldi, b0 kutilgan", got)
	}
	if e.batchOf(feb) != "b0" || e.get("Sale", feb)["version"] != febVersion {
		t.Error("fevral hujjatiga tegildi")
	}
	if got := e.broken(); got != "2026-02-10T09:00:00Z" {
		t.Errorf("belgi birinçi keyingi hujjatga surilişi kerak: %q", got)
	}

	// Qolgani: belgidan davom etadi va belgi öçadi.
	run(map[string]any{})
	if got := e.batchOf(feb); got != "b1" {
		t.Errorf("fevral sotuvi %s dan oldi, b1 kutilgan", got)
	}
	if got := e.broken(); got != "" {
		t.Errorf("belgi öçmadi: %q", got)
	}

	// Ketma-ketlik buzilmagan bölsa sanagaça tiklaş yangi belgi qöymaydi.
	run(map[string]any{"from": "2026-01-01T00:00:00Z", "to": "2026-01-31"})
	if got := e.broken(); got != "" || e.batchOf(jan) != "b0" || e.batchOf(feb) != "b1" {
		t.Errorf("buzilmagan ketma-ketlikda belgi %q, jan %s, feb %s", got, e.batchOf(jan), e.batchOf(feb))
	}

	// Töxtagan sanagaça navbat: davom ettirilganda çegara saqlanadi, keyingi davr esa eskirgan deb belgilanadi.
	stuck := e.doc("Sale", "1", "2026-01-20T09:00:00Z", false)
	queue := `{"from":"2026-01-20T09:00:00Z","to":"2026-01-31T23:59:59Z","items":[{"doc":"Sale","id":"` + stuck + `","period":"2026-01-20T09:00:00Z"}]}`
	if err := e.srv.Store.(storage.SettingsStore).SetSetting(t.Context(), settingRepostQueue, queue); err != nil {
		t.Fatal(err)
	}
	if code, b := e.call("POST", "repost/clear", map[string]any{"reason": "x"}); code != http.StatusConflict {
		t.Errorf("navbat turganda belgini olib taşlaş: %d %v", code, b)
	}
	febVersion = e.get("Sale", feb)["version"]
	run(map[string]any{"continue": true})
	if e.get("Sale", stuck)["posted"] != true || e.get("Sale", feb)["version"] != febVersion || e.broken() != "2026-02-10T09:00:00Z" {
		t.Errorf("davom ettiriş: belgi %q, %v", e.broken(), e.get("Sale", stuck))
	}
	for _, bad := range []string{"2025-12-31", "31.01.2026"} {
		if code, b := e.call("POST", "repost", map[string]any{"from": "2026-01-01T00:00:00Z", "to": bad}); code != 400 {
			t.Errorf("to=%s: %d %v", bad, code, b)
		}
	}
}

// Jorij qoldiqni sörov bilan öqiydigan skriptga "keyingi davrni körma" deb bölmaydi: sanagaça tiklaş rad etiladi.
func TestSQLite_RepostToDate_QueryRefused(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, func(fs fstest.MapFS) {
		f := fs["documents/sale.yaml"]
		f.Data = []byte(strings.Replace(string(f.Data), "script_inline: |\n", "script_inline: |\n  n := query.run(\"SELECT b.quantity_balance AS q FROM Register.Batches.Balance(NULL) AS b\", {})\n", 1))
	}), nil, func(s *Server) { srv = s })
	e := newRepostEnv(t, ts, srv)
	e.doc("Receipt", "10", "2026-01-02T09:00:00Z", true)
	sale := e.doc("Sale", "3", "2026-01-05T09:00:00Z", true)
	code, b := e.call("POST", "repost", map[string]any{"from": "2026-01-01T00:00:00Z", "to": "2026-01-31"})
	if code != http.StatusUnprocessableEntity || b["code"] != "repost_partial" || !strings.Contains(b["error"].(string), "Sale") {
		t.Errorf("%d %v", code, b)
	}
	if e.get("Sale", sale)["posted"] != true {
		t.Error("rad etilganda hujjat bekor bölib qoldi")
	}
	if code, b := e.call("POST", "repost", map[string]any{"from": "2026-01-01T00:00:00Z"}); code != 200 || b["done"] != true {
		t.Errorf("sanasiz: %d %v", code, b)
	}
}

func TestSQLite_RepostClearMark(t *testing.T) {
	var srv *Server
	path := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteReg(t, repostReg(t, func(fs fstest.MapFS) {
		namedBatches(fs)
		fs["roles/seller.yaml"] = &fstest.MapFile{Data: []byte("kind: role\nname: Seller\npermissions:\n  documents:\n    Sale: [read, write, post]\n")}
	}), nil, func(s *Server) { srv = s; s.AuthPath = path })
	e := newRepostEnv(t, ts, srv)
	e.receipt("b0", "10", "2026-01-02T09:00:00Z")
	e.receipt("b1", "10", "2026-01-05T09:00:00Z")
	e.doc("Sale", "8", "2026-02-10T09:00:00Z", true)
	jan := e.doc("Sale", "5", "2026-01-31T18:00:00Z", true)
	const pw = "correct-horse-1"
	e.call("POST", "users", map[string]any{"name": "boss", "password": pw})
	token := rbacLogin(t, ts.URL, "boss", pw)
	call := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, method, ts.URL+"/api/v1/"+path, token, body)
	}
	if code, b := call("POST", "users", map[string]any{"name": "ali", "password": pw, "roles": []string{"Seller"}}); code != http.StatusCreated {
		t.Fatal(b)
	}
	if code, b := call("POST", "repost/clear", map[string]any{"reason": "  "}); code != 400 {
		t.Errorf("sababsiz: %d %v", code, b)
	}
	boss := token
	token = rbacLogin(t, ts.URL, "ali", pw)
	if code, b := call("POST", "repost/clear", map[string]any{"reason": "x"}); code != http.StatusForbidden {
		t.Errorf("administrator emas: %d %v", code, b)
	}
	token = boss
	code, b := call("POST", "repost/clear", map[string]any{"reason": "tannarx allaqaçon hisobga olingan"})
	if code != 200 || b["sequence_from"] != nil {
		t.Fatalf("olib taşlaş: %d %v", code, b)
	}
	c, _ := b["cleared"].(map[string]any)
	if c["user"] != "boss" || c["reason"] != "tannarx allaqaçon hisobga olingan" || c["from"] != "2026-01-31T18:00:00Z" || c["at"] == nil {
		t.Errorf("iz: %v", c)
	}
	if e.batchOf(jan) != "b1" {
		t.Error("hujjatga tegildi")
	}
	if code, b := call("POST", "repost/clear", map[string]any{"reason": "yana"}); code != 400 {
		t.Errorf("belgi yöq payt: %d %v", code, b)
	}
	token = rbacLogin(t, ts.URL, "ali", pw)
	if _, st := call("GET", "repost", nil); st["cleared"] != nil {
		t.Errorf("iz faqat administratorga: %v", st)
	}
}
