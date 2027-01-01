package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Tasdiq hujjatning tasdiqlangan mazmuniga bog'langan (0.62, O13): mazmun qaysi yöl bilan özgarmasin, eski tasdiq bilan
// ötkazib bölmaydi. Har bir kiçik test - tuzatişgaça tasdiqlanmagan mazmun ötib ketadigan bitta yöl.

const boundDocYAML = `kind: document
name: Purchase
header:
  - {name: title, type: string, length: 50}
  - {name: amount, type: decimal, precision: 15, scale: 2}
tabular_sections:
  rows:
    - {name: item, type: string, length: 50}
    - {name: qty, type: decimal, precision: 15, scale: 3}
approval:
  require_for_post: true
  steps:
    - {name: head, role: Manager}
    - {name: finance, role: Finance, when: [{field: amount, gte: "1000"}]}
post_registers: [Spent]
script_inline: |
  movements.Spent.add({title: header.title, amount: decimal(header.amount), movement_kind: "receipt"})
`

func boundReg(t *testing.T) *metadata.SchemaRegistry { return boundRegWith(t, boundDocYAML) }

func boundRegWith(t *testing.T, purchase string) *metadata.SchemaRegistry {
	t.Helper()
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/purchase.yaml": file(purchase),
		"documents/ask.yaml": file("kind: document\nname: Ask\nheader:\n  - {name: title, type: string, length: 50}\n  - {name: amount, type: decimal, precision: 15, scale: 2}\n" +
			"tabular_sections:\n  rows:\n    - {name: item, type: string, length: 50}\n    - {name: qty, type: decimal, precision: 15, scale: 3}\n" +
			"approval:\n  steps:\n    - {name: head, role: Manager}\nscript_inline: |\n  x := 1\n"),
		"registers/spent.yaml":   file("kind: register\nname: Spent\ntype: turnover\ndimensions:\n  - {name: title, type: string, length: 50}\nresources:\n  - {name: amount, type: decimal, precision: 15, scale: 2}\n"),
		"exchange/branches.yaml": file("kind: exchange_plan\nname: Branches\ncontent: [Document.Purchase]\n"),
		"roles/manager.yaml":     file("kind: role\nname: Manager\npermissions:\n  documents: {\"*\": [read]}\n"),
		"roles/finance.yaml":     file("kind: role\nname: Finance\npermissions:\n  documents: {\"*\": [read]}\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// boundStore - test hujjat öqilgan yoki kelişuv holati yozilayotgan paytga aralaşadi.
type boundStore struct {
	storage.Engine
	storage.SettingsStore
	storage.EventPreparer
	onFind func(table string, recs []storage.Record)
	setErr func(key string) error
}

func (b *boundStore) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	recs, err := b.Engine.Find(ctx, q)
	if fn := b.onFind; fn != nil && len(q.Where) == 1 && q.Where[0].Column == "id" {
		fn(q.Table, recs)
	}
	return recs, err
}

func (b *boundStore) SetSetting(ctx context.Context, key, value string) error {
	if b.setErr != nil {
		if err := b.setErr(key); err != nil {
			return err
		}
	}
	return b.SettingsStore.SetSetting(ctx, key, value)
}

type boundEnv struct {
	t    *testing.T
	base string
	doc  string // böş - Purchase
}

const boundDate = "2026-12-01T10:00:00Z"

func (e boundEnv) call(method, id, tail string, body any) (int, map[string]any) {
	e.t.Helper()
	p := e.base + "/api/v1/documents/" + cmp.Or(e.doc, "Purchase")
	if id != "" {
		p += "/" + id
	}
	return rbacCall(e.t, method, p+tail, "", body)
}

func (e boundEnv) ok(method, id, tail string, body any) map[string]any {
	e.t.Helper()
	code, b := e.call(method, id, tail, body)
	if code >= 300 {
		e.t.Fatalf("%s %s: %d %v", method, tail, code, b)
	}
	return b
}

func (e boundEnv) mk(amount string) string {
	e.t.Helper()
	return e.ok("POST", "", "", map[string]any{"header": map[string]any{"title": "x", "amount": amount, "date": boundDate},
		"sections": map[string]any{"rows": []map[string]any{{"item": "a", "qty": "5"}}}})["id"].(string)
}

func (e boundEnv) approve(id string) {
	e.t.Helper()
	e.ok("POST", id, "/approval/submit", map[string]any{})
	if b := e.ok("POST", id, "/approval/decide", map[string]any{"decision": "approve"}); b["status"] != "approved" {
		e.t.Fatalf("tasdiq: %v", b)
	}
}

func (e boundEnv) header(id string) map[string]any {
	e.t.Helper()
	return e.ok("GET", id, "", nil)["header"].(map[string]any)
}

// refused - amal rad etilgan va hujjat körsatilgan holatda qolgan.
func (e boundEnv) refused(id string, code int, b map[string]any, want string, posted bool, amount string) {
	e.t.Helper()
	h := e.header(id)
	if code != http.StatusConflict || b["code"] != want || h["posted"] != posted || h["amount"] != amount {
		e.t.Errorf("javob %d %v; hujjat posted=%v amount=%v date=%v (kutilgan 409 %s, posted=%v amount=%s)", code, b, h["posted"], h["amount"], h["date"], want, posted, amount)
	}
}

type boundServer func(t *testing.T, mod func(*Server)) *httptest.Server

func TestSQLite_ApprovalBound(t *testing.T) {
	runApprovalBound(t, func(t *testing.T, mod func(*Server)) *httptest.Server {
		return testServerSQLiteReg(t, boundReg(t), nil, mod)
	})
}

func TestIntegration_ApprovalBound(t *testing.T) {
	runApprovalBound(t, func(t *testing.T, mod func(*Server)) *httptest.Server {
		return testServerPostgresReg(t, boundReg(t), nil, mod)
	})
}

func runApprovalBound(t *testing.T, serve boundServer) {
	plain := func(t *testing.T) boundEnv { return boundEnv{t: t, base: serve(t, nil).URL} }
	wrapped := func(t *testing.T) (boundEnv, *boundStore) {
		var bs *boundStore
		ts := serve(t, func(s *Server) {
			bs = &boundStore{Engine: s.Store, SettingsStore: s.Store.(storage.SettingsStore), EventPreparer: s.Store.(storage.EventPreparer)}
			s.Store = bs
		})
		return boundEnv{t: t, base: ts.URL}, bs
	}
	table := postgres.DocumentTable("Purchase")

	t.Run("1 ötkazilgan hujjatni tahrirlab qayta ötkaziş", func(t *testing.T) {
		e := plain(t)
		id := e.mk("100.00")
		e.approve(id)
		e.ok("POST", id, "/post", map[string]any{})
		code, b := e.call("POST", id, "/repost", map[string]any{"header": map[string]any{"amount": "900.00"}})
		e.refused(id, code, b, "approval_posted", true, "100.00")
		// Mazmuni özgarmagan qayta ötkaziş avvalgidek işlaydi.
		if code, b := e.call("POST", id, "/repost", map[string]any{"header": map[string]any{"amount": "100"}}); code != http.StatusOK {
			t.Errorf("özgarişsiz qayta ötkaziş: %d %v", code, b)
		}
	})

	t.Run("2 boşqa sana bilan ötkaziş", func(t *testing.T) {
		e := plain(t)
		id := e.mk("100.00")
		e.approve(id)
		code, b := e.call("POST", id, "/post", map[string]any{"period": "2026-12-20T10:00:00Z"})
		e.refused(id, code, b, "approval_changed", false, "100.00")
		if h := e.header(id); h["date"] != boundDate {
			t.Errorf("hujjat sanasi: %v", h["date"])
		}
	})

	t.Run("3 eski oynadan tasdiqlaş", func(t *testing.T) {
		e := plain(t)
		id := e.mk("100.00")
		e.ok("POST", id, "/approval/submit", map[string]any{})
		seen := e.header(id)["version"] // tasdiqlovçining oynasida 100.00
		e.ok("PUT", id, "", map[string]any{"header": map[string]any{"amount": "900.00"}})
		e.ok("POST", id, "/approval/submit", map[string]any{})
		code, b := e.call("POST", id, "/approval/decide", map[string]any{"decision": "approve", "version": seen})
		if code != http.StatusConflict || b["code"] != "stale_state" {
			t.Errorf("tasdiqlovçi körmagan mazmun tasdiqlandi: %d %v", code, b)
		}
		code, b = e.call("POST", id, "/post", map[string]any{})
		e.refused(id, code, b, "approval_required", false, "900.00")
	})

	t.Run("4a yuboriş paytida tahrir", func(t *testing.T) {
		e, bs := wrapped(t)
		for n := 1; n <= 3; n++ {
			id, left := e.mk("100.00"), n
			bs.onFind = func(tbl string, _ []storage.Record) {
				if tbl != table {
					return
				}
				if left--; left == 0 {
					bs.onFind = nil
					e.ok("PUT", id, "", map[string]any{"header": map[string]any{"amount": "5000.00"}})
				}
			}
			e.call("POST", id, "/approval/submit", map[string]any{})
			fired := bs.onFind == nil
			bs.onFind = nil
			if !fired {
				if n == 1 {
					t.Error("yuboriş hujjatni öqimadi")
				}
				break
			}
			e.call("POST", id, "/approval/decide", map[string]any{"decision": "approve"}) // faqat birinçi qadam; 5000 uçun ikkita kerak
			if code, b := e.call("POST", id, "/post", map[string]any{}); code != http.StatusConflict {
				t.Errorf("%d-öqişdan keyin 5000.00 bitta tasdiq bilan ötdi: %d %v", n, code, b)
			}
		}
	})

	t.Run("4b tahrir yozilgan, tasdiq hali bekor qilinmagan", func(t *testing.T) {
		e, bs := wrapped(t)
		id := e.mk("100.00")
		e.approve(id)
		code, b := 0, map[string]any(nil)
		bs.onFind = func(tbl string, recs []storage.Record) {
			if tbl == table && len(recs) == 1 && strings.HasPrefix(recs[0].Fields["amount"].(string), "900") {
				bs.onFind = nil
				code, b = e.call("POST", id, "/post", map[string]any{})
			}
		}
		e.ok("PUT", id, "", map[string]any{"header": map[string]any{"amount": "900.00"}})
		bs.onFind = nil
		if code == 0 {
			t.Skip("saqlaş yozgandan keyin hujjatni öqimaydi: oraliq yöq")
		}
		e.refused(id, code, b, "approval_changed", false, "900.00")
	})

	t.Run("4c bekor qiliş yozilmay qoldi", func(t *testing.T) {
		e, bs := wrapped(t)
		id := e.mk("100.00")
		e.approve(id)
		bs.setErr = func(key string) error {
			if key == approvalKey("Purchase", id) {
				return errors.New("disk tölgan")
			}
			return nil
		}
		e.ok("PUT", id, "", map[string]any{"header": map[string]any{"amount": "900.00"}})
		bs.setErr = nil
		code, b := e.call("POST", id, "/post", map[string]any{})
		e.refused(id, code, b, "approval_changed", false, "900.00")
	})

	t.Run("5 bazalar almaşuvi mazmunni özgartirdi", func(t *testing.T) {
		hq, br := boundEnv{t: t, base: testServerSQLiteReg(t, boundReg(t), nil, nil).URL}, plain(t)
		H, B := hq.base+"/api/v1", br.base+"/api/v1"
		exDo(t, "hq self", "PUT", H+"/exchange/Branches/self", map[string]any{"code": "HQ"})
		exDo(t, "br self", "PUT", B+"/exchange/Branches/self", map[string]any{"code": "B1"})
		exDo(t, "hq node", "PUT", H+"/exchange/Branches/nodes/B1", map[string]any{"title": "Filial", "url": br.base}, http.StatusCreated)
		exDo(t, "br node", "PUT", B+"/exchange/Branches/nodes/HQ", map[string]any{"title": "Markaz"}, http.StatusCreated)
		id := hq.mk("100.00")
		exDo(t, "sync", "POST", H+"/exchange/Branches/nodes/B1/sync", map[string]any{})
		br.approve(id)
		hq.ok("PUT", id, "", map[string]any{"header": map[string]any{"amount": "900.00"}})
		exDo(t, "sync", "POST", H+"/exchange/Branches/nodes/B1/sync", map[string]any{})
		if h := br.header(id); h["amount"] != "900.00" || h["posted"] != false {
			t.Fatalf("filialdagi hujjat: %v", h)
		}
		code, b := br.call("POST", id, "/post", map[string]any{})
		br.refused(id, code, b, "approval_changed", false, "900.00")
	})

	t.Run("6 töxtagan qayta ötkaziş navbatida tahrir", func(t *testing.T) {
		var srv *Server
		ts := serve(t, func(s *Server) { srv = s })
		e := boundEnv{t: t, base: ts.URL}
		id := e.mk("100.00")
		e.approve(id)
		e.ok("POST", id, "/post", map[string]any{})
		stopQueue(t, nil, srv, []queueItem{{"Purchase", id, boundDate}})
		e.ok("PUT", id, "", map[string]any{"header": map[string]any{"amount": "900.00"}})
		b := repostCall(t, ts, map[string]any{"continue": true})
		if h := e.header(id); h["posted"] != false {
			t.Errorf("navbat tasdiqlanmagan mazmunni ötkazdi: amount=%v, javob %v", h["amount"], b)
		}
	})
}
