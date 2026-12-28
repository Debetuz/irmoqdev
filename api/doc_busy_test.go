package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// Ötkazilgan hujjat tahriri ketayotganda (oçiq tranzaksiya, hali yozilmagan) boşqalar uning oraliq holatini körmaydi (0.63):
// öqiş kutmaydi va oldingi ötkazilgan holatni beradi, şu hujjatni özgartiradigan amal esa darhol yoki tahrir tugaşini kutib rad
// etiladi - u eski holatga qarab boşlangan edi. Avval (0.59) ular vaqtinça "hujjat band" deb rad etilardi, öqiş esa kutib turardi.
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
	e.doc("Receipt", "100", "2026-01-02T09:00:00Z", true)
	change := func(q string) map[string]any { return map[string]any{"header": map[string]any{"quantity": q}} }
	for _, c := range []struct {
		what, method, path string
		body               any
		waits              bool // tahrir tugaşini kutadi; aks holda darhol javob
		errCode            string
	}{
		{"saqlaş", "PUT", "", change("9"), false, "already_posted"},
		{"ötkaziş", "POST", "/post", map[string]any{}, false, "already_posted"},
		{"belgilaş", "POST", "/deletion-mark", map[string]any{"deleted": true}, true, "stale_state"},
		{"bekor qiliş", "POST", "/unpost", nil, true, "stale_state"},
		{"ikkinçi tahrir", "POST", "/repost", change("9"), true, "stale_state"},
	} {
		t.Run(c.what, func(t *testing.T) {
			e := &repostEnv{t: t, ts: e.ts, srv: e.srv, item: e.item}
			sale := e.doc("Sale", "3", "2026-01-05T09:00:00Z", true)
			other := e.doc("CashIn", "5", "2026-01-05T09:00:00Z", false)
			path := "documents/Sale/" + sale
			state := func() string {
				h := e.get("Sale", sale)
				return fmt.Sprintf("posted=%v quantity=%v", h["posted"], h["quantity"])
			}
			type answer struct {
				code int
				body map[string]any
			}
			start := func(method, p string, body any) chan answer {
				ch := make(chan answer, 1)
				go func() {
					code, b := callCtx(context.Background(), method, e.ts.URL+"/api/v1/"+p, body)
					ch <- answer{code, b}
				}()
				return ch
			}
			at, goOn := make(chan struct{}), make(chan struct{})
			e.srv.editPause = func() { close(at); <-goOn }
			edited := start("POST", path+"/repost", change("4"))
			select {
			case <-at:
			case <-time.After(15 * time.Second):
				t.Fatal("tahrir boşlanmadi")
			}
			e.srv.editPause = nil
			if got := state(); got != "posted=true quantity=3.000" {
				t.Errorf("tahrir paytida öqildi: %s", got)
			}
			db, pg := storeDB(e.srv)
			if pg { // SQLite'da yozuvçi bitta: u yerda boşqa hujjat ham navbat kutadi
				if code, b := e.call("POST", "documents/CashIn/"+other+"/post", map[string]any{}); code != 200 {
					t.Errorf("boşqa hujjat: %d %v", code, b)
				}
			}
			op := start(c.method, path+c.path, c.body)
			if c.waits && pg {
				waitBlocked(t, db, 1)
			}
			if c.waits {
				select {
				case a := <-op:
					t.Fatalf("tahrir tugaşini kutmadi: %d %v", a.code, a.body)
				case <-time.After(150 * time.Millisecond):
				}
			}
			close(goOn)
			if a := <-edited; a.code != 200 {
				t.Errorf("tahrir: %d %v", a.code, a.body)
			}
			if a := <-op; a.code != 409 || a.body["code"] != c.errCode {
				t.Errorf("javob: %d %v", a.code, a.body)
			}
			e.is("yakuniy hujjat", state(), "posted=true quantity=4.000")
		})
	}
}

// Almaşuv hujjatni vaqtinça bekor qilgan payt u band (docgate.go): hamma yozuvçi amal rad etiladi, öqiş esa kutadi.
func TestDocGate_HeldByExchange(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, repostReg(t, nil), nil, func(s *Server) { srv = s })
	e := newRepostEnv(t, ts, srv)
	in := e.doc("CashIn", "5", "2026-01-05T09:00:00Z", true)
	path := "documents/CashIn/" + in
	free, err := srv.docs.edit(in)
	if err != nil {
		t.Fatal(err)
	}
	change := map[string]any{"header": map[string]any{"amount": "4"}}
	for _, c := range []struct {
		what, method, path string
		body               any
	}{
		{"saqlaş", "PUT", path, change},
		{"ötkaziş", "POST", path + "/post", map[string]any{}},
		{"bekor qiliş", "POST", path + "/unpost", nil},
		{"belgilaş", "POST", path + "/deletion-mark", map[string]any{"deleted": true}},
		{"tahrir", "POST", path + "/repost", change},
	} {
		if code, b := e.call(c.method, c.path, c.body); code != http.StatusConflict || b["code"] != "document_busy" {
			t.Errorf("%s: %d %v", c.what, code, b)
		}
	}
	read := make(chan int, 1)
	go func() {
		code, _ := callCtx(context.Background(), "GET", ts.URL+"/api/v1/"+path, nil)
		read <- code
	}()
	select {
	case code := <-read:
		t.Errorf("öqiş kutmadi: %d", code)
	case <-time.After(150 * time.Millisecond):
		free()
		if code := <-read; code != http.StatusOK {
			t.Errorf("öqiş: %d", code)
		}
	}
	e.ok("POST", path+"/repost", change)
}
