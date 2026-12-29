package api

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/document"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Davr yopiliş poygalari: O45 - skript oy jamini öqigandan keyin öşa oyga boşqa hujjat ötdi; O46 - yopilişni bekor qiliş
// taqiqlaş sanasini öqigandan keyin administrator uni surdi.

// closeSumReg - Close skripti jamni query.run bilan öqib, Total registriga yozadi.
func closeSumReg(t *testing.T) *metadata.SchemaRegistry {
	return rvLoad(t, closeSumFiles("SELECT m.amount AS s FROM Register.Money AS m", "{}"))
}

func closeSumFiles(query, args string) fstest.MapFS {
	return fstest.MapFS{
		"documents/close.yaml": rvFile("kind: document\nname: Close\ncloses_period: true\nheader:\n  - {name: key, type: string, length: 10}\npost_info_registers: [Total]\n" +
			"script_inline: |\n  s := decimal(\"0\")\n  for r in query.run(\"" + query + "\", " + args + ") { s += r.s }\n" +
			"  records.Total.add({k: header.key, v: s})\n"),
		"documents/memo.yaml": rvFile("kind: document\nname: Memo\nheader:\n  - {name: sum, type: decimal, precision: 15, scale: 2}\npost_registers: [Money]\n" +
			"script_inline: |\n  movements.Money.add({movement_kind: \"receipt\", k: \"x\", amount: decimal(header.sum)})\n"),
		"registers/money.yaml":             rvFile("kind: register\nname: Money\ntype: balance\ndimensions:\n  - {name: k, type: string, length: 10}\nlock_order: [k]\nresources:\n  - {name: amount, type: decimal, precision: 15, scale: 2}\n"),
		"information_registers/total.yaml": rvFile("kind: information_register\nname: Total\nperiodic: false\nrecorder: true\ndimensions:\n  - {name: k, type: string, length: 10}\nfields:\n  - {name: v, type: decimal, precision: 15, scale: 2}\n"),
	}
}

type hookSQLite struct {
	*sqlite.Engine
	hook func()
}

func (h *hookSQLite) BeginTx(ctx context.Context) (storage.Tx, error) {
	h.hook()
	return h.Engine.BeginTx(ctx)
}

type hookPG struct {
	*postgres.Engine
	hook func()
}

func (h *hookPG) BeginTx(ctx context.Context) (storage.Tx, error) {
	h.hook()
	return h.Engine.BeginTx(ctx)
}

// beforeTx - fn bir marta, birinçi tranzaksiya oçilişidan oldin işlaydi: tranzaksiyadan oldingi öqişlar allaqaçon bölgan.
func (e *repostEnv) beforeTx(fn func()) {
	orig := e.srv.Store
	fired := false
	hook := func() {
		if !fired { // qayta uriniş ham şu ombor bilan boradi
			fired, e.srv.Store = true, orig
			fn()
		}
	}
	switch s := orig.(type) {
	case *sqlite.Engine:
		e.srv.Store = &hookSQLite{s, hook}
	case *postgres.Engine:
		e.srv.Store = &hookPG{s, hook}
	}
}

func memoBody(date, sum string) map[string]any {
	return map[string]any{"header": map[string]any{"date": date, "sum": sum}}
}

func (e *repostEnv) wantTotal(want string) {
	e.t.Helper()
	recs, err := e.srv.Store.Find(context.Background(), storage.Query{Table: postgres.InfoRegisterTable("Total")})
	if err != nil {
		e.t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Fields["v"] != want {
		e.t.Errorf("Total: %v, kutilgan %s", recs, want)
	}
}

// Yangi ötkaziş, bekor qiliş va tahrir - hammasi jamni özgartiradi, yopiliş yangisini yozadi.
func TestClosing_QuerySeesLatePosting(t *testing.T) {
	const jan = "2026-01-10T10:00:00Z"
	unpost := func(e *repostEnv, id string) { e.ok("POST", "documents/Memo/"+id+"/unpost", map[string]any{}) }
	for _, tc := range []struct {
		name string
		act  func(e *repostEnv, first, draft string)
		want string
	}{
		{"ötkaziş", func(e *repostEnv, _, _ string) { e.newPosted("Memo", memoBody(jan, "5")) }, "15.00"},
		{"bekor qiliş", func(e *repostEnv, id, _ string) { unpost(e, id) }, "0.00"},
		{"tahrir", func(e *repostEnv, id, _ string) { e.ok("POST", "documents/Memo/"+id+"/repost", memoBody(jan, "7")) }, "7.00"},
		// Hujjatlar soni ham, versiyalari yiğindisi ham avvalgidek qoladi.
		{"bittasi örniga boşqasi", func(e *repostEnv, id, draft string) {
			unpost(e, id)
			e.ok("POST", "documents/Memo/"+draft+"/post", map[string]any{})
		}, "20.00"},
		// Yopiliş soat 10:00 da, taqiqlaş sanasi esa butun kunniki.
		{"yopilgan kunning keçqurunida", func(e *repostEnv, _, _ string) { e.newPosted("Memo", memoBody("2026-01-31T19:00:00Z", "5")) }, "15.00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eachStore(t, closeSumReg, func(t *testing.T, e *repostEnv, pg bool) {
				first := e.newPosted("Memo", memoBody(jan, "10"))
				draft := e.create("documents/Memo", memoBody(jan, "20"))
				id := e.create("documents/Close", closeBody("2026-01-31T10:00:00Z", "a"))
				e.beforeTx(func() { tc.act(e, first, draft) })
				if c, r := e.call("POST", "documents/Close/"+id+"/post", map[string]any{}); c != 200 {
					t.Fatalf("%d %v", c, r)
				}
				e.wantTotal(tc.want)
			})
		})
	}
}

