package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Qayta ötkaziş paytida ötkaziş töxtab turadi (0.59): navbatdagi hujjatlar vaqtinça bekor qilingan, qoldiqlar oraliq holatda.
// Avval şu paytda sotuv notögri rad etilardi yoki ortiqça ötardi, navbatdagi hujjat esa "qoralama" bölib tahrirlanardi.
func repostFS() fstest.MapFS {
	f := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	goods := func(name, script string) *fstest.MapFile {
		return f("kind: document\nname: " + name + "\nheader:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: quantity, type: decimal, precision: 18, scale: 3}\n" +
			"  - {name: note, type: string, length: 50, optional: true}\npost_registers: [Batches]\nscript_inline: |\n" + script)
	}
	cash := func(name, extra, script string) *fstest.MapFile {
		return f("kind: document\nname: " + name + "\n" + extra + "header:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\npost_registers: [Cash]\nscript_inline: |\n" + script)
	}
	return fstest.MapFS{
		"catalogs/items.yaml": f("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"registers/batches.yaml": f("kind: register\nname: Batches\ntype: balance\ndimensions:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: batch, type: string, length: 36}\n" +
			"lock_order: [item, batch]\nlock_by: [item]\nresources:\n  - {name: quantity, type: decimal, precision: 18, scale: 3, non_negative: true}\n"),
		"registers/cash.yaml": f("kind: register\nname: Cash\ntype: balance\ndimensions:\n  - {name: box, type: string, length: 10}\nlock_order: [box]\n" +
			"resources:\n  - {name: amount, type: decimal, precision: 18, scale: 2, non_negative: true}\n"),
		"documents/receipt.yaml": goods("Receipt", "  movements.Batches.add({movement_kind: \"receipt\", item: header.item, batch: document_id, quantity: decimal(header.quantity)})\n"),
		"documents/sale.yaml": goods("Sale", "  left := decimal(header.quantity)\n  for b in balances.Batches.list({item: header.item}) {\n      if decimal(b.quantity) >= left && left > decimal(\"0\") {\n"+
			"          movements.Batches.add({movement_kind: \"expense\", item: header.item, batch: b.batch, quantity: left})\n          left = decimal(\"0\")\n      }\n  }\n"+
			"  if left > decimal(\"0\") {\n      reject(\"partiya yetmadi\")\n  }\n"),
		"documents/cashin.yaml":  cash("CashIn", "", "  movements.Cash.add({movement_kind: \"receipt\", box: \"a\", amount: decimal(header.amount)})\n"),
		"documents/cashout.yaml": cash("CashOut", "", "  movements.Cash.add({movement_kind: \"expense\", box: \"a\", amount: decimal(header.amount)})\n"),
		"processors/makesale.yaml": f("kind: processor\nname: MakeSale\nparams:\n  - {name: item, type: ref, ref: Catalog.Items}\nscript_inline: |\n" +
			"  documents.Sale.add({header: {item: params.item, quantity: \"1\"}, post: true})\n"),
	}
}

type repostEnv struct {
	t    *testing.T
	ts   *httptest.Server
	srv  *Server
	item string
}

func repostReg(t *testing.T, edit func(fstest.MapFS)) *metadata.SchemaRegistry {
	t.Helper()
	fs := repostFS()
	if edit != nil {
		edit(fs)
	}
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func newRepostEnv(t *testing.T, ts *httptest.Server, srv *Server) *repostEnv {
	t.Helper()
	e := &repostEnv{t: t, ts: ts, srv: srv}
	e.item = e.create("catalogs/Items", map[string]any{"title": "Un"})
	return e
}

func (e *repostEnv) call(method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	resp, b := doJSON(e.t, method, e.ts.URL+"/api/v1/"+path, body)
	return resp.StatusCode, b
}

func (e *repostEnv) create(path string, body map[string]any) string {
	e.t.Helper()
	code, b := e.call("POST", path, body)
	if code != http.StatusCreated {
		e.t.Fatalf("%s: %d %v", path, code, b)
	}
	return b["id"].(string)
}

// doc - hujjat yaratadi (goods uçun qty, kassa uçun summa) va post bölsa ötkazadi.
func (e *repostEnv) doc(name, value, date string, post bool) string {
	e.t.Helper()
	head := map[string]any{"date": date}
	if strings.HasPrefix(name, "Cash") {
		head["amount"] = value
	} else {
		head["item"], head["quantity"] = e.item, value
	}
	id := e.create("documents/"+name, map[string]any{"header": head})
	if post {
		if code, b := e.call("POST", "documents/"+name+"/"+id+"/post", map[string]any{}); code != 200 {
			e.t.Fatalf("%s ötmadi: %d %v", name, code, b)
		}
	}
	return id
}

func (e *repostEnv) get(name, id string) map[string]any {
	e.t.Helper()
	code, b := e.call("GET", "documents/"+name+"/"+id, nil)
	if code != 200 {
		e.t.Fatalf("GET %s: %d %v", name, code, b)
	}
	return b["header"].(map[string]any)
}

// paused - qayta ötkazişni boşlab, hujjatlar bekor qilingan paytda during'ni bajaradi, keyin natijani qaytaradi.
func (e *repostEnv) paused(body map[string]any, during func()) map[string]any {
	e.t.Helper()
	at, goOn := make(chan struct{}), make(chan struct{})
	e.srv.RepostPause = func() { close(at); <-goOn }
	defer func() { e.srv.RepostPause = nil }()
	type answer struct {
		code int
		body map[string]any
	}
	done := make(chan answer, 1)
	go func() {
		resp, b := doJSON(e.t, "POST", e.ts.URL+"/api/v1/repost", body)
		done <- answer{resp.StatusCode, b}
	}()
	select {
	case <-at:
	case a := <-done:
		e.t.Fatalf("qayta ötkaziş boşlanmadi: %d %v", a.code, a.body)
	case <-time.After(20 * time.Second):
		e.t.Fatal("qayta ötkaziş kutilgan joyga yetmadi")
	}
	func() {
		defer close(goOn)
		during()
	}()
	a := <-done
	if a.code != 200 {
		e.t.Fatalf("qayta ötkaziş: %d %v", a.code, a.body)
	}
	return a.body
}

func TestSQLite_RepostPausesPosting(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, nil), nil, func(s *Server) { srv = s })
	runRepostPauses(t, newRepostEnv(t, ts, srv))
}

