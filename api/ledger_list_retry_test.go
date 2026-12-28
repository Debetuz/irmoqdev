package api

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// `ledger_balances.<L>.list` natijasi qulf ostida qayta tekşiriladi (O36). Avval faqat hisobning jami debeti va krediti
// solişturilardi: skript öqigandan keyin boşqa hujjat tahrirlanib, tovari yoki sanasi almaşsa, jami özgarmasdi va yopiş eski
// tovarga yozilardi.

const listCloseYAML = `kind: document
name: Close
header:
  - {name: acc, type: string, length: 10}
  - {name: mode, type: string, length: 10, optional: true}
post_ledgers: [J]
script_inline: |
  L := ledger_balances.J
  if header.mode == "early" { L.list({account: header.acc, as_of: "2026-01-10T00:00:00Z"}) }
  if header.mode == "get" { L.get({account: header.acc}) }
  q := {account: header.acc}
  if header.mode != "now" { q.as_of = period }
  zero := decimal("0")
  if header.mode == "twice" { L.list(q) }
  for b in L.list(q) {
      if b.amount.is_zero() { continue }
      if b.amount > zero {
          entries.J.add({debit: "a3", credit: header.acc, subconto_ct: b.subconto, amount: b.amount})
      } else {
          entries.J.add({debit: header.acc, subconto_dt: b.subconto, credit: "a3", amount: b.amount.neg()})
      }
  }
`

// listHook - ListLedgerTurnover'dan keyin (hali qulf yöq) between'ni bajaradi; tranzaksiya içidagi öqiş - inTx.
type listHook struct {
	storage.Engine
	listHookStore
	between, inTx func()
	reads, checks atomic.Int32
}

// listHookStore, listHookTx - ombor va tranzaksiyaning server söraydigan qöşimça imkoniyatlari qobiqda ham bor.
type listHookStore interface {
	storage.SettingsStore
	storage.SettingsLister
	storage.TxLimiter
	rvChecker
}

type listHookTx struct {
	*lostTx
	storage.TxLocker
	storage.TxPreparer
	h *listHook
}

func (t *listHookTx) HoldsWriter() bool {
	o, ok := t.lostTx.Tx.(interface{ HoldsWriter() bool })
	return ok && o.HoldsWriter()
}

func (h *listHook) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	rows, err := h.Engine.ListLedgerTurnover(ctx, q)
	h.reads.Add(1)
	if fn := h.between; fn != nil {
		fn()
	}
	return rows, err
}

func (h *listHook) BeginTx(ctx context.Context) (storage.Tx, error) {
	tx, err := (&lostStore{Engine: h.Engine}).BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	l := tx.(*lostTx)
	return &listHookTx{lostTx: l, TxLocker: l.Tx.(storage.TxLocker), TxPreparer: l.Tx.(storage.TxPreparer), h: h}, nil
}

func (t *listHookTx) ListLedgerTurnover(ctx context.Context, q storage.LedgerTurnoverQuery) ([]storage.LedgerTurnoverRow, error) {
	rows, err := t.lostTx.ListLedgerTurnover(ctx, q)
	t.h.checks.Add(1)
	if fn := t.h.inTx; fn != nil {
		fn()
	}
	return rows, err
}

type listEnv struct {
	*rvLEnv
	h *listHook
}

func eachList(t *testing.T, run func(t *testing.T, e *listEnv, pg bool)) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			h := &listHook{}
			e := &listEnv{h: h, rvLEnv: rvLedgerEnvFS(t, b, func(s *Server) { h.Engine, h.listHookStore = s.Store, s.Store.(listHookStore); s.Store = h }, map[string]string{"documents/close.yaml": listCloseYAML})}
			run(t, e, b.name == "postgres")
		})
	}
}

func (e *listEnv) op(date string, rows ...map[string]any) string {
	e.t.Helper()
	return e.newPosted("Op", rvBody(date, rows...))
}

func (e *listEnv) editOp(id, date string, rows ...map[string]any) {
	e.t.Helper()
	e.ok("POST", "documents/Op/"+id+"/repost", rvBody(date, rows...))
}

func (e *listEnv) in(item int, amount string) map[string]any {
	return e.row("a1", "a4", item, 0, amount)
}
func (e *listEnv) out(item int, amount string) map[string]any {
	return e.row("a4", "a1", item, 0, amount)
}

func (e *listEnv) newClose(acc, mode, date string) string {
	return e.create("documents/Close", map[string]any{"header": map[string]any{"date": date, "acc": acc, "mode": mode}})
}

