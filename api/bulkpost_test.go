package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Qoralamalarni davr va tur böyiça ötkaziş, serverda (0.59).
func bulkFS(fs fstest.MapFS) {
	namedBatches(fs)
	f := fs["documents/cashin.yaml"]
	f.Data = []byte(strings.Replace(string(f.Data), "header:\n", "post_question: |\n  if object.amount == \"777\" || object.amount == \"777.00\" {\n      ask(\"Aniqmi?\")\n  }\nheader:\n", 1))
	fs["documents/memo.yaml"] = &fstest.MapFile{Data: []byte("kind: document\nname: Memo\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n")}
	// Röyxatdagi tugma bilan bir xil qoida (docposting.go): harakatsiz, lekin ötkaziş maʼnoli deb eʼlon qilingan tur kiradi.
	fs["documents/order.yaml"] = &fstest.MapFile{Data: []byte("kind: document\nname: Order\nposting: true\nheader:\n  - {name: note, type: string, length: 50, optional: true}\n")}
}

func TestSQLite_BulkPost(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, bulkFS), nil, func(s *Server) { srv = s })
	runBulkPost(t, newRepostEnv(t, ts, srv), ts)
}

func TestIntegration_BulkPost(t *testing.T) {
	var srv *Server
	ts := testServerPostgresReg(t, repostReg(t, bulkFS), nil, func(s *Server) { srv = s })
	runBulkPost(t, newRepostEnv(t, ts, srv), ts)
}

func (e *repostEnv) job(body map[string]any) map[string]any {
	e.t.Helper()
	code, b := e.call("POST", "bulk-post", body)
	if code != http.StatusAccepted {
		e.t.Fatalf("bulk-post: %d %v", code, b)
	}
	return e.jobDone(b["job"].(string))
}

func (e *repostEnv) jobDone(id string) map[string]any {
	e.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if _, j := e.call("GET", "background/"+id, nil); j["state"] != "running" {
			return j
		}
	}
	e.t.Fatal("iş tugamadi")
	return nil
}

func runBulkPost(t *testing.T, e *repostEnv, ts *httptest.Server) {
	draft := func(name string, head map[string]any) string {
		t.Helper()
		return e.create("documents/"+name, map[string]any{"header": head})
	}
	// Sotuv kirimdan oldin yaratilgan, lekin sanasi keyin: sana tartibida ötsa hammasi ötadi.
	sale := draft("Sale", map[string]any{"item": e.item, "quantity": "3", "date": "2026-01-10T09:00:00Z"})
	in := draft("Receipt", map[string]any{"item": e.item, "quantity": "5", "note": "b0", "date": "2026-01-05T09:00:00Z"})
	big := draft("Sale", map[string]any{"item": e.item, "quantity": "50", "date": "2026-01-20T09:00:00Z"})
	feb := draft("Sale", map[string]any{"item": e.item, "quantity": "1", "date": "2026-02-01T00:00:00Z"})
	ask := draft("CashIn", map[string]any{"amount": "777", "date": "2026-01-15T09:00:00Z"})
	cash := draft("CashIn", map[string]any{"amount": "5", "date": "2026-01-31T23:59:59Z"})
	marked := draft("CashIn", map[string]any{"amount": "6", "date": "2026-01-15T09:00:00Z"})
	e.call("POST", "documents/CashIn/"+marked+"/deletion-mark", map[string]any{"deleted": true})
	draft("Memo", map[string]any{"date": "2026-01-15T09:00:00Z"})
	out := draft("CashOut", map[string]any{"amount": "1", "date": "2026-01-31T23:59:59Z"})

	jan := map[string]any{"from": "2026-01-01", "to": "2026-01-31"}
	with := func(kv map[string]any) map[string]any {
		m := map[string]any{}
		for k, v := range jan {
			m[k] = v
		}
		for k, v := range kv {
			m[k] = v
		}
		return m
	}
	// Avval sanaş: heç narsa ötkazilmaydi; harakat yozmaydigan hujjat turi röyxatda yöq.
	code, b := e.call("POST", "bulk-post", with(map[string]any{"dry_run": true}))
	counts := map[string]float64{}
	types, _ := b["documents"].([]any)
	for _, x := range types {
		m := x.(map[string]any)
		counts[m["name"].(string)] = m["drafts"].(float64)
	}
	if code != 200 || counts["Sale"] != 2 || counts["Receipt"] != 1 || counts["CashIn"] != 2 || counts["CashOut"] != 1 {
		t.Fatalf("sanaş: %d %v", code, b)
	}
	if _, has := counts["Memo"]; has {
		t.Error("harakat yozmaydigan hujjat röyxatda")
	}
	if n, has := counts["Order"]; !has || n != 0 {
		t.Errorf("posting: true tur röyxatda yöq: %v", counts)
	}
	if e.get("Sale", sale)["posted"] != false {
		t.Error("sanaşda ötkazib yubordi")
	}

	j := e.job(with(map[string]any{"documents": []string{"Sale", "Receipt", "CashIn"}}))
	r, _ := j["result"].(map[string]any)
	failed, _ := r["failed_list"].([]any)
	if j["state"] != "done" || j["kind"] != "bulk_post" || r["posted"] != float64(3) || r["failed"] != float64(2) || len(failed) != 2 {
		t.Fatalf("natija: %v", j)
	}
	why := map[string]map[string]any{}
	for _, x := range failed {
		f := x.(map[string]any)
		why[f["id"].(string)] = f
	}
	if why[big]["code"] != "rejected" || why[big]["error"] != "partiya yetmadi" || why[ask]["code"] != "confirm_required" {
		t.Errorf("sabablar: %v", failed)
	}
	for _, c := range []struct {
		name, id string
		posted   bool
	}{{"Sale", sale, true}, {"Receipt", in, true}, {"CashIn", cash, true}, {"Sale", big, false}, {"CashIn", ask, false}, {"Sale", feb, false}, {"CashOut", out, false}} {
		if got := e.get(c.name, c.id)["posted"]; got != c.posted {
			t.Errorf("%s %v: posted=%v, kutilgan %v", c.name, c.id, got, c.posted)
		}
	}
	if j := e.job(with(map[string]any{"documents": []string{"Receipt"}})); j["state"] != "done" || j["result"].(map[string]any)["posted"] != float64(0) {
		t.Errorf("takror: %v", j)
	}

	for what, body := range map[string]map[string]any{
		"tursiz": jan, "nomaʼlum tur": with(map[string]any{"documents": []string{"Yoq"}}), "harakatsiz tur": with(map[string]any{"documents": []string{"Memo"}}),
		"teskari davr": {"from": "2026-02-01", "to": "2026-01-01", "documents": []string{"Sale"}}, "sana": {"from": "01.01.2026", "documents": []string{"Sale"}},
	} {
		if code, b := e.call("POST", "bulk-post", body); code != 400 {
			t.Errorf("%s: %d %v", what, code, b)
		}
	}
	// Qayta ötkaziş ketayotganda boşlanmaydi.
	e.paused(map[string]any{"from": "2026-01-01T00:00:00Z"}, func() {
		if code, b := e.call("POST", "bulk-post", with(map[string]any{"documents": []string{"Sale"}})); code != http.StatusConflict || b["code"] != "repost_running" {
			t.Errorf("qayta ötkaziş paytida: %d %v", code, b)
		}
	})
	if e.srv.IdleFor() > time.Minute {
		t.Error("IdleFor")
	}
}
