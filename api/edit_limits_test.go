package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Tahrir tranzaksiyasi muddatlari: qulf kutiş ham, qulf olingandan COMMIT gaça bölgan vaqt ham çegaralangan. Muddat tugasa hujjat
// avvalgidek, xato esa nima qiliş kerakligini aytadi.

// slowReg - Move hujjati: note = "hisob" - skript çeksiz hisoblaydi, "sorov" - bazaga uzluksiz sörov yuboradi.
func slowReg(t *testing.T) *metadata.SchemaRegistry {
	fs := rvMoveFS(", non_negative: true")
	y := string(fs["documents/move.yaml"].Data)
	fs["documents/move.yaml"] = rvFile(strings.Replace(y, "script_inline: |\n", `script_inline: |
  if header.note == "hisob" { for { x := 1 } }
  if header.note == "sorov" { for { query.run("SELECT COUNT(*) AS n FROM Register.Stock AS s", {}) } }
`, 1))
	return rvLoad(t, fs)
}

type timed struct {
	code int
	body map[string]any
	took time.Duration
}

func (e *repostEnv) timed(method, path string, body any) chan timed {
	ch, at := make(chan timed, 1), time.Now()
	go func() {
		code, b := callCtx(context.Background(), method, e.ts.URL+"/api/v1/"+path, body)
		ch <- timed{code, b, time.Since(at)}
	}()
	return ch
}

// otherLimit - sinalayotgan qisqa çegara işlamasa, javob boşqa çegaraga (5 soniya) yetib keladi. Undan kiçik har qanday vaqt töğri:
// yuklangan kompyuterda sörovning özi ham bir neça soniya olişi mumkin.
const otherLimit = 4500 * time.Millisecond

// busyText - 503 busy va matnida kerakli maslahat.
func busyText(t *testing.T, what string, a timed, text string) {
	t.Helper()
	if s := fmt.Sprint(a.body["error"]); a.code != http.StatusServiceUnavailable || a.body["code"] != "busy" || !strings.HasPrefix(s, "tahrir yozilmadi") || !strings.Contains(s, text) {
		t.Errorf("%s: %d %v", what, a.code, a.body)
	}
}

// Sekin skript: tahrir muddatida töxtatiladi, uni kutgan boşqa yozuvçi xatosiz ötadi. "asl muddat" - platforma qiymatlari bilan
// (SQLite'da yozuvçi bitta, boşqalari köpi bilan 5 soniya kutadi).
func TestEdit_SlowScript(t *testing.T) {
	for _, tc := range []struct {
		note   string
		limits storage.TxLimits
		most   time.Duration
	}{
		{"hisob", storage.TxLimits{Wait: 5 * time.Second, Hold: 400 * time.Millisecond, Commit: 5 * time.Second, Total: 10 * time.Second}, 1500 * time.Millisecond},
		{"sorov", storage.TxLimits{Wait: 5 * time.Second, Hold: 400 * time.Millisecond, Commit: 5 * time.Second, Total: 10 * time.Second}, 1500 * time.Millisecond},
		{"sorov", storage.TxLimits{}, 4900 * time.Millisecond},
	} {
		t.Run(fmt.Sprintf("%s, asl muddat=%v", tc.note, tc.limits == storage.TxLimits{}), func(t *testing.T) {
			eachStore(t, slowReg, func(t *testing.T, e *repostEnv, pg bool) {
				if pg && tc.limits == (storage.TxLimits{}) {
					t.Skip("PostgreSQL'da asl muddat 15 soniya, u boşqa hujjatlarni töxtatmaydi")
				}
				id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
				same := e.create("documents/Move", moveBody("B", moveDay, rvRow("receipt", "A", "x", "1", "1")))
				before := e.version("Move", id)
				// Band kompyuterda muddat skriptgaça, tayyorgarlikning özida tugaydi: boşqa yozuvçi boşlanmagan, hujjat avvalgidek. Kengroq
				// muddat bilan qaytadan (ilgari test kelmaydigan javobni kutib qolardi).
				limits, most := tc.limits, tc.most
				var a timed
				var other chan timed
				for try := 1; other == nil; try++ {
					if try > 4 {
						t.Fatalf("tahrir skriptgaça yetmadi: %d %v", a.code, a.body)
					}
					if try > 1 {
						most += limits.Hold
						limits.Hold *= 2
					}
					e.srv.editTest.limits = limits
					e.srv.editWritten = sync.OnceFunc(func() { other = e.timed("POST", "documents/Move/"+same+"/post", map[string]any{}) }) // öşa qoldiq kaliti
					a = <-e.timed("POST", "documents/Move/"+id+"/repost", moveBody(tc.note, moveDay, rvRow("receipt", "A", "x", "9", "90")))
				}
				busyText(t, "tahrir", a, "ötkazişdan çiqaring, özgartiring va qayta ötkazing")
				if a.took > most {
					t.Errorf("tahrir %v da töxtadi, kutilgan %v gaça", a.took, most)
				}
				if b := <-other; b.code != 200 {
					t.Errorf("boşqa yozuvçi: %d %v (%v)", b.code, b.body, b.took)
				}
				if h := e.get("Move", id); h["posted"] != true || h["note"] != "A" || e.version("Move", id) != before {
					t.Errorf("hujjat özgardi: %v", h)
				}
				e.is("qoldiq", rvBal(t, e.srv, "Stock", "A", "x"), "11.000/101.00")
			})
		})
	}
}