func TestIntegration_RepostPausesPosting(t *testing.T) {
	var srv *Server
	ts := testServerPostgresReg(t, repostReg(t, nil), nil, func(s *Server) { srv = s })
	runRepostPauses(t, newRepostEnv(t, ts, srv))
}

func runRepostPauses(t *testing.T, e *repostEnv) {
	e.doc("Receipt", "10", "2026-01-02T09:00:00Z", true)
	sale := e.doc("Sale", "3", "2026-01-05T09:00:00Z", true)
	draft := e.doc("Sale", "2", "2026-01-06T09:00:00Z", false)
	paid := e.doc("CashIn", "100", "2026-01-06T09:00:00Z", true)

	refused := func(what string, code int, b map[string]any) {
		t.Helper()
		if code != http.StatusConflict || b["code"] != "repost_running" {
			t.Errorf("%s: %d %v", what, code, b)
		}
	}
	reg := e.srv.reg()
	type bg struct {
		err  error
		done chan struct{}
	}
	wait := bg{done: make(chan struct{})}
	late := e.doc("Sale", "1", "2026-01-07T09:00:00Z", false)
	res := e.paused(map[string]any{"from": "2026-01-01T00:00:00Z"}, func() {
		body := map[string]any{"header": map[string]any{"quantity": "9"}}
		do := func(what, method, path string, b any) {
			t.Helper()
			code, out := e.call(method, path, b)
			refused(what, code, out)
		}
		do("qoralamani ötkaziş", "POST", "documents/Sale/"+draft+"/post", map[string]any{})
		do("bekor qiliş", "POST", "documents/CashIn/"+paid+"/unpost", nil)
		do("navbatdagini bekor qiliş", "POST", "documents/Sale/"+sale+"/unpost", nil)
		do("ötkazilganni tahrirlaş", "POST", "documents/Sale/"+sale+"/repost", body)
		do("navbatdagini oddiy saqlaş", "PUT", "documents/Sale/"+sale, body)
		do("navbatdagini öçirişga belgilaş", "POST", "documents/Sale/"+sale+"/deletion-mark", map[string]any{"deleted": true})
		do("taqiqlaş sanasi", "PUT", "settings/lock-date", map[string]any{"date": "2026-01-31"})
		do("işlov ötkazadigan hujjat", "POST", "processors/MakeSale/run", map[string]any{"params": map[string]any{"item": e.item}})
		do("ikkinçi qayta ötkaziş", "POST", "repost", map[string]any{"from": "2026-01-01T00:00:00Z"})

		// Qoralama bilan işlaş davom etadi.
		if code, out := e.call("PUT", "documents/Sale/"+draft, map[string]any{"header": map[string]any{"note": "yangi"}}); code != http.StatusNoContent {
			t.Errorf("qoralamani saqlaş: %d %v", code, out)
		}
		e.doc("Sale", "1", "2026-01-08T09:00:00Z", false)
		e.get("Sale", sale)

		// Fon işi rad etilmaydi, kutadi.
		go func() {
			defer close(wait.done)
			_, wait.err = e.srv.postStoredCtx(context.Background(), "", reg.Documents["Sale"], late)
		}()
		cancelled, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		if _, err := e.srv.postStoredCtx(cancelled, "", reg.Documents["Sale"], draft); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("bekor qilingan kutiş: %v", err)
		}
		select {
		case <-wait.done:
			t.Errorf("fon işi kutmadi: %v", wait.err)
		case <-time.After(150 * time.Millisecond):
		}
	})
	if res["done"] != true {
		t.Fatalf("natija: %v", res)
	}
	select {
	case <-wait.done:
		if wait.err != nil {
			t.Errorf("fon işi tugagandan keyin ötmadi: %v", wait.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("fon işi osilib qoldi")
	}
	if h := e.get("Sale", sale); h["posted"] != true || h["deleted"] == true || !strings.HasPrefix(h["quantity"].(string), "3") {
		t.Errorf("navbatdagi sotuv özgarib qolgan: %v", h)
	}
	if code, b := e.call("POST", "documents/Sale/"+draft+"/post", map[string]any{}); code != 200 {
		t.Errorf("tugagaç ötkaziş: %d %v", code, b)
	}
	if code, b := e.call("POST", "processors/MakeSale/run", map[string]any{"params": map[string]any{"item": e.item}}); code != 200 || b["posted"] != float64(1) {
		t.Errorf("tugagaç işlov: %d %v", code, b)
	}
}

// Qayta ötkaziş boşlangan amal tugaşini kutadi, kutayotganda yangisi kirmaydi.
func TestPostGate(t *testing.T) {
	var g postGate
	held, release, err := g.enter(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	began := make(chan bool, 1)
	go func() { began <- g.begin() == nil }()
	for !g.busy() {
		time.Sleep(time.Millisecond)
	}
	select {
	case <-began:
		t.Fatal("boşlangan ötkaziş tugaşi kutilmadi")
	case <-time.After(50 * time.Millisecond):
	}
	if _, _, err := g.enter(noGateWait(context.Background())); !errors.Is(err, errRepostRunning) {
		t.Errorf("yangi amal: %v", err)
	}
	if _, inner, err := g.enter(held); err != nil { // içki qadam öz amalini kutib qolmasin
		t.Errorf("içki qadam: %v", err)
	} else {
		inner()
	}
	release()
	release()
	if !<-began {
		t.Error("begin false qaytardi")
	}
	if g.begin() == nil {
		t.Error("ikkinçi qayta ötkaziş boşlandi")
	}
	g.end()
	if _, r, err := g.enter(noGateWait(context.Background())); err != nil {
		t.Errorf("tugagandan keyin: %v", err)
	} else {
		r()
	}
}

func TestSQLite_RepostOnlyOrderDependent(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, nil), nil, func(s *Server) { srv = s })
	runRepostNarrow(t, newRepostEnv(t, ts, srv))
}

