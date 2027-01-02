package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Kelişuv izi (approval_print.go): ikkala bazada bir xil, qoida raqami bilan, böş maydonlar hisobga olinmaydi.

func printReg(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/items.yaml": file("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"),
		"charts_of_characteristics/props.yaml": file("kind: chart_of_characteristics\nname: Props\ncharacteristics:\n" +
			"  - {name: weight, type: decimal, precision: 10, scale: 3}\n  - {name: color, type: string, length: 20}\n  - {name: made, type: timestamp}\n"),
		"documents/full.yaml": file(`kind: document
name: Full
states: [new, done]
header:
  - {name: title, type: string, length: 50}
  - {name: note, type: string, length: 50, optional: true}
  - {name: amount, type: decimal, precision: 15, scale: 2}
  - {name: count, type: int, optional: true}
  - {name: urgent, type: bool}
  - {name: due, type: timestamp, optional: true}
  - {name: item, type: ref, ref: Catalog.Items, optional: true}
  - {name: kind, type: enum, values: [a, b], optional: true}
  - {name: props, type: ref, ref: ChartOfCharacteristics.Props}
  - {name: receipt, type: string, length: 50, optional: true}
  - {name: total, type: decimal, precision: 15, scale: 2, formula: "sum(rows.qty)"}
tabular_sections:
  rows:
    - {name: item, type: ref, ref: Catalog.Items, optional: true}
    - {name: qty, type: decimal, precision: 15, scale: 3}
    - {name: comment, type: string, length: 50, optional: true}
  extra:
    - {name: text, type: string, length: 50}
post_external: {transport: client, result_fields: [receipt], prepare: "x := 1", finish: "x := 1"}
approval:
  steps:
    - {name: head, role: Manager}
script_inline: |
  x := 1
`),
		"roles/manager.yaml": file("kind: role\nname: Manager\npermissions:\n  documents: {\"*\": [read]}\n"),
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// printFull - Full hujjatining mazmuni: har safar yangi nusxa, test bitta qiymatni almaştiradi.
func printFull() (map[string]any, map[string][]map[string]any) {
	return map[string]any{
			"id": "x", "version": int64(3), "posted": false, "state": "new", "date": time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC),
			"title": "Qoğoz", "note": "", "amount": "5.00", "count": int64(7), "urgent": true,
			"due":  time.Date(2026, 2, 28, 20, 0, 0, 123457000, time.UTC),
			"item": "0a1b2c3d-0000-4000-8000-00000000000f", "kind": "a", "props": `{"color": "oq", "weight": "1.500"}`, "receipt": nil, "total": "3.00",
		}, map[string][]map[string]any{"rows": {
			{"item": nil, "qty": "1.000", "comment": nil},
			{"item": nil, "qty": "2.000", "comment": "ikkinçi"},
		}}
}