// Yopuvçi hujjat skripti `period` va `header.date` da kun oxirini köradi: taqiqlaş sanasi butun kunni yopadi, soat 10:00 gaça
// öqilgan jam esa keçqurungi hujjatni taşlab ketardi. Hujjatning özi surilmaydi (AGENTS 70).
func TestClosing_ScriptSeesWholeDay(t *testing.T) {
	const at = "2026-01-31T10:00:00Z"
	for _, bound := range []string{"period", "header.date"} {
		t.Run(bound, func(t *testing.T) {
			eachStore(t, func(t *testing.T) *metadata.SchemaRegistry {
				return rvLoad(t, closeSumFiles("SELECT m.amount AS s FROM Register.Money AS m WHERE m.period <= &To", "{To: "+bound+"}"))
			}, func(t *testing.T, e *repostEnv, pg bool) {
				e.newPosted("Memo", memoBody("2026-01-10T10:00:00Z", "10"))
				e.newPosted("Memo", memoBody("2026-01-31T19:00:00Z", "5"))
				e.newPosted("Memo", memoBody("2026-01-31T23:59:59.5Z", "2"))
				e.newPosted("Memo", memoBody("2026-02-01T00:00:00Z", "100"))
				id := e.newPosted("Close", closeBody(at, "a"))
				e.wantTotal("17.00")
				if d := e.get("Close", id)["date"]; d != at {
					t.Errorf("hujjat sanasi %v", d)
				}
			})
		})
	}
}

// Ketma-ketlik yopilayotgan kunning keçqurunida buzilgan bölsa ham davr yopilmaydi.
func TestClosing_SequenceBrokenLaterThatDay(t *testing.T) {
	ctx := context.Background()
	eachStore(t, closeReg, func(t *testing.T, e *repostEnv, pg bool) {
		id := e.create("documents/Close", closeBody("2026-01-31T10:00:00Z", "a"))
		for _, tc := range []struct {
			from string
			code int
		}{{"2026-01-31T19:00:00Z", 409}, {"2026-02-01T00:00:00Z", 200}} {
			if err := e.srv.Store.(storage.SettingsStore).SetSetting(ctx, storage.SettingSequenceFrom, tc.from); err != nil {
				t.Fatal(err)
			}
			if c, r := e.call("POST", "documents/Close/"+id+"/post", map[string]any{}); c != tc.code || c == 409 && r["code"] != "sequence_broken" {
				t.Errorf("%s: %d %v", tc.from, c, r)
			}
		}
	})
}

// Keyingi oy hujjati yopilişni qayta boşlatmaydi: band bazada yopiliş tugamay qolmasin.
func TestClosing_LaterMonthDoesNotRestart(t *testing.T) {
	eachStore(t, closeSumReg, func(t *testing.T, e *repostEnv, pg bool) {
		id := e.create("documents/Close", closeBody("2026-01-31T10:00:00Z", "a"))
		doc := e.srv.reg().Documents["Close"]
		e.beforeTx(func() { e.newPosted("Memo", memoBody("2026-02-10T10:00:00Z", "5")) })
		res, err := posting.PostDocument(context.Background(), e.srv.reg(), e.srv.Store, posting.Input{Document: doc, DocumentID: id,
			Period: time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC), Header: map[string]any{"key": "a"}})
		if err != nil || res.Attempts != 1 {
			t.Fatalf("%+v %v", res, err)
		}
	})
}