// Skriptning bitta sörovi bazada qotib qoldi (jadval qulfi): muddat uni ham uzadi.
func TestEdit_StuckQuery(t *testing.T) {
	pgOnly(t)
	fs := rvMoveFS(", non_negative: true")
	fs["catalogs/items.yaml"] = rvFile("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n")
	y := string(fs["documents/move.yaml"].Data)
	fs["documents/move.yaml"] = rvFile(strings.Replace(y, "script_inline: |\n", "script_inline: |\n  query.run(\"SELECT COUNT(*) AS n FROM Catalog.Items AS i\", {})\n", 1))
	var srv *Server
	ts := testServerPostgresReg(t, rvLoad(t, fs), nil, func(s *Server) { srv = s })
	e := &repostEnv{t: t, ts: ts, srv: srv}
	id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
	db, _ := storeDB(srv)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("LOCK TABLE " + postgres.CatalogTable("Items") + " IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	srv.editTest.limits = storage.TxLimits{Wait: 5 * time.Second, Hold: 500 * time.Millisecond, Commit: 5 * time.Second, Total: 10 * time.Second}
	a := <-e.timed("POST", "documents/Move/"+id+"/repost", moveBody("B", moveDay, rvRow("receipt", "A", "x", "9", "90")))
	busyText(t, "tahrir", a, "500ms içida tugamadi")
	if got := infoText(a.body, "edit"); got != adviceRetryOrUnpost {
		t.Errorf("info.edit %q", got)
	}
	if a.took > otherLimit {
		t.Errorf("%v kutildi", a.took)
	}
	if h := e.get("Move", id); h["posted"] != true || h["note"] != "A" {
		t.Errorf("hujjat özgardi: %v", h)
	}
}

// Kerakli qoldiq boşqa uzoq amalda band: kutiş ham çegaralangan, u tugagaç tahrir ötadi.
func TestEdit_WaitLimit(t *testing.T) {
	eachStore(t, moveReg, func(t *testing.T, e *repostEnv, pg bool) {
		if !pg { // SQLite'da yozuvçi örnini bazaning özi kuttiradi (busy_timeout, 5 soniya)
			e.sqliteWriterBusy()
			return
		}
		id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
		busy := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "5", "50")))
		peer, at, goOn := e.peer(), make(chan struct{}), make(chan struct{})
		peer.srv.editPause = func() { close(at); <-goOn }
		long := peer.timed("POST", "documents/Move/"+busy+"/repost", moveBody("B", moveDay, rvRow("receipt", "A", "x", "6", "60")))
		<-at
		e.srv.editTest.limits = storage.TxLimits{Wait: 400 * time.Millisecond, Hold: 5 * time.Second, Commit: 5 * time.Second, Total: 10 * time.Second}
		path, body := "documents/Move/"+id+"/repost", moveBody("B", moveDay, rvRow("receipt", "A", "x", "9", "90"))
		a := <-e.timed("POST", path, body)
		busyText(t, "kutgan tahrir", a, "400ms davomida boşqa amal işladi")
		if a.took > otherLimit {
			t.Errorf("%v kutildi", a.took)
		}
		close(goOn)
		if b := <-long; b.code != 200 {
			t.Errorf("uzoq amal: %d %v", b.code, b.body)
		}
		e.ok("POST", path, body)
		e.is("qoldiq", rvBal(t, e.srv, "Stock", "A", "x"), "15.000/150.00")
	})
}