func TestApprovalPrint(t *testing.T) {
	doc := printReg(t).Documents["Full"]
	print := func(change func(h map[string]any, s map[string][]map[string]any)) string {
		t.Helper()
		h, s := printFull()
		if change != nil {
			change(h, s)
		}
		p, err := approvalPrint(doc, h, s)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	base := print(nil)
	// Hisoblaş usuli özgarsa şu qator yiqiladi: approvalPrintRule ni oşiring, keyin yangi izni yozing. Aks holda yangilanişdan
	// oldingi kelişuvlar jimgina "hujjat özgargan" bölib qoladi.
	if want := "1:9eb0fd212f2c7647803e533a434e96f87e28e8f70ce882280a9587a1cfa0e0a0"; base != want {
		t.Errorf("iz %s, kutilgan %s (qoida raqami oşirildimi?)", base, want)
	}
	type M = map[string]any
	type R = map[string][]map[string]any
	tz := time.FixedZone("", 5*3600)
	for name, change := range map[string]func(M, R){
		"5 va 5.00":                   func(h M, _ R) { h["amount"] = "5" },
		"005.0":                       func(h M, _ R) { h["amount"] = "005.0" },
		"boşqa mintaqa":               func(h M, _ R) { h["due"] = time.Date(2026, 3, 1, 1, 0, 0, 123457000, tz) },
		"SQLite nanosekundi":          func(h M, _ R) { h["due"] = time.Date(2026, 2, 28, 20, 0, 0, 123456789, time.UTC) },
		"NULL va böş matn":            func(h M, _ R) { h["note"] = nil },
		"maydonning özi yöq":          func(h M, _ R) { delete(h, "note") },
		"UUID katta harfda":           func(h M, _ R) { h["item"] = strings.ToUpper(h["item"].(string)) },
		"JSONB yozuvi":                func(h M, _ R) { h["props"] = `{"weight":"1.5","color":"oq","made":null}` },
		"qatorda NULL va böş":         func(_ M, s R) { s["rows"][0]["comment"] = "" },
		"qatorda 2 va 2.000":          func(_ M, s R) { s["rows"][1]["qty"] = "2" },
		"böş bölim":                   func(_ M, s R) { s["extra"] = []map[string]any{} },
		"versiya, bosqiç, ötkazilgan": func(h M, _ R) { h["version"], h["state"], h["posted"], h["number"] = int64(9), "done", true, "N-1" },
		"kun içidagi vaqt":            func(h M, _ R) { h["date"] = time.Date(2026, 3, 1, 23, 59, 59, 0, time.UTC) },
		"taşqi tizim javobi":          func(h M, _ R) { h["receipt"] = "CHEK-1" },
	} {
		if got := print(change); got != base {
			t.Errorf("%s: iz özgardi, mazmun esa bir xil", name)
		}
	}
	for name, change := range map[string]func(M, R){
		"summa":                 func(h M, _ R) { h["amount"] = "5.01" },
		"izoh töldirildi":       func(h M, _ R) { h["note"] = "x" },
		"nol son töldirildi":    func(h M, _ R) { h["receipt"], h["count"] = nil, int64(0) },
		"belgi olindi":          func(h M, _ R) { h["urgent"] = false },
		"muddat":                func(h M, _ R) { h["due"] = time.Date(2026, 2, 28, 20, 0, 1, 0, time.UTC) },
		"xususiyat":             func(h M, _ R) { h["props"] = `{"color": "qora", "weight": "1.500"}` },
		"hisoblanadigan maydon": func(h M, _ R) { h["total"] = "4.00" },
		"keyingi kun":           func(h M, _ R) { h["date"] = time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC) },
		"mintaqada boşqa kun":   func(h M, _ R) { h["date"] = time.Date(2026, 3, 1, 4, 0, 0, 0, tz) }, // UTC da 28-fevral
		"qatorlar tartibi":      func(_ M, s R) { s["rows"][0], s["rows"][1] = s["rows"][1], s["rows"][0] },
		"yangi qator":           func(_ M, s R) { s["rows"] = append(s["rows"], map[string]any{}) },
		"boşqa bölimdagi qator": func(_ M, s R) { s["extra"] = []map[string]any{{"text": ""}} },
		"qiymat boşqa maydonda": func(h M, _ R) { h["title"], h["note"] = "", "Qoğoz" },
	} {
		if got := print(change); got == base {
			t.Errorf("%s: mazmun özgardi, iz esa öşa", name)
		}
	}
	if _, err := approvalPrint(doc, map[string]any{"title": "x"}, nil); err == nil {
		t.Error("sanasiz hujjatga iz berildi")
	}
}

// Bazadan öqilgan hujjatning izi yozilganining öziniki: ikkala bazada ham, demak ular orasida ham bir xil.
func TestSQLite_ApprovalPrintStored(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, printReg(t), nil, func(s *Server) { srv = s })
	runApprovalPrintStored(t, ts, srv)
}

func TestIntegration_ApprovalPrintStored(t *testing.T) {
	var srv *Server
	ts := testServerPostgresReg(t, printReg(t), nil, func(s *Server) { srv = s })
	runApprovalPrintStored(t, ts, srv)
}

