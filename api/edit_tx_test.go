package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Ötkazilgan hujjat tahriri bitta tranzaksiyada (0.63, doc_edit.go): boşqalar faqat eski yoki yangi ötkazilgan holatni köradi,
// har qanday uzilişdan keyin baza avvalgidek. Move hujjati qatorlari harakatlarni sözma-söz yozadi (rvMoveFS).

func moveReg(t *testing.T) *metadata.SchemaRegistry {
	return rvLoad(t, rvMoveFS(", non_negative: true"))
}

func moveBody(note, date string, rows ...map[string]any) map[string]any {
	b := rvBody(date, rows...)
	b["header"].(map[string]any)["note"] = note
	return b
}

func (e *repostEnv) newPosted(name string, body map[string]any) string {
	e.t.Helper()
	id := e.create("documents/"+name, body)
	e.ok("POST", "documents/"+name+"/"+id+"/post", map[string]any{})
	return id
}

// dumpDB - bazaning HAMMA jadvali (tizim jadvallari ham), qatorlar tartiblangan. Böş jadval yozilmaydi: xizmat jadvallari
// birinçi kerak bölganda, tranzaksiyadan oldin yaratiladi.
func dumpDB(t testing.TB, srv *Server) string {
	t.Helper()
	db, pg := storeDB(srv)
	q := "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name"
	if pg {
		q = "SELECT table_name FROM information_schema.tables WHERE table_schema='public' ORDER BY table_name"
	}
	read := func(q string) (cols []string, lines []string) {
		rows, err := db.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		cols, _ = rows.Columns()
		for rows.Next() {
			vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			for i, v := range vals {
				if x, ok := v.([]byte); ok {
					vals[i] = string(x)
				}
			}
			lines = append(lines, fmt.Sprintf("%v", vals))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		slices.Sort(lines)
		return cols, lines
	}
	var b strings.Builder
	_, tables := read(q)
	for _, tb := range tables {
		tb = strings.Trim(tb, "[]")
		cols, lines := read("SELECT * FROM " + tb)
		if len(lines) > 0 {
			fmt.Fprintf(&b, "## %s %v\n%s\n", tb, cols, strings.Join(lines, "\n"))
		}
	}
	return b.String()
}

// diffLines - faqat bittasida bor qatorlar.
func diffLines(a, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	var out []string
	for _, l := range x {
		if !slices.Contains(y, l) {
			out = append(out, "- "+l)
		}
	}
	for _, l := range y {
		if !slices.Contains(x, l) {
			out = append(out, "+ "+l)
		}
	}
	return strings.Join(out, "\n")
}

const moveDay = "2026-03-01T10:00:00Z"

// moveReaders - kartoçka, röyxat, qoldiqlar va harakatlar: böş natija - holat butun. A: 1 qator, 10 dona; B: 2 qator, 7 dona;
// ikkinçi hujjat 6 dona çiqaradi.
func moveReaders(e *repostEnv, id string) map[string]func() string {
	get := func(path string) (int, any) { return rvTry(e.ts.URL + "/api/v1/" + path) }
	return map[string]func() string{
		"kartoçka": func() string {
			c, v := get("documents/Move/" + id)
			m, _ := v.(map[string]any)
			if c != 200 {
				return fmt.Sprintf("%d %v", c, v)
			}
			h, rows := m["header"].(map[string]any), m["sections"].(map[string]any)["rows"].([]any)
			if h["posted"] != true || !(h["note"] == "A" && len(rows) == 1 || h["note"] == "B" && len(rows) == 2) {
				return fmt.Sprintf("posted=%v note=%v qatorlar=%d", h["posted"], h["note"], len(rows))
			}
			return ""
		},
		"röyxat": func() string {
			c, v := get("documents/Move")
			list, _ := v.([]any)
			if c != 200 || len(list) != 2 {
				return fmt.Sprintf("%d %v", c, v)
			}
			for _, x := range list {
				if h := x.(map[string]any); h["posted"] != true {
					return fmt.Sprintf("posted=%v note=%v", h["posted"], h["note"])
				}
			}
			return ""
		},
		"qoldiq": func() string { // jamlanmali va jamlanmasiz registr
			for _, r := range []string{"Stock", "Plain"} {
				c, v := get("registers/" + r + "/balances")
				if s := fmt.Sprint(v); c != 200 || !strings.Contains(s, "qty:4.000") && !strings.Contains(s, "qty:1.000") {
					return fmt.Sprintf("%s: %d %s", r, c, s)
				}
			}
			return ""
		},
		"harakatlar": func() string {
			recs, err := e.srv.Store.Find(context.Background(), storage.Query{Table: postgres.RegisterTable("Stock"), Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
			if err != nil || len(recs) == 0 {
				return fmt.Sprintf("%d %v", len(recs), err)
			}
			return ""
		},
	}
}

func TestEdit_ReadersSeeWholeState(t *testing.T) {
	eachStore(t, moveReg, func(t *testing.T, e *repostEnv, pg bool) {
		a := moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100"))
		b := moveBody("B", moveDay, rvRow("receipt", "A", "x", "4", "40"), rvRow("receipt", "A", "x", "3", "30"))
		id := e.newPosted("Move", a)
		e.newPosted("Move", moveBody("s", "2026-03-02T10:00:00Z", rvRow("expense", "A", "x", "6", "60")))
		readers, path := moveReaders(e, id), "documents/Move/"+id+"/repost"

		// Töxtaş nuqtalarida: harakatlar öçirilgan, yangi mazmun yozilgan - tranzaksiya oçiq.
		stops := 0
		check := func() {
			stops++
			for name, read := range readers {
				if s := read(); s != "" {
					t.Errorf("tahrir ortasida %s: %s", name, s)
				}
			}
			if n := e.get("Move", id)["note"]; n != "A" {
				t.Errorf("hali yozilmagan mazmun körindi: %v", n)
			}
		}
		e.srv.editPause, e.srv.editWritten = check, check
		e.ok("POST", path, b)
		e.srv.editPause, e.srv.editWritten = nil, nil
		if stops != 2 {
			t.Fatalf("töxtaş nuqtalari: %d", stops)
		}

		// Tasodifiy paytlarda.
		stop, wg := make(chan struct{}), sync.WaitGroup{}
		var reads atomic.Int64
		for name, read := range readers {
			for range 2 {
				wg.Go(func() {
					for {
						select {
						case <-stop:
							return
						default:
						}
						reads.Add(1)
						if s := read(); s != "" {
							t.Errorf("%s: %s", name, s)
							return
						}
					}
				})
			}
		}
		edits := 0
		for until := time.Now().Add(1500 * time.Millisecond); time.Now().Before(until); edits++ {
			if code, r := e.call("POST", path, []map[string]any{a, b}[edits%2]); code != 200 {
				t.Errorf("tahrir: %d %v", code, r)
				break
			}
		}
		close(stop)
		wg.Wait()
		t.Logf("%d tahrir, %d öqiş", edits, reads.Load())
	})
}

// Har bir amaldan keyin xato: hamma jadval avvalgidek. Kelişuvli, belgi (ketma-ketlik) va jamlanmalar bilan.
func TestEdit_FaultAtEveryStep(t *testing.T) {
	eachStore(t, func(t *testing.T) *metadata.SchemaRegistry {
		m := rvMoveFS(", non_negative: true")
		reg := string(m["registers/stock.yaml"].Data)
		m["registers/stock.yaml"] = rvFile(strings.Replace(reg, "type: balance\n", "type: balance\nsequence: true\n", 1))
		m["documents/move.yaml"] = rvFile(string(m["documents/move.yaml"].Data) + "approval:\n  steps:\n    - {name: head, role: Manager}\n")
		m["roles/manager.yaml"] = rvFile("kind: role\nname: Manager\npermissions:\n  documents: {\"*\": [read]}\n")
		return rvLoad(t, m)
	}, func(t *testing.T, e *repostEnv, pg bool) {
		id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
		e.newPosted("Move", moveBody("s", "2026-03-02T10:00:00Z", rvRow("expense", "A", "x", "6", "60")))
		path := "documents/Move/" + id + "/repost"
		// Kelişuv amalda, lekin izi yöq (0.61 dan qolgan): approvalBeforeWrite uni tranzaksiyadan oldin yozadi.
		if err := e.srv.saveApproval(t.Context(), "Move", id, &approvalState{Status: "approved"}); err != nil {
			t.Fatal(err)
		}
		next := moveBody("B", "2026-02-27T10:00:00Z", rvRow("receipt", "A", "x", "9", "90"), rvRow("receipt", "B", "y", "1", "1"))
		attempt := func(k int) (code int, body map[string]any) {
			n := 0
			e.srv.editTest.fault = func() error {
				if n++; n == k {
					return fmt.Errorf("%w: sinov", storage.ErrDriver)
				}
				return nil
			}
			defer func() { e.srv.editTest.fault = nil }()
			return e.call("POST", path, next)
		}
		if code, r := attempt(1); code < 500 { // iz yozildi; şundan keyin baza ömuman özgarmasligi kerak
			t.Fatalf("birinçi amalda: %d %v", code, r)
		}
		st, err := e.srv.loadApproval(t.Context(), "Move", id)
		if err != nil || st.Status != "approved" || st.Print == "" {
			t.Errorf("rad etilgan tahrirdan keyin kelişuv: %+v %v", st, err)
		}
		before, steps := dumpDB(t, e.srv), 0
		for k := 1; ; k++ {
			code, r := attempt(k)
			if code == 200 {
				break
			}
			steps++
			if after := dumpDB(t, e.srv); after != before {
				t.Fatalf("%d-amalda uzilgaç baza özgardi (%d %v)\n%s", k, code, r, diffLines(before, after))
			}
			if k > 300 {
				t.Fatal("tugamadi")
			}
		}
		if steps < 15 {
			t.Errorf("faqat %d amal uzildi", steps)
		}
		if h := e.get("Move", id); h["posted"] != true || h["note"] != "B" {
			t.Errorf("oxirgi tahrir: %v", h)
		}
		if st, err := e.srv.loadApproval(t.Context(), "Move", id); err != nil || st.Status == "approved" {
			t.Errorf("mazmun özgardi, kelişuv esa amalda: %+v %v", st, err)
		}
		t.Logf("%d ta amalning har birida uzildi", steps)
	})
}

// Dastur öldirildi (os.Exit, alohida jarayon): baza avvalgidek, qulf qolmagan, tiklaş kerak emas.
func TestEdit_ProcessKilled(t *testing.T) {
	if os.Getenv("IRMOQ_EDIT_CHILD") != "" {
		editChild(t)
		return
	}
	eachStore(t, moveReg, func(t *testing.T, e *repostEnv, pg bool) {
		id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
		e.newPosted("Move", moveBody("s", "2026-03-02T10:00:00Z", rvRow("expense", "A", "x", "6", "60")))
		db, _ := storeDB(e.srv)
		dsn := os.Getenv("IRMOQ_TEST_DATABASE_URL")
		if !pg {
			var seq int
			var name string
			if err := db.QueryRow("PRAGMA database_list").Scan(&seq, &name, &dsn); err != nil {
				t.Fatal(err)
			}
		}
		e.ok("GET", "repost", nil) // tizim jadvallari oldindan yaratilsin
		if o, ok := e.srv.Store.(storage.UnpostLogStore); ok {
			if _, err := o.ListUnpostLog(t.Context(), storage.UnpostLogQuery{}); err != nil {
				t.Fatal(err)
			}
		}
		before := dumpDB(t, e.srv)
		for _, step := range []string{"bekor qilingaç", "yozilgaç", "commit oldidan"} {
			cmd := exec.Command(os.Args[0], "-test.run", "^TestEdit_ProcessKilled$", "-test.v")
			cmd.Env = append(os.Environ(), "IRMOQ_EDIT_CHILD="+step, "IRMOQ_EDIT_DSN="+dsn, "IRMOQ_EDIT_ID="+id, fmt.Sprintf("IRMOQ_EDIT_PG=%v", pg))
			out, err := cmd.CombinedOutput()
			if x := (*exec.ExitError)(nil); !errors.As(err, &x) || x.ExitCode() != 77 {
				t.Fatalf("%s: jarayon şu qadamda ölmadi: %v\n%s", step, err, out)
			}
			if after := dumpDB(t, e.srv); after != before {
				t.Fatalf("%s: baza özgardi\n%s", step, diffLines(before, after))
			}
			// Qulf qolmagan: keyingi amal darhol javob oladi (rad - qoldiq manfiy bölardi).
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			if c, r := callCtx(ctx, "POST", e.ts.URL+"/api/v1/documents/Move/"+id+"/unpost", nil); c != http.StatusUnprocessableEntity {
				t.Errorf("%s: %d %v", step, c, r)
			}
			cancel()
		}
		e.restart()
		e.ok("POST", "documents/Move/"+id+"/repost", moveBody("B", moveDay, rvRow("receipt", "A", "x", "9", "90")))
	})
}

func editChild(t *testing.T) {
	reg := moveReg(t)
	var eng storage.Engine
	if os.Getenv("IRMOQ_EDIT_PG") == "true" {
		db, err := sql.Open("postgres", os.Getenv("IRMOQ_EDIT_DSN"))
		if err != nil {
			t.Fatal(err)
		}
		pe := postgres.NewEngine(db)
		pe.ConfigureTotals(reg)
		eng = pe
	} else {
		se, err := sqlite.Open(os.Getenv("IRMOQ_EDIT_DSN"))
		if err != nil {
			t.Fatal(err)
		}
		if err := se.ConfigureTotals(reg); err != nil {
			t.Fatal(err)
		}
		eng = se
	}
	srv := NewServer(reg, eng)
	die := func() { os.Exit(77) }
	switch os.Getenv("IRMOQ_EDIT_CHILD") {
	case "bekor qilingaç":
		srv.editPause = die
	case "yozilgaç":
		srv.editWritten = die
	default:
		srv.editTest.commit = func(context.Context, storage.Tx) error { die(); return nil }
	}
	ts := httptest.NewServer(srv.Routes())
	e := &repostEnv{t: t, ts: ts, srv: srv}
	c, r := e.call("POST", "documents/Move/"+os.Getenv("IRMOQ_EDIT_ID")+"/repost", moveBody("B", "2026-02-27T10:00:00Z", rvRow("receipt", "A", "x", "9", "90")))
	t.Fatalf("ölmadi: %d %v", c, r)
}

// Puldagi ulaniş bitta: tahrir oçiq tranzaksiya içida ikkinçi ulaniş söramaydi (aks holda özini kutardi).
func TestEdit_PoolOfOne(t *testing.T) {
	eachStore(t, moveReg, func(t *testing.T, e *repostEnv, pg bool) {
		id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
		e.newPosted("Move", moveBody("s", "2026-03-02T10:00:00Z", rvRow("expense", "A", "x", "6", "60")))
		db, _ := storeDB(e.srv)
		db.SetMaxOpenConns(1)
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		if c, r := callCtx(ctx, "POST", e.ts.URL+"/api/v1/documents/Move/"+id+"/repost", moveBody("B", "2026-02-27T10:00:00Z", rvRow("receipt", "A", "x", "9", "90"))); c != 200 {
			t.Errorf("%d %v", c, r)
		}
	})
}

// Skriptning query.run sörovi ham tahrir tranzaksiyasidan öqiydi: öz eski harakatini va öz "ötkazilgan" belgisini körmaydi.
func TestEdit_QuerySeesOwnTx(t *testing.T) {
	fs := rvMoveFS("")
	fs["documents/cap.yaml"] = rvFile(`kind: document
name: Cap
header:
  - {name: wh, type: string, length: 10}
  - {name: item, type: string, length: 10}
  - {name: qty, type: decimal, precision: 18, scale: 3}
post_registers: [Stock]
script_inline: |
  inside := decimal("0")
  r := query.run("SELECT SUM(s.qty_balance) AS q FROM Register.Stock.Balance(NULL) AS s WHERE s.wh = &W", {W: header.wh})
  if len(r) > 0 && !is_undefined(r[0].q) { inside = decimal(r[0].q) }
  b := balances.Stock.get({wh: header.wh, item: header.item}).qty
  if b != inside { reject("sörov va balances farqli: " + string(inside) + " / " + string(b)) }
  if inside + decimal(header.qty) > decimal("100") { reject("siğmaydi: " + string(inside) + " + " + string(header.qty)) }
  p := query.run("SELECT COUNT(*) AS n FROM Document.Cap AS d WHERE d.posted = TRUE", {})
  if p[0].n != 0 { reject("öz posted holatini kördi") }
  z := query.run("SELECT d.qty AS q FROM Document.Cap AS d WHERE d.id = &I", {I: document_id})
  if len(z) != 1 || decimal(z[0].q) != decimal(header.qty) { reject("öz yangi mazmunini körmadi") }
  movements.Stock.add({movement_kind: "receipt", wh: header.wh, item: header.item, qty: header.qty, amount: "0"})
`)
	eachStore(t, func(t *testing.T) *metadata.SchemaRegistry { return rvLoad(t, fs) }, func(t *testing.T, e *repostEnv, pg bool) {
		h := func(q string) map[string]any {
			return map[string]any{"header": map[string]any{"date": moveDay, "wh": "K", "item": "x", "qty": q}}
		}
		id := e.newPosted("Cap", h("60"))
		if c, r := e.call("POST", "documents/Cap/"+id+"/repost", h("90")); c != 200 {
			t.Errorf("60 -> 90: %d %v", c, r)
		}
		if c, r := e.call("POST", "documents/Cap/"+id+"/repost", h("101")); c == 200 || !strings.Contains(fmt.Sprint(r), "siğmaydi: 0 + 101") {
			t.Errorf("90 -> 101: %d %v", c, r)
		}
		e.is("qoldiq", rvBal(t, e.srv, "Stock", "K", "x"), "90.000/0.00")
	})
}

// Taqiqlaş sanasi tahrir ketayotganda qöyildi: tahrir qaytadan boşlanadi, uni köradi va rad etiladi.
func TestEdit_LockDateMeanwhile(t *testing.T) {
	pgOnly(t) // SQLite'da yozuvçi bitta: sana tahrir tugagaç yoziladi
	var srv *Server
	ts := testServerPostgresReg(t, moveReg(t), nil, func(s *Server) { srv = s })
	e := &repostEnv{t: t, ts: ts, srv: srv}
	id := e.newPosted("Move", moveBody("A", moveDay, rvRow("receipt", "A", "x", "10", "100")))
	restarts := 0
	srv.editTest.restarted = func() { restarts++ }
	srv.editWritten = sync.OnceFunc(func() {
		if err := srv.Store.(storage.SettingsStore).SetSetting(context.Background(), storage.SettingLockDate, "2026-03-01"); err != nil {
			t.Error(err)
		}
	})
	c, r := e.call("POST", "documents/Move/"+id+"/repost", moveBody("B", "2026-03-05T10:00:00Z", rvRow("receipt", "A", "x", "9", "90")))
	if c == 200 || r["code"] != "period_locked" || restarts != 1 {
		t.Errorf("%d %v, qaytadan boşlaş %d", c, r, restarts)
	}
	if h := e.get("Move", id); h["note"] != "A" || h["posted"] != true {
		t.Errorf("%v", h)
	}
}

// Köp tahrir, ötkaziş va bekor qiliş bir vaqtda, kalitlar har safar boşqa: deadlock yöq, jamlanma harakatlarga teng.
func TestEdit_Concurrent(t *testing.T) {
	eachStore(t, moveReg, func(t *testing.T, e *repostEnv, pg bool) {
		db, _ := storeDB(e.srv)
		var ids []string
		for i := range 16 {
			ids = append(ids, e.newPosted("Move", moveBody("n", fmt.Sprintf("2026-03-%02dT10:00:00Z", i+1), rvRow("receipt", "W0", fmt.Sprintf("i%d", i%4), "100", "100"))))
		}
		deadlocks := func() (n int64) {
			if pg {
				_ = db.QueryRow("SELECT deadlocks FROM pg_stat_database WHERE datname = current_database()").Scan(&n)
			}
			return n
		}
		var restarts, slowest atomic.Int64
		e.srv.editTest.restarted = func() { restarts.Add(1) }
		was, codes, mu, wg := deadlocks(), map[string]int{}, sync.Mutex{}, sync.WaitGroup{}
		until := time.Now().Add(3 * time.Second)
		for w := range 8 {
			wg.Go(func() {
				rnd := rand.New(rand.NewSource(int64(w + 1)))
				for time.Now().Before(until) {
					id := ids[rnd.Intn(len(ids))]
					var rows []map[string]any
					for range 1 + rnd.Intn(4) {
						q := fmt.Sprint(1 + rnd.Intn(50))
						rows = append(rows, rvRow("receipt", fmt.Sprintf("W%d", rnd.Intn(5)), fmt.Sprintf("i%d", rnd.Intn(6)), q, q))
					}
					op, body := "repost", any(moveBody("n", fmt.Sprintf("2026-03-%02dT10:00:00Z", 1+rnd.Intn(28)), rows...))
					switch rnd.Intn(6) {
					case 0:
						op, body = "unpost", nil
					case 1:
						op, body = "post", map[string]any{}
					}
					at := time.Now()
					code, r := callCtx(context.Background(), "POST", e.ts.URL+"/api/v1/documents/Move/"+id+"/"+op, body)
					slowest.Store(max(slowest.Load(), time.Since(at).Milliseconds()))
					mu.Lock()
					codes[fmt.Sprintf("%s %d %v", op, code, r["code"])]++
					mu.Unlock()
					if code >= 500 || code < 0 {
						t.Errorf("%s: %d %v", op, code, r)
						return
					}
				}
			})
		}
		wg.Wait()
		t.Logf("%v; qaytadan boşlaş %d, eng uzoq javob %d ms", codes, restarts.Load(), slowest.Load())
		if n := deadlocks() - was; n != 0 {
			t.Errorf("deadlock: %d", n)
		}
		if bad, err := e.srv.Store.(rvChecker).CheckTotals(t.Context()); err != nil || len(bad) > 0 {
			t.Errorf("jamlanma: %v %v", bad, err)
		}
		for _, id := range ids {
			full := e.ok("GET", "documents/Move/"+id, nil)
			h, rows, want := full["header"].(map[string]any), full["sections"].(map[string]any)["rows"].([]any), 0
			if h["posted"] == true {
				want = len(rows)
			}
			recs, err := e.srv.Store.Find(t.Context(), storage.Query{Table: postgres.RegisterTable("Plain"), Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
			if err != nil || len(recs) != want {
				t.Errorf("%s posted=%v: harakat %d, kutilgan %d (%v)", id, h["posted"], len(recs), want, err)
			}
		}
	})
}

// Taşqi tizimga xabar (outbox): rad etilgan tahrir navbatdagi xabarga tegmaydi, qabul qilingani uni bitta yangisi bilan almaştiradi.
func TestEdit_Outbox(t *testing.T) {
	eachStore(t, outboxSchema, func(t *testing.T, e *repostEnv, pg bool) {
		body := func(title, amount string) map[string]any {
			return map[string]any{"header": map[string]any{"title": title, "amount": amount, "date": "2026-12-07T10:00:00Z"}}
		}
		list := func() (out []string) {
			_, v := rvTry(e.ts.URL + "/api/v1/outbox")
			for _, x := range v.([]any) {
				x := x.(map[string]any)
				out = append(out, fmt.Sprint(x["id"], " ", x["status"]))
			}
			slices.Sort(out)
			return out
		}
		id := e.newPosted("Invoice", body("A", "10"))
		first := list()
		if code, b := e.call("POST", "documents/Invoice/"+id+"/repost", body("fail", "11")); code != http.StatusUnprocessableEntity {
			t.Errorf("rad kutilgan: %d %v", code, b)
		}
		if got := list(); len(first) != 1 || !slices.Equal(got, first) {
			t.Errorf("rad etilgandan keyin %v, oldin %v", got, first)
		}
		e.ok("POST", "documents/Invoice/"+id+"/repost", body("B", "12"))
		pending := 0
		for _, l := range list() {
			if strings.HasSuffix(l, " pending") {
				pending++
				if strings.HasPrefix(first[0], strings.Fields(l)[0]) {
					t.Errorf("eski xabar navbatda qoldi: %s", l)
				}
			}
		}
		if pending != 1 {
			t.Errorf("tahrirdan keyin navbat: %v", list())
		}
	})
}