// PostgreSQL: boşqa hujjat yopilişning tranzaksiyasi oçiq, oxirgi tekşiruvi hali yöq paytda ötdi.
func TestClosing_QueryRecheckedUnderLock(t *testing.T) {
	pgOnly(t)
	open := func(t *testing.T) *repostEnv {
		var srv *Server
		ts := testServerPostgresReg(t, closeSumReg(t), nil, func(s *Server) { srv = s })
		return &repostEnv{t: t, ts: ts, srv: srv}
	}
	memo := func(e *repostEnv) { e.newPosted("Memo", memoBody("2026-01-10T10:00:00Z", "5")) }
	t.Run("ötkaziş", func(t *testing.T) {
		e, done := open(t), false
		id := e.create("documents/Close", closeBody("2026-01-31T10:00:00Z", "a"))
		res, err := posting.PostDocument(context.Background(), e.srv.reg(), e.srv.Store, posting.Input{Document: e.srv.reg().Documents["Close"], DocumentID: id,
			Period: time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC), Header: map[string]any{"key": "a"},
			Check: func(context.Context, storage.Tx) error {
				if !done {
					done = true
					memo(e)
				}
				return nil
			}})
		if err != nil || res.Attempts != 2 {
			t.Fatalf("%+v %v", res, err)
		}
		e.wantTotal("5.00")
	})
	t.Run("tahrir", func(t *testing.T) {
		e := open(t)
		id := e.newPosted("Close", closeBody("2026-01-31T10:00:00Z", "a"))
		// Taqiqlaş sanasini administrator oldinga surgan: yopilgan oyga ötkaziş mumkin, tahrir esa uni yana yopadi.
		if err := e.srv.Store.(storage.SettingsStore).SetSetting(context.Background(), storage.SettingLockDate, ""); err != nil {
			t.Fatal(err)
		}
		edit := func() (int, map[string]any) {
			return e.call("POST", "documents/Close/"+id+"/repost", closeBody("2026-01-31T10:00:00Z", "b"))
		}
		steps, at, restarts := 0, 0, 0
		e.srv.editTest.restarted = func() { restarts++ }
		e.srv.editTest.fault = func() error {
			if steps++; steps == at {
				memo(e)
			}
			return nil
		}
		if c, r := edit(); c != 200 {
			t.Fatalf("%d %v", c, r)
		}
		if err := e.srv.Store.(storage.SettingsStore).SetSetting(context.Background(), storage.SettingLockDate, ""); err != nil {
			t.Fatal(err)
		}
		at, steps = steps, 0 // oxirgi amaldan keyin, Commit hali yöq
		if c, r := edit(); c != 200 || restarts != 1 {
			t.Fatalf("%d %v, qaytadan boşlaş %d", c, r, restarts)
		}
		e.wantTotal("5.00")
	})
}

// O46: administrator qöygan sana saqlanadi.
func TestUnpostClosing_LockDateMovedMeanwhile(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, moved, lock string
		locked            bool // bekor qiliş rad etiladi
	}{
		{"keyinga", "2026-03-31", "2026-03-31", true},
		{"olib taşlandi", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eachStore(t, closeReg, func(t *testing.T, e *repostEnv, pg bool) {
				e.newPosted("Close", closeBody("2026-01-31T10:00:00Z", "a"))
				move := func() {
					if err := e.srv.Store.(storage.SettingsStore).SetSetting(ctx, storage.SettingLockDate, tc.moved); err != nil {
						t.Error(err)
					}
				}
				check := func(id string, err error) {
					t.Helper()
					if tc.locked != errors.Is(err, storage.ErrPeriodLocked) || (!tc.locked && err != nil) {
						t.Errorf("bekor qiliş: %v", err)
					}
					if d := e.lockDate(); d != tc.lock {
						t.Errorf("taqiqlaş sanasi %q, kutilgan %q", d, tc.lock)
					}
					if h := e.get("Close", id); h["posted"] != tc.locked {
						t.Errorf("hujjat: %v", h)
					}
				}
				id := e.newPosted("Close", closeBody("2026-02-28T10:00:00Z", "b"))
				doc := e.srv.reg().Documents["Close"]
				e.beforeTx(move)
				check(id, document.Unpost(ctx, e.srv.Store, doc, id))
				if !pg || tc.locked {
					return
				}
				// Tranzaksiya oçiq, sozlamalar qulfi hali olinmagan.
				id = e.newPosted("Close", closeBody("2026-02-28T10:00:00Z", "c"))
				done := false
				check(id, document.Unpost(document.WithUnpostTx(ctx, func(context.Context, storage.Tx) error {
					if !done {
						done = true
						move()
					}
					return nil
				}), e.srv.Store, doc, id))
			})
		})
	}
}