func runApprovalPrintStored(t *testing.T, ts *httptest.Server, srv *Server) {
	doc := srv.reg().Documents["Full"]
	_, it := rbacCall(t, "POST", ts.URL+"/api/v1/catalogs/Items", "", map[string]any{"title": "Qoğoz"})
	item := it["id"].(string)
	e := boundEnv{t: t, base: ts.URL, doc: "Full"}
	mk := func(header map[string]any, rows ...map[string]any) string {
		t.Helper()
		id := e.ok("POST", "", "", map[string]any{"header": header, "sections": map[string]any{"rows": rows}})["id"].(string)
		h, s, err := srv.fetchDocument(context.Background(), doc, id)
		if err != nil {
			t.Fatal(err)
		}
		p, err := approvalPrint(doc, h.Fields, s)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	want := func(change func(h map[string]any)) string {
		t.Helper()
		h, s := printFull()
		h["item"], s["rows"][0]["item"] = item, item
		if change != nil {
			change(h)
		}
		p, err := approvalPrint(doc, h, s)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	got := mk(map[string]any{"title": "Qoğoz", "amount": "5", "count": 7, "urgent": true, "due": "2026-03-01T01:00:00.1234567+05:00", "item": item,
		"kind": "a", "props": map[string]any{"weight": "1.5", "color": "oq"}, "date": "2026-03-01T14:30:00+05:00"},
		map[string]any{"item": item, "qty": "1"}, map[string]any{"qty": "2.0", "comment": "ikkinçi"})
	if got != want(nil) {
		t.Error("bazadan öqilgan hujjatning izi boşqa")
	}
	got = mk(map[string]any{"title": "Qoğoz", "note": "", "amount": "5.00", "count": nil, "urgent": false, "due": nil, "item": nil,
		"kind": nil, "props": map[string]any{}, "date": "2026-03-01T09:30:00Z"},
		map[string]any{"item": item, "qty": "1.000", "comment": ""}, map[string]any{"item": nil, "qty": "2.000", "comment": "ikkinçi"})
	if got != want(func(h map[string]any) {
		for _, f := range []string{"note", "count", "urgent", "due", "item", "kind", "props"} {
			delete(h, f)
		}
	}) {
		t.Error("böş qiymatli hujjatning izi boşqa")
	}
}

type boundOpen func(t *testing.T, reg *metadata.SchemaRegistry, now func() time.Time, mod func(*Server)) *httptest.Server

func TestSQLite_ApprovalBoundLife(t *testing.T) { runApprovalBoundLife(t, testServerSQLiteReg) }

func TestIntegration_ApprovalBoundLife(t *testing.T) { runApprovalBoundLife(t, testServerPostgresReg) }

func runApprovalBoundLife(t *testing.T, open boundOpen) {
	ctx := context.Background()
	type M = map[string]any
	setup := func(t *testing.T, now func() time.Time) (boundEnv, *Server) {
		var srv *Server
		ts := open(t, boundReg(t), now, func(s *Server) { srv = s })
		return boundEnv{t: t, base: ts.URL}, srv
	}
	status := func(t *testing.T, e boundEnv, id, want string, changed bool) {
		t.Helper()
		if b := e.ok("GET", id, "/approval", nil); b["status"] != want || b["changed"] != changed {
			t.Errorf("holat %v, changed %v (kutilgan %q, %v)", b["status"], b["changed"], want, changed)
		}
	}
	edit := func(e boundEnv, id string, header M) {
		e.t.Helper()
		e.ok("PUT", id, "", M{"header": header})
	}

	t.Run("keyin qöşilgan maydon", func(t *testing.T) {
		e, srv := setup(t, nil)
		var ids []string
		for range 6 {
			id := e.mk("100.00")
			e.approve(id)
			ids = append(ids, id)
		}
		doc := strings.Replace(boundDocYAML, "tabular_sections:\n", "  - {name: note, type: string, length: 50, optional: true}\n"+
			"  - {name: discount, type: decimal, precision: 15, scale: 2, optional: true}\n  - {name: urgent, type: bool}\n"+
			"tabular_sections:\n  extra:\n    - {name: text, type: string, length: 50}\n", 1)
		doc = strings.Replace(doc, "scale: 3}\n", "scale: 3}\n    - {name: comment, type: string, length: 50, optional: true}\n", 1)
		reg := boundRegWith(t, doc)
		var err error
		if eng, ok := srv.Store.(*sqlite.Engine); ok {
			_, err = sqlite.MigrateSchema(ctx, eng, reg, false)
		} else {
			_, err = postgres.MigrateSchema(ctx, testDB(t), reg, false)
		}
		if err != nil {
			t.Fatal(err)
		}
		srv.regv.Store(reg)
		rows := func(m M) M { m["item"], m["qty"] = "a", "5"; return M{"rows": []M{m}} }
		// Böş turganda kelişuv joyida: forma böş maydonlarni ham yuboradi.
		status(t, e, ids[0], "approved", false)
		e.ok("PUT", ids[0], "", M{"header": M{"note": "", "discount": nil, "urgent": false}, "sections": M{"rows": rows(M{"comment": ""})["rows"], "extra": []M{}}})
		status(t, e, ids[0], "approved", false)
		e.ok("POST", ids[0], "/post", M{})
		for i, body := range []M{{"header": M{"note": "x"}}, {"header": M{"discount": "0"}}, {"header": M{"urgent": true}},
			{"sections": rows(M{"comment": "x"})}, {"sections": M{"extra": []M{{"text": "x"}}}}} {
			id := ids[i+1]
			e.ok("PUT", id, "", body)
			status(t, e, id, "", true)
			code, b := e.call("POST", id, "/post", M{})
			e.refused(id, code, b, "approval_changed", false, "100.00")
		}
	})

	t.Run("izsiz va boşqa qoidadagi eski kelişuv", func(t *testing.T) {
		e, srv := setup(t, nil)
		old := func(e boundEnv, id, print string) {
			t.Helper()
			doc := e.doc
			if doc == "" {
				doc = "Purchase"
			}
			st, err := srv.loadApproval(ctx, doc, id)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(st.Print, "1:") {
				t.Errorf("izda qoida raqami yöq: %q", st.Print)
			}
			if print != "" {
				print += strings.TrimPrefix(st.Print, "1:")
			}
			st.Print = print
			if err := srv.saveApproval(ctx, doc, id, st); err != nil {
				t.Fatal(err)
			}
		}
		for _, rule := range []string{"", "2:"} {
			id := e.mk("100.00")
			e.approve(id)
			old(e, id, rule)
			status(t, e, id, "", false) // nimaga berilgani nomaʼlum, "özgargan" deyilmaydi
			code, b := e.call("POST", id, "/post", M{})
			e.refused(id, code, b, "approval_required", false, "100.00")
			e.approve(id)
			e.ok("POST", id, "/post", M{})
			old(e, id, rule)
			status(t, e, id, "approved", false) // ötkazilgani öz holida qoladi
			e.ok("POST", id, "/repost", M{"header": M{"amount": "100"}})
			code, b = e.call("POST", id, "/repost", M{"header": M{"amount": "101"}})
			e.refused(id, code, b, "approval_posted", true, "100.00")

			// require_for_post siz: avvalgidek körinadi, özgarişsiz saqlaşda qoladi, özgarsa bekor böladi, ötkazişga tösiq emas.
			ask := e
			ask.doc = "Ask"
			id = ask.mk("100.00")
			ask.approve(id)
			old(ask, id, rule)
			status(t, ask, id, "approved", false)
			edit(ask, id, M{"amount": "100"})
			status(t, ask, id, "approved", false)
			edit(ask, id, M{"amount": "101"})
			status(t, ask, id, "", true)
			ask.ok("POST", id, "/post", M{})
		}
	})

	t.Run("require_for_post siz", func(t *testing.T) {
		e, _ := setup(t, nil)
		e.doc = "Ask"
		id := e.mk("100.00")
		e.approve(id)
		edit(e, id, M{"amount": "100"})
		status(t, e, id, "approved", false)
		edit(e, id, M{"amount": "101"})
		status(t, e, id, "", true)
		e.ok("POST", id, "/post", M{})
	})

	t.Run("kutilayotgan kelişuv", func(t *testing.T) {
		e, _ := setup(t, nil)
		id := e.mk("100.00")
		e.ok("POST", id, "/approval/submit", M{})
		if _, l := rbacCallList(t, e.base+"/api/v1/approvals", ""); len(l) != 1 {
			t.Errorf("menga kelganlar: %v", l)
		}
		edit(e, id, M{"amount": "900"})
		status(t, e, id, "", false)
		if _, l := rbacCallList(t, e.base+"/api/v1/approvals", ""); len(l) != 0 {
			t.Errorf("özgargan hujjat qaror kutyapti: %v", l)
		}
		if code, b := e.call("POST", id, "/approval/decide", M{"decision": "approve"}); code != http.StatusConflict || b["code"] != "approval_state" {
			t.Errorf("özgargan hujjatga qaror: %d %v", code, b)
		}
		// Asl holiga qaytarilgani ham qayta yuboriladi; versiyasi töğri qaror ötadi.
		edit(e, id, M{"amount": "100"})
		status(t, e, id, "", false)
		e.ok("POST", id, "/approval/submit", M{})
		if b := e.ok("POST", id, "/approval/decide", M{"decision": "approve", "version": e.header(id)["version"]}); b["status"] != "approved" {
			t.Errorf("qaror: %v", b)
		}
		e.ok("POST", id, "/post", M{})
	})

	t.Run("sörov tili bilan özgartiriş", func(t *testing.T) {
		e, _ := setup(t, nil)
		id := e.mk("100.00")
		e.approve(id)
		if code, b := rbacCall(t, "POST", e.base+"/api/v1/query/exec", "", M{"query": "UPDATE Document.Purchase SET amount = 900"}); code != http.StatusOK {
			t.Fatalf("UPDATE: %d %v", code, b)
		}
		status(t, e, id, "", true)
		code, b := e.call("POST", id, "/post", M{})
		e.refused(id, code, b, "approval_changed", false, "900.00")
	})

	// Kelişuv yoki mazmun ötkazişning istalgan öqişidan keyin (boşqa server jarayonida) özgaradi: eng oxirgisi - tranzaksiya
	// boşlanişidan oldingisi, uni faqat tranzaksiya içidagi tekşiruv uşlaydi.
	t.Run("ötkaziş paytida özgargan", func(t *testing.T) {
		var srv *Server
		var bs *boundStore
		ts := open(t, boundReg(t), nil, func(s *Server) {
			srv, bs = s, &boundStore{Engine: s.Store, SettingsStore: s.Store.(storage.SettingsStore), EventPreparer: s.Store.(storage.EventPreparer)}
			s.Store = bs
		})
		e := boundEnv{t: t, base: ts.URL}
		doc := srv.reg().Documents["Purchase"]
		for what, change := range map[string]func(id string) error{
			"kelişuv": func(id string) error {
				return srv.saveApproval(ctx, "Purchase", id, &approvalState{Round: 1, Reset: "approved", Steps: []approvalStep{}})
			},
			"mazmun": func(id string) error { return document.Update(ctx, bs.Engine, doc, id, M{"amount": "900.00"}, nil) },
		} {
			reads := 0
			for n := 1; ; n++ {
				id, left := e.mk("100.00"), n
				e.approve(id)
				bs.onFind = func(tbl string, _ []storage.Record) {
					if tbl != postgres.DocumentTable("Purchase") {
						return
					}
					if left--; left == 0 {
						bs.onFind = nil
						if err := change(id); err != nil {
							t.Errorf("%s: %v", what, err)
						}
					}
				}
				code, b := e.call("POST", id, "/post", M{})
				fired := bs.onFind == nil
				bs.onFind = nil
				if !fired {
					break
				}
				reads++
				if h := e.header(id); code != http.StatusConflict || h["posted"] != false {
					t.Errorf("%s, %d-öqişdan keyin: %d %v, posted=%v", what, n, code, b, h["posted"])
				}
				if recs, err := bs.Engine.Find(ctx, storage.Query{Table: postgres.RegisterTable("Spent"), Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}}); err != nil || len(recs) != 0 {
					t.Errorf("%s, %d-öqişdan keyin harakat qoldi: %v %v", what, n, recs, err)
				}
			}
			if reads < 2 {
				t.Errorf("%s: %d ta öqiş - ötkaziş kutilganidek emas", what, reads)
			}
		}
	})

	// Yarim tun: keça kelişilgan hujjat bugun ötkazilsa sanasi özgarmaydi va kelişuv yaroqli.
	t.Run("yarim tun", func(t *testing.T) {
		clock := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
		e, _ := setup(t, func() time.Time { return clock })
		mk := func(date string) string {
			id := e.mk("100.00")
			edit(e, id, M{"date": date})
			e.approve(id)
			return id
		}
		late, night, other, client := mk("2026-12-27T09:00:00Z"), mk("2026-12-27T10:00:00Z"), mk("2026-12-27T11:00:00Z"), mk("2026-12-27T12:00:00Z")
		post := func(id string, body M, want string) {
			t.Helper()
			e.ok("POST", id, "/post", body)
			if h := e.header(id); h["posted"] != true || h["date"] != want {
				t.Errorf("posted=%v date=%v (kutilgan %s)", h["posted"], h["date"], want)
			}
		}
		// 23:59:59 da ikkita: ikkinçisiga keyingi soniya ertangi kun bölardi - sana şu kunda qoladi.
		clock = time.Date(2026, 12, 27, 23, 59, 59, 0, time.UTC)
		post(night, M{"interactive": true}, "2026-12-27T23:59:59Z")
		post(other, M{"interactive": true}, "2026-12-27T23:59:59Z")
		clock = time.Date(2026, 12, 28, 0, 1, 0, 0, time.UTC)
		post(late, M{"interactive": true, "period": "2026-12-27T09:00:00Z"}, "2026-12-27T09:00:00Z")
		// Bugungi sana bilan ötkaziş - boşqa mazmun: qayta kelişiladi.
		code, b := e.call("POST", client, "/post", M{"interactive": true, "period": "2026-12-28T00:01:00Z"})
		e.refused(client, code, b, "approval_changed", false, "100.00")
		post(client, M{}, "2026-12-27T12:00:00Z")
	})

	t.Run("guruhli qayta ötkaziş", func(t *testing.T) {
		e, srv := setup(t, nil)
		posted := func() string {
			id := e.mk("100.00")
			e.approve(id)
			e.ok("POST", id, "/post", M{})
			return id
		}
		repost := func(body M) M {
			t.Helper()
			code, b := rbacCall(t, "POST", e.base+"/api/v1/repost", "", body)
			if code != http.StatusOK {
				t.Fatalf("qayta ötkaziş: %d %v", code, b)
			}
			return b
		}
		same, none, touched := posted(), posted(), posted()
		// Almaşuvdan kelgan hujjatning şu bazada kelişuvi yöq: ötkazilgan edi, qayta ötadi.
		if err := srv.Store.(storage.SettingsStore).SetSetting(ctx, approvalKey("Purchase", none), ""); err != nil {
			t.Fatal(err)
		}
		all := M{"from": "2026-11-01T00:00:00Z", "all": true}
		if b := repost(all); b["done"] != true || b["reposted"] != float64(3) {
			t.Fatalf("özgarmagan hujjatlar: %v", b)
		}
		srv.RepostPause = func() { // boşqa server jarayoni navbatdagi hujjatni özgartirdi
			if err := document.Update(ctx, srv.Store, srv.reg().Documents["Purchase"], touched, M{"amount": "900.00"}, nil); err != nil {
				t.Error(err)
			}
		}
		b := repost(all)
		srv.RepostPause = nil
		if f, _ := b["failed"].(M); b["done"] != false || b["pending"] != float64(1) || f["id"] != touched || f["code"] != "approval_changed" {
			t.Fatalf("özgargan hujjat: %v", b)
		}
		for id, want := range map[string]bool{same: true, none: true, touched: false} {
			if h := e.header(id); h["posted"] != want {
				t.Errorf("%s: posted=%v, kutilgan %v", id, h["posted"], want)
			}
		}
		if b := repost(M{"continue": true}); b["done"] != false {
			t.Fatalf("kelişilmagan hujjat davom etişda ötdi: %v", b)
		}
		e.approve(touched)
		if b := repost(M{"continue": true}); b["done"] != true || e.header(touched)["posted"] != true {
			t.Errorf("qayta kelişilgandan keyin: %v", b)
		}
	})
}