// PostgreSQL ikki tomonlama kutişda tahrirni qurbon qildi (40P01): foydalanuvçi buni körmaydi, tahrir boşidan bajariladi.
func TestEdit_DeadlockRestarts(t *testing.T) {
	pgOnly(t)
	var srv *Server
	ts := testServerPostgresReg(t, moveReg(t), nil, func(s *Server) { srv = s })
	e := &repostEnv{t: t, ts: ts, srv: srv}
	id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
	db, _ := storeDB(srv)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("SELECT 1 FROM "+postgres.DocumentTable("Move")+" WHERE id = $1 FOR UPDATE", id); err != nil {
		t.Fatal(err)
	}
	restarts := 0
	srv.editTest.restarted = func() { restarts++ }
	edit := e.timed("POST", "documents/Move/"+id+"/repost", moveBody("B", moveDay, rvRow("receipt", "A", "x", "9", "90")))
	waitBlocked(t, db, 1)              // tahrir kalitlarni oldi va hujjat qatorini kutmoqda; endi biz uning kalitini kutamiz
	time.Sleep(300 * time.Millisecond) // baza aylanani birinçi kutgan tomonda tekşiradi va öşani bekor qiladi
	if _, err := tx.Exec("SELECT pg_advisory_xact_lock(((classid::bigint) << 32) | objid::bigint) FROM pg_locks WHERE locktype = 'advisory' AND granted AND pid <> pg_backend_pid()"); err != nil {
		t.Fatalf("qurbon tahrir emas, biz böldik: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if a := <-edit; a.code != 200 || restarts != 1 {
		t.Errorf("tahrir: %d %v, qaytadan boşlaş %d", a.code, a.body, restarts)
	}
	e.is("qoldiq", rvBal(t, srv, "Stock", "A", "x"), "9.000/90.00")
}

// Har urinişda yangi band kalit çiqsa urinişlar çeksiz davom etmaydi.
func TestEdit_RestartsLimited(t *testing.T) {
	eachStore(t, moveReg, func(t *testing.T, e *repostEnv, pg bool) {
		id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
		restarts := 0
		e.srv.editTest = editTuning{limits: storage.TxLimits{Wait: time.Second, Hold: time.Second, Commit: time.Second, Total: 300 * time.Millisecond},
			fault: func() error { return storage.ErrTxRestart }, restarted: func() { restarts++ }}
		a := <-e.timed("POST", "documents/Move/"+id+"/repost", moveBody("B", moveDay, rvRow("receipt", "A", "x", "9", "90")))
		busyText(t, "tahrir", a, "uzluksiz özgartirmoqda")
		if got := infoText(a.body, "edit"); got != adviceRetryOrUnpost {
			t.Errorf("info.edit %q", got)
		}
		if a.took > 2*time.Second || restarts == 0 {
			t.Errorf("%v, qaytadan boşlaş %d", a.took, restarts)
		}
	})
}

// sqliteWriterBusy - yozuvçi örni taşqi dasturda uzoq band: tahrir ham çeksiz kutmaydi va nima bölganini aytadi.
func (e *repostEnv) sqliteWriterBusy() {
	t := e.t
	id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
	path, body := "documents/Move/"+id+"/repost", moveBody("B", moveDay, rvRow("receipt", "A", "x", "9", "90"))
	db, _ := storeDB(e.srv)
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(t.Context(), "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	a := <-e.timed("POST", path, body)
	if _, err := conn.ExecContext(t.Context(), "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	busyText(t, "kutgan tahrir", a, "boşqa amal bilan band")
	if a.took > 8*time.Second {
		t.Errorf("%v kutildi", a.took)
	}
	e.ok("POST", path, body)
}
