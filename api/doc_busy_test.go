package api

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Ötkazilgan hujjat tahriri (bekor qiliş - yoziş - ötkaziş) ketayotganda şu hujjatga boşqa amal qilinmaydi (0.59): avval
// orada hujjat "qoralama" körinib, uni boşqa odam saqlaşi, ötkazişi yoki belgilaşi mumkin edi va tahrir yöqolardi.
func TestSQLite_EditedDocumentBusy(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, nil), nil, func(s *Server) { srv = s })
	runDocBusy(t, newRepostEnv(t, ts, srv))
}

func TestIntegration_EditedDocumentBusy(t *testing.T) {
	var srv *Server
	ts := testServerPostgresReg(t, repostReg(t, nil), nil, func(s *Server) { srv = s })
	runDocBusy(t, newRepostEnv(t, ts, srv))
}

func runDocBusy(t *testing.T, e *repostEnv) {
	e.doc("Receipt", "10", "2026-01-02T09:00:00Z", true)
	sale := e.doc("Sale", "3", "2026-01-05T09:00:00Z", true)
	other := e.doc("CashIn", "5", "2026-01-05T09:00:00Z", false)
	path := "documents/Sale/" + sale
	at, goOn := make(chan struct{}), make(chan struct{})
	e.srv.editPause = func() { close(at); <-goOn }
	type answer struct {
		code int
		body map[string]any
	}
	edited, read := make(chan answer, 1), make(chan answer, 1)
	send := func(ch chan answer, method, p string, body any) {
		resp, b := doJSON(t, method, e.ts.URL+"/api/v1/"+p, body)
		ch <- answer{resp.StatusCode, b}
	}
	change := map[string]any{"header": map[string]any{"quantity": "4"}}
	go send(edited, "POST", path+"/repost", change)
	select {
	case <-at:
	case <-time.After(15 * time.Second):
		t.Fatal("tahrir boşlanmadi")
	}
	for _, c := range []struct {
		what, method, path string
		body               any
	}{
		{"saqlaş", "PUT", path, map[string]any{"header": map[string]any{"quantity": "9"}}},
		{"ötkaziş", "POST", path + "/post", map[string]any{}},
		{"bekor qiliş", "POST", path + "/unpost", nil},
		{"belgilaş", "POST", path + "/deletion-mark", map[string]any{"deleted": true}},
		{"ikkinçi tahrir", "POST", path + "/repost", change},
	} {
		if code, b := e.call(c.method, c.path, c.body); code != http.StatusConflict || b["code"] != "document_busy" {
			t.Errorf("%s: %d %v", c.what, code, b)
		}
	}
	// Boşqa hujjat işlayveradi; öqiş esa tahrir tugaşini kutadi va oraliq holatni körsatmaydi.
	if code, b := e.call("POST", "documents/CashIn/"+other+"/post", map[string]any{}); code != 200 {
		t.Errorf("boşqa hujjat: %d %v", code, b)
	}
	go send(read, "GET", path, nil)
	select {
	case a := <-read:
		t.Errorf("oraliq holat körindi: posted=%v", a.body["header"].(map[string]any)["posted"])
		read <- a
	case <-time.After(150 * time.Millisecond):
	}
	e.srv.editPause = nil
	close(goOn)
	if a := <-edited; a.code != 200 {
		t.Fatalf("tahrir: %d %v", a.code, a.body)
	}
	if h := (<-read).body["header"].(map[string]any); h["posted"] != true || !strings.HasPrefix(h["quantity"].(string), "4") {
		t.Errorf("öqilgan hujjat: %v", h)
	}
	if h := e.get("Sale", sale); h["posted"] != true || h["deleted"] == true || !strings.HasPrefix(h["quantity"].(string), "4") {
		t.Errorf("yakuniy hujjat: %v", h)
	}
	if code, b := e.call("POST", path+"/unpost", nil); code != http.StatusNoContent {
		t.Errorf("tugagaç bekor qiliş: %d %v", code, b)
	}
}
