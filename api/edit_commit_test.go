package api

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"modernc.org/sqlite"

	"github.com/Debetuz/irmoqdev/storage"
)

// Tahrir COMMIT'ining javobi yöqoldi (aloqa öşa lahzada uzildi). Uç natija farqlanadi: yozildi - oddiy 200; yozilmadi - 503 va
// info.commit=rolled_back; nomaʼlum - 500 va info.commit=unknown, takror sörov esa tahrirni ikkinçi marta qöllamaydi.

// pgProxy - server bilan PostgreSQL orasidagi tarmoq. lose keyingi COMMIT bilan nima bölişini aytadi.
type pgProxy struct {
	ln     net.Listener
	target string
	dials  atomic.Int32
	mu     sync.Mutex
	lose   string
	fate   string // "", "jim" - baytlar yöqoladi, "uzuq" - ulanişlar darhol yopiladi
	conns  map[*proxyConn]bool
}

type proxyConn struct {
	p          *pgProxy
	app, base  net.Conn
	mute, once atomic.Bool // mute - dasturga heç narsa yetib bormaydi; once - baza javobi kelgaç yopilsin
}

// close - bir tomon yopildi. Tarmoq jim bölsa ikkinçisi buni bilmaydi: ulaniş heal gaça oçiq turadi.
func (c *proxyConn) close() {
	if c.p.now() != "jim" {
		c.app.Close()
		c.base.Close()
	}
}

func newPGProxy(t *testing.T) *pgProxy {
	pgOnly(t)
	u, err := url.Parse(os.Getenv("IRMOQ_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &pgProxy{ln: ln, target: u.Host, conns: map[*proxyConn]bool{}}
	u.Host = ln.Addr().String()
	t.Setenv("IRMOQ_TEST_DATABASE_URL", u.String())
	go func() {
		for {
			app, err := ln.Accept()
			if err != nil {
				return
			}
			p.dials.Add(1)
			base, err := net.Dial("tcp", p.target)
			if err != nil || p.now() == "uzuq" {
				app.Close()
				continue
			}
			c := &proxyConn{p: p, app: app, base: base}
			p.mu.Lock()
			p.conns[c] = true
			p.mu.Unlock()
			go c.up()
			go c.down()
		}
	}()
	t.Cleanup(func() { ln.Close(); p.heal() })
	return p
}

func (p *pgProxy) now() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fate
}

// heal - tarmoq tiklandi: eski ulanişlar yopilgan, yangilari işlaydi.
func (p *pgProxy) heal() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fate = ""
	for c := range p.conns {
		c.app.Close()
		c.base.Close()
	}
	clear(p.conns)
}

// silence - şu ondan boşlab ikkala tomonga heç narsa yetib bormaydi, ulanişlar esa oçiq.
func (p *pgProxy) silence() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fate = "jim"
}

func (c *proxyConn) up() {
	defer c.close()
	buf := make([]byte, 64<<10)
	for {
		n, err := c.app.Read(buf)
		if err != nil {
			return
		}
		if bytes.Contains(buf[:n], []byte("COMMIT\x00")) && c.commit(buf[:n]) {
			return
		}
		if c.p.now() == "jim" {
			continue
		}
		if _, err := c.base.Write(buf[:n]); err != nil {
			return
		}
	}
}

// commit - COMMIT paketi keldi. true - ulaniş şu yerda tugadi.
func (c *proxyConn) commit(packet []byte) bool {
	p := c.p
	p.mu.Lock()
	lose := p.lose
	p.lose = ""
	if strings.HasPrefix(lose, "baza jim") {
		p.fate = "jim"
	} else if strings.HasPrefix(lose, "baza uzuq") {
		p.fate = "uzuq"
	}
	p.mu.Unlock()
	switch lose {
	case "":
		return false
	case "yetib bordi", "baza uzuq":
		c.mute.Store(true)
		c.once.Store(true)
		_, _ = c.base.Write(packet)
	case "keçikdi":
		c.mute.Store(true)
		c.app.Close()
		time.Sleep(300 * time.Millisecond)
		c.once.Store(true)
		_, _ = c.base.Write(packet)
	case "javob yöq", "baza jim":
		c.mute.Store(true)
		_, _ = c.base.Write(packet)
	case "baza jim, yetib bormadi":
		c.mute.Store(true)
	default: // yetib bormadi
		return true
	}
	buf := make([]byte, 1)
	for { // yopilişini kutamiz: down javobni olgaç yoki heal
		if _, err := c.app.Read(buf); err != nil {
			if lose != "keçikdi" {
				return true
			}
			time.Sleep(300 * time.Millisecond) // baza COMMIT'ni bajarib ulgursin
			return true
		}
	}
}