// rest - to sanasiga a1 qoldiqlari: "i0=100.00 i1=...", nolsiz.
func (e *listEnv) rest(to string) string {
	e.t.Helper()
	q := storage.LedgerTurnoverQuery{Ledger: "J", Resources: []string{"amount"}, SubcontoBy: []string{"Items"}, HideZero: true}
	for id, n := range e.acc {
		if n == "a1" {
			q.Accounts = []string{id}
		}
	}
	at, err := time.Parse(time.RFC3339, to)
	if err != nil {
		e.t.Fatal(err)
	}
	q.To = &at
	rows, err := e.h.Engine.ListLedgerTurnover(e.t.Context(), q)
	if err != nil {
		e.t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rows {
		if !isZeroDec(r.Closing["amount"]) {
			got[r.Subconto["Items"]] = r.Closing["amount"]
		}
	}
	out := ""
	for i, id := range e.items {
		if v, ok := got[id]; ok {
			out += fmt.Sprintf("i%d=%s ", i, v)
		}
	}
	return out
}

const closeDay = "2026-01-31T23:59:59Z"

func TestLedgerList_RecheckedUnderLock(t *testing.T) {
	const jan5, jan15, jan20, feb3 = "2026-01-05T09:00:00Z", "2026-01-15T09:00:00Z", "2026-01-20T09:00:00Z", "2026-02-03T09:00:00Z"
	for _, c := range []struct {
		name, mode, first string                      // first - a1 ga 100 kirim qilgan hujjat sanasi (böş - bunday hujjat yöq)
		between           func(e *listEnv, op string) // skript öqigandan keyin, qulfdan oldin boşqa hujjatlar
		afterRead         int32                       // neçançi öqişdan keyin (0 - birinçi)
		attempts, entries int
	}{
		{name: "tovar almaşdi", first: jan5, between: func(e *listEnv, op string) { e.editOp(op, jan5, e.in(1, "100")) }, attempts: 2, entries: 1},
		{name: "aynan as_of paytidagi tovar", first: closeDay, between: func(e *listEnv, op string) { e.editOp(op, closeDay, e.in(1, "100")) }, attempts: 2, entries: 1},
		{name: "as_of dan keyinga köçdi", first: jan5, between: func(e *listEnv, op string) { e.editOp(op, feb3, e.in(0, "100")) }, attempts: 2, entries: 0},
		{name: "faqat birinçi list sanasida özgardi", mode: "early", first: jan5, afterRead: 1, between: func(e *listEnv, op string) { e.editOp(op, jan15, e.in(0, "100")) }, attempts: 2, entries: 1},
		{name: "as_of dan keyin yozildi", first: jan5, between: func(e *listEnv, _ string) { e.op(feb3, e.out(0, "40")) }, attempts: 1, entries: 1},
		{name: "as_of dan keyin yozildi, get ham öqilgan", mode: "get", first: jan5, between: func(e *listEnv, _ string) { e.op(feb3, e.out(0, "40")) }, attempts: 2, entries: 1},
		{name: "böş röyxatga qator qöşildi", between: func(e *listEnv, _ string) { e.op(jan20, e.in(1, "7")) }, attempts: 2, entries: 1},
		{name: "qoldiq nolga tuşdi", first: jan5, between: func(e *listEnv, _ string) { e.op(jan20, e.out(0, "100")) }, attempts: 2, entries: 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachList(t, func(t *testing.T, e *listEnv, pg bool) {
				op := ""
				if c.first != "" {
					op = e.op(c.first, e.in(0, "100"))
				}
				id := e.newClose("a1", c.mode, closeDay)
				e.h.between = func() {
					if e.h.reads.Load() == c.afterRead+1 {
						c.between(e, op)
					}
				}
				code, b := e.call("POST", "documents/Close/"+id+"/post", map[string]any{})
				e.h.between = nil
				if code != 200 {
					t.Fatalf("%d %v", code, b)
				}
				ents, _ := b["entries"].([]any)
				e.is("uriniş va provodka", fmt.Sprint(b["attempts"], " ", len(ents)), fmt.Sprint(c.attempts, " ", c.entries))
				e.is("yopiş sanasida qoldiq", e.rest(closeDay), "")
				e.checkTotals("jamlanma")
			})
		})
	}
}

// Yopiş sanasidan keyin tinmay yozilayotgan hujjatlar urinişlarni tugatmaydi (avval har safar jami özgarib, 5 urinişdan
// keyin rad etilardi).
func TestLedgerList_LaterEntriesDoNotExhaustRetries(t *testing.T) {
	eachList(t, func(t *testing.T, e *listEnv, pg bool) {
		e.op("2026-01-05T09:00:00Z", e.in(0, "100"))
		id := e.newClose("a1", "", closeDay)
		e.h.between = func() { e.op("2026-02-03T09:00:00Z", e.in(1, "1")) }
		code, b := e.call("POST", "documents/Close/"+id+"/post", map[string]any{})
		e.h.between = nil
		if code != 200 || fmt.Sprint(b["attempts"]) != "1" {
			t.Fatalf("%d %v", code, b)
		}
		e.is("qoldiq", e.rest(closeDay), "")
	})
}