func TestIntegration_RepostOnlyOrderDependent(t *testing.T) {
	var srv *Server
	ts := testServerPostgresReg(t, repostReg(t, nil), nil, func(s *Server) { srv = s })
	runRepostNarrow(t, newRepostEnv(t, ts, srv))
}

// Kassa hujjatlari navbatga kirmaydi (0.59): qoldig'i yig'indi, tartib natijasini özgartirmaydi. Avval kun içida kirimdan
// oldin yozilgan tölov qayta ötkazişda rad etilib, "vaqtini tekşiriş kerak" röyxatiga tuşardi.
func runRepostNarrow(t *testing.T, e *repostEnv) {
	e.doc("Receipt", "10", "2026-01-02T09:00:00Z", true)
	sale := e.doc("Sale", "3", "2026-01-05T09:00:00Z", true)
	e.doc("CashIn", "100", "2026-01-06T15:45:00Z", true)
	pay := e.doc("CashOut", "80", "2026-01-06T10:04:00Z", true)
	before, saleBefore := e.get("CashOut", pay)["version"], e.get("Sale", sale)["version"]
	run := func(body map[string]any) (float64, int) {
		t.Helper()
		body["from"] = "2026-01-01T00:00:00Z"
		code, res := e.call("POST", "repost", body)
		if code != 200 || res["done"] != true {
			t.Fatalf("%d %v", code, res)
		}
		late, _ := res["late"].([]any)
		return res["reposted"].(float64), len(late)
	}
	if n, late := run(map[string]any{}); n != 2 || late != 0 {
		t.Errorf("qayta ötkazilgan %v, keçikkan %d; kutilgan 2 va 0", n, late)
	}
	if v := e.get("CashOut", pay)["version"]; v != before {
		t.Errorf("kassa hujjatiga tegildi: %v -> %v", before, v)
	}
	if v := e.get("Sale", sale)["version"]; v == saleBefore {
		t.Errorf("sotuv qayta ötkazilmadi: %v", v)
	}
	if n, late := run(map[string]any{"all": true}); n != 4 || late != 1 {
		t.Errorf("hammasi: %v, keçikkan %d; kutilgan 4 va 1", n, late)
	}
	if h := e.get("CashOut", pay); h["posted"] != true || h["version"] == before {
		t.Errorf("hammasi: kassa hujjati qayta ötkazilmadi: %v", h)
	}
}