func (c *proxyConn) down() {
	defer c.close()
	buf := make([]byte, 64<<10)
	for {
		n, err := c.base.Read(buf)
		if err != nil {
			return
		}
		if c.once.Load() {
			return
		}
		if c.mute.Load() || c.p.now() == "jim" {
			continue
		}
		if _, err := c.app.Write(buf[:n]); err != nil {
			return
		}
	}
}

func commitInfo(b map[string]any) string { return infoText(b, "commit") }

func infoText(b map[string]any, key string) string {
	info, _ := b["info"].(map[string]any)
	s, _ := info[key].(string)
	return s
}

func TestEdit_CommitReplyLost(t *testing.T) {
	for _, tc := range []struct {
		lose string
		pool int // puldagi ulanişlar; 0 - çeklanmagan
		code int
		info string
		note string // bazadagi haqiqat
	}{
		{"yetib bordi", 0, 200, "", "B"},
		{"yetib bordi", 1, 200, "", "B"},
		{"keçikdi", 0, 200, "", "B"},
		{"javob yöq", 0, 200, "", "B"},
		{"javob yöq", 1, 500, commitUnknown, "B"}, // yagona ulaniş javob kutib turibdi: söraşga yöl yöq
		{"yetib bormadi", 0, 503, commitRolledBack, "A"},
		{"yetib bormadi", 1, 503, commitRolledBack, "A"},
		{"baza jim", 0, 500, commitUnknown, "B"},
		{"baza uzuq", 0, 500, commitUnknown, "B"},
		{"baza jim, yetib bormadi", 0, 500, commitUnknown, "A"},
	} {
		t.Run(fmt.Sprintf("%s, ulanişlar=%d", tc.lose, tc.pool), func(t *testing.T) {
			p := newPGProxy(t)
			var srv *Server
			ts := testServerPostgresReg(t, moveReg(t), nil, func(s *Server) { srv = s })
			e := &repostEnv{t: t, ts: ts, srv: srv}
			id := e.newPosted("Move", moveBody("0", moveDay, rvRow("receipt", "A", "x", "1", "1")))
			path := "documents/Move/" + id + "/repost"
			was := e.version("Move", id)
			e.ok("POST", path, moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
			old := e.version("Move", id)
			step := old - was // bitta tahrir versiyani şunça oşiradi
			db, _ := storeDB(srv)
			if tc.pool > 0 {
				db.SetMaxOpenConns(tc.pool)
			}
			srv.editTest = editTuning{limits: storage.TxLimits{Wait: 20 * time.Second, Hold: 20 * time.Second, Commit: 400 * time.Millisecond, Total: 40 * time.Second}, status: time.Second}

			body := moveBody("B", moveDay, rvRow("receipt", "A", "x", "4", "40"), rvRow("receipt", "A", "x", "3", "30"))
			p.mu.Lock()
			p.lose = tc.lose
			p.mu.Unlock()
			dials := p.dials.Load()
			a := <-e.timed("POST", path, body)
			dials = p.dials.Load() - dials
			if a.code != tc.code || commitInfo(a.body) != tc.info {
				t.Errorf("javob: %d %v", a.code, a.body)
			}
			if a.took > 15*time.Second { // Commit çegarasi işlamasa javob Hold (20 soniya) bilan keladi; yuklangan kompyuterda sörovning özi ham sekin
				t.Errorf("javob %v da keldi", a.took)
			}
			t.Logf("%d %v, holat uçun ulanişlar %d", a.code, a.took, dials)
			if dials > 40 { // holat 1 soniya davomida 100 ms oralab söraladi, tinimsiz aylanma emas
				t.Errorf("holatni söraş uçun %d ta ulaniş", dials)
			}
			p.heal()

			// Yozilmagani aniq bölsa ham, nomaʼlum bölsa ham bazada butun holat: eskisi yoki yangisi.
			check := func(what string, edits int64, note string) {
				t.Helper()
				h, qty := e.get("Move", id), map[string]string{"A": "10.000/100.00", "B": "7.000/70.00"}
				if h["posted"] != true || h["note"] != note {
					t.Errorf("%s: posted=%v note=%v, kutilgan %s", what, h["posted"], h["note"], note)
				}
				if v := e.version("Move", id); v != old+edits*step {
					t.Errorf("%s: versiya %d, kutilgan %d", what, v, old+edits*step)
				}
				e.is(what+", qoldiq", rvBal(t, srv, "Stock", "A", "x"), qty[note])
			}
			for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && db.PingContext(t.Context()) != nil; { // puldagi ölik ulanişlar
				time.Sleep(20 * time.Millisecond)
			}
			done := map[bool]int64{true: 1}[tc.note == "B"]
			check("javobdan keyin", done, tc.note)
			if tc.code == 200 {
				return
			}

			// Mijoz sörovni takrorlaydi: tahrir jami bir marta qöllanadi.
			versioned := moveBody("B", moveDay, rvRow("receipt", "A", "x", "4", "40"), rvRow("receipt", "A", "x", "3", "30"))
			versioned["version"] = old
			if tc.note == "B" {
				for what, again := range map[string]map[string]any{"versiyali takror": versioned, "versiyasiz takror": body} {
					if code, b := e.call("POST", path, again); code != http.StatusConflict || b["code"] != "stale_state" {
						t.Errorf("%s: %d %v", what, code, b)
					}
					check(what, 1, "B")
				}
				e.ok("POST", path, body) // aytilgandan keyingi sörov - ongli
				check("ongli takror", 2, "B")
				return
			}
			e.ok("POST", path, body)
			check("takror", 1, "B")
		})
	}
}

// SQLite: COMMIT dastur içida, lekin diskdagi xato bilan qaytişi mumkin. Tranzaksiya raqami yöq, hujjatning versiyasi aytadi.
func TestEdit_CommitError_SQLite(t *testing.T) {
	for name, tc := range map[string]struct {
		commit func(context.Context, storage.Tx) error
		code   int
		info   string
		note   string
	}{
		"yozilmadi": {func(ctx context.Context, tx storage.Tx) error { _ = tx.Rollback(ctx); return storage.ErrDriver }, 503, commitRolledBack, "A"},
		"nomaʼlum":  {func(ctx context.Context, tx storage.Tx) error { _ = tx.Commit(ctx); return storage.ErrDriver }, 500, commitUnknown, "B"},
	} {
		t.Run(name, func(t *testing.T) {
			var srv *Server
			ts := testServerSQLiteReg(t, moveReg(t), nil, func(s *Server) { srv = s })
			e := &repostEnv{t: t, ts: ts, srv: srv}
			id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
			path, body := "documents/Move/"+id+"/repost", moveBody("B", moveDay, rvRow("receipt", "A", "x", "7", "70"))
			srv.editTest.commit = tc.commit
			code, b := e.call("POST", path, body)
			srv.editTest.commit = nil
			if h := e.get("Move", id); code != tc.code || commitInfo(b) != tc.info || h["posted"] != true || h["note"] != tc.note {
				t.Errorf("%d %v; hujjat posted=%v note=%v", code, b, h["posted"], h["note"])
			}
			want := map[string]int{"A": 200, "B": http.StatusConflict}[tc.note]
			if code, b := e.call("POST", path, body); code != want {
				t.Errorf("takror: %d %v", code, b)
			}
			e.is("qoldiq", rvBal(t, srv, "Stock", "A", "x"), "7.000/70.00")
		})
	}
}

// slowCommit - commit bilan yuborilgan SQLite COMMIT'i release gaça ketadi (sekin disk). started - u boşlandi.
func slowCommit(t *testing.T, db *sql.DB) (commit func(context.Context, storage.Tx) error, started chan struct{}, release func()) {
	t.Helper()
	const n = 4
	db.SetMaxOpenConns(n)
	db.SetMaxIdleConns(n)
	started, gate := make(chan struct{}), make(chan struct{})
	release = sync.OnceFunc(func() { close(gate) })
	var slow atomic.Bool
	hook := func() int32 {
		if slow.CompareAndSwap(true, false) {
			close(started)
			<-gate
		}
		return 0
	}
	commit = func(ctx context.Context, tx storage.Tx) error { slow.Store(true); return tx.Commit(ctx) }
	var all []*sql.Conn
	for range n {
		c, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, c)
		if err := c.Raw(func(dc any) error { dc.(sqlite.HookRegisterer).RegisterCommitHook(hook); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range all {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(release)
	return commit, started, release
}

// SQLite: COMMIT javobi muddatda kelmadi, lekin u hali ketyapti. Bazada eski versiya körinişi "yozilmadi" degani emas:
// tahrir keyin yozilib ketadi. Javob - nomaʼlum, takror sörov tahrirni ikkinçi marta qöllamaydi.
func TestEdit_CommitLate_SQLite(t *testing.T) {
	var srv *Server
	ts := testServerSQLiteReg(t, moveReg(t), nil, func(s *Server) { srv = s })
	e := &repostEnv{t: t, ts: ts, srv: srv}
	id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
	path, body := "documents/Move/"+id+"/repost", moveBody("B", moveDay, rvRow("receipt", "A", "x", "7", "70"))
	srv.editTest = editTuning{limits: storage.TxLimits{Wait: 5 * time.Second, Hold: 4 * time.Second, Commit: 200 * time.Millisecond, Total: 10 * time.Second}, status: time.Second}
	db, _ := storeDB(srv)
	old := e.version("Move", id)
	commit, started, release := slowCommit(t, db)

	srv.editTest.commit = commit
	a := <-e.timed("POST", path, body)
	srv.editTest.commit = nil
	select {
	case <-started:
	default:
		t.Fatalf("COMMIT boşlanmadi: %d %v", a.code, a.body)
	}
	if h := e.get("Move", id); h["note"] != "A" || h["posted"] != true { // COMMIT hali tugamagan
		t.Errorf("COMMIT paytida: posted=%v note=%v", h["posted"], h["note"])
	}
	if a.code != http.StatusInternalServerError || commitInfo(a.body) != commitUnknown {
		t.Errorf("COMMIT ketyapti, javob: %d %v", a.code, a.body)
	}
	if a.took > 3*time.Second {
		t.Errorf("javob %v da keldi", a.took)
	}

	again := e.timed("POST", path, body) // foydalanuvçi eski holatni köradi va takrorlaydi
	time.Sleep(200 * time.Millisecond)
	release()
	if a := <-again; a.code != http.StatusConflict || a.body["code"] != "stale_state" {
		t.Errorf("takror: %d %v", a.code, a.body)
	}
	if h := e.get("Move", id); h["note"] != "B" || h["posted"] != true {
		t.Errorf("COMMIT dan keyin: posted=%v note=%v", h["posted"], h["note"])
	}
	e.is("qoldiq", rvBal(t, srv, "Stock", "A", "x"), "7.000/70.00")
	late := e.version("Move", id)
	srv.editTest = editTuning{}
	body["version"] = late
	e.ok("POST", path, body) // hujjatni qayta oçib, keyin saqladi
	if v := e.version("Move", id); v-late != late-old {
		t.Errorf("versiya %d -> %d -> %d: keçikkan tahrir bir marta qöllanmagan", old, late, v)
	}
}
