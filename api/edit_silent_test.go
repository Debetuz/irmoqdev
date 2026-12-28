package api

import (
	"database/sql"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Tahrir ortasida tarmoq jim qoldi (O34): ulaniş oçiq, lekin heç narsa yetib bormaydi. Tahrir muddatida javob beradi va puldagi
// ulanişni boşatadi, baza esa bizdan xabar kutmay tranzaksiyani özi bekor qiladi - boşqalar uning qulflarini kutib qolmaydi.
func TestEdit_NetworkSilent(t *testing.T) {
	pgOnly(t)
	direct := os.Getenv("IRMOQ_TEST_DATABASE_URL")
	p := newPGProxy(t)
	var srv *Server
	ts := testServerPostgresReg(t, moveReg(t), nil, func(s *Server) { srv = s })
	e := &repostEnv{t: t, ts: ts, srv: srv}
	db, _ := storeDB(srv)
	db.SetMaxOpenConns(1)
	base, err := sql.Open("postgres", direct)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	openTx := func() (n int) {
		if err := base.QueryRow("SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND xact_start IS NOT NULL").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	within := func(what string, d time.Duration, ok func() bool) {
		t.Helper()
		for from := time.Now(); !ok(); time.Sleep(20 * time.Millisecond) {
			if time.Since(from) > d {
				t.Errorf("%s: %v da ham yöq", what, d)
				return
			}
		}
	}

	id := e.newPosted("Move", moveBody("0", moveDay, rvRow("receipt", "A", "x", "1", "1")))
	path := "documents/Move/" + id + "/repost"
	ops, at := 0, 0
	srv.editTest = editTuning{limits: storage.TxLimits{Wait: 500 * time.Millisecond, Hold: 500 * time.Millisecond, Commit: 500 * time.Millisecond, Total: 5 * time.Second},
		fault: func() error {
			if ops++; ops == at {
				p.silence()
			}
			return nil
		}}
	e.ok("POST", path, moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
	total := ops
	for _, at = range []int{1, total / 2, total} {
		ops = 0
		edit := e.timed("POST", path, moveBody("B", moveDay, rvRow("receipt", "A", "x", "7", "70")))
		within("tarmoq jim", 5*time.Second, func() bool { return p.now() == "jim" })
		within("bazada tranzaksiya yopildi", 3*time.Second, func() bool { return openTx() == 0 })
		select {
		case a := <-edit:
			busyText(t, "tahrir", a, "")
			t.Logf("%d/%d-amal: javob %v", at, total, a.took)
		case <-time.After(5 * time.Second):
			t.Errorf("%d/%d-amal: javob yöq", at, total)
		}
		within("puldagi ulaniş boşadi", time.Second, func() bool { return db.Stats().InUse == 0 })
		p.heal()
		if h := e.get("Move", id); h["posted"] != true || h["note"] != "A" {
			t.Errorf("hujjat özgardi: %v", h)
		}
		e.is("qoldiq", rvBal(t, srv, "Stock", "A", "x"), "10.000/100.00")
	}
	at = 0
	if c, b := e.call("POST", path, moveBody("B", moveDay, rvRow("receipt", "A", "x", "7", "70"))); c != http.StatusOK {
		t.Errorf("tarmoq tiklangaç: %d %v", c, b)
	}
}