// Bir xil sörov bir marta bajariladi: ikkinçi list() birinçisining natijasini oladi, qulf ostida ham bitta tekşiruv.
func TestLedgerList_SameQueryOnce(t *testing.T) {
	eachList(t, func(t *testing.T, e *listEnv, pg bool) {
		e.op("2026-01-05T09:00:00Z", e.in(0, "100"))
		e.newPosted("Close", map[string]any{"header": map[string]any{"date": closeDay, "acc": "a1", "mode": "twice"}})
		e.is("öqiş va tekşiruv", fmt.Sprint(e.h.reads.Load(), " ", e.h.checks.Load()), "1 1")
	})
}

// Tahrir: list() öz tranzaksiyasidan öqiydi (eski provodkalarini körmaydi, bitta ulaniş yetadi).
func TestLedgerList_Edit(t *testing.T) {
	eachList(t, func(t *testing.T, e *listEnv, pg bool) {
		op := e.op("2026-01-05T09:00:00Z", e.in(0, "100"), e.in(1, "50"))
		id := e.newPosted("Close", map[string]any{"header": map[string]any{"date": closeDay, "acc": "a1", "mode": ""}})
		e.is("yopildi", e.rest(closeDay), "")
		body := func(acc string) map[string]any {
			return map[string]any{"header": map[string]any{"date": closeDay, "acc": acc, "mode": ""}}
		}
		e.srv.Store = e.h.Engine
		db, _ := storeDB(e.srv)
		e.srv.Store = e.h
		db.SetMaxOpenConns(1)
		e.ok("POST", "documents/Close/"+id+"/repost", body("a1"))
		e.is("öşa hisob", e.rest(closeDay), "")
		db.SetMaxOpenConns(5)
		e.ok("POST", "documents/Close/"+id+"/repost", body("a2"))
		e.is("boşqa hisob", e.rest(closeDay), "i0=100.00 i1=50.00 ")
		if !pg { // SQLite'da tahrir davomida boşqa yozuvçi yöq
			return
		}
		// Yopiş a2 dan a1 ga ötkazilmoqda: a1 hali qulflanmagan, şu payt kirim hujjati tahrirlanib summalar almaşadi.
		fired := false
		e.h.inTx = func() {
			if !fired {
				fired = true
				e.editOp(op, "2026-01-05T09:00:00Z", e.in(0, "50"), e.in(1, "100"))
			}
		}
		e.ok("POST", "documents/Close/"+id+"/repost", body("a1"))
		e.h.inTx = nil
		if !fired {
			t.Fatal("tuzoq işlamadi")
		}
		e.is("almaşgandan keyin", e.rest(closeDay), "")
		e.checkTotals("jamlanma")
	})
}

// Sanagaça tiklaş: as_of berilmagan list() ham, uning qulf ostidagi tekşiruvi ham çegaradan keyingi provodkani körmaydi.
func TestLedgerList_RepostToDate(t *testing.T) {
	eachList(t, func(t *testing.T, e *listEnv, pg bool) {
		e.op("2026-01-05T09:00:00Z", e.in(0, "100"))
		e.newPosted("Close", map[string]any{"header": map[string]any{"date": closeDay, "acc": "a1", "mode": "now"}})
		e.op("2026-02-03T09:00:00Z", e.in(1, "9"))
		code, b := e.call("POST", "repost", map[string]any{"from": jan1, "to": jan31, "all": true})
		if code != 200 || b["done"] != true {
			t.Fatalf("%d %v", code, b)
		}
		e.is("yanvar", e.rest(closeDay), "")
		e.is("fevral", e.rest("2026-02-28T00:00:00Z"), "i1=9.00 ")
	})
}

// Öqilgan hisob Commit'gaça qulflanadi: list() böş qaytib, hujjat bu hisobga provodka yozmasa ham boşqalar kutadi.
func TestLedgerList_AccountLocked(t *testing.T) {
	pgOnly(t)
	eachList(t, func(t *testing.T, e *listEnv, pg bool) {
		if !pg { // SQLite'da yozuvçi bitta
			return
		}
		e.srv.Store = e.h.Engine
		db, _ := storeDB(e.srv)
		e.srv.Store = e.h
		id := e.newClose("a1", "", closeDay)
		op := e.create("documents/Op", rvBody("2026-01-05T09:00:00Z", e.in(0, "100")))
		done := make(chan int, 1)
		e.h.inTx = func() {
			go func() {
				resp, _ := doJSON(t, "POST", e.ts.URL+"/api/v1/documents/Op/"+op+"/post", map[string]any{})
				done <- resp.StatusCode
			}()
			waitBlocked(t, db, 1)
		}
		b := e.ok("POST", "documents/Close/"+id+"/post", map[string]any{})
		e.is("uriniş", fmt.Sprint(b["attempts"]), "1")
		if code := <-done; code != 200 {
			t.Errorf("kutgan hujjat: %d", code)
		}
	})
}
