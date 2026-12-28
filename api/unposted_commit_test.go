package api

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// lostStore - n-Commit'ning javobi yetib kelmaydi (aloqa öşa paytda uzildi). mode: "yetib bordi" - baza uni bajargan,
// "keçikdi" - biroz keyin bajaradi, "yetib bormadi" - bajarilmagan.
type lostStore struct {
	storage.Engine
	storage.SettingsStore
	storage.SettingsLister
	n    atomic.Int32
	mode string
	late sync.WaitGroup
}

type lostTx struct {
	storage.Tx
	storage.SettingsStore
	storage.UnpostLogTx
	storage.OutboxTx
	storage.SettingsGuard
	s    *lostStore
	late bool
}

func (l *lostStore) BeginTx(ctx context.Context) (storage.Tx, error) {
	tx, err := l.Engine.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	return &lostTx{Tx: tx, SettingsStore: tx.(storage.SettingsStore), UnpostLogTx: tx.(storage.UnpostLogTx), OutboxTx: tx.(storage.OutboxTx),
		SettingsGuard: tx.(storage.SettingsGuard), s: l}, nil
}

func (l *lostTx) Commit(ctx context.Context) error {
	if l.s.n.Load() <= 0 || l.s.n.Add(-1) != 0 {
		return l.Tx.Commit(ctx)
	}
	switch l.s.mode {
	case "yetib bordi":
		if err := l.Tx.Commit(ctx); err != nil {
			return err
		}
	case "keçikdi":
		l.late = true
		l.s.late.Add(1)
		go func() {
			defer l.s.late.Done()
			time.Sleep(200 * time.Millisecond)
			_ = l.Tx.Commit(context.WithoutCancel(ctx))
		}()
	default:
		_ = l.Tx.Rollback(ctx)
	}
	return storage.ErrDriver
}

func (l *lostTx) Rollback(ctx context.Context) error {
	if l.late {
		return nil
	}
	return l.Tx.Rollback(ctx)
}

// lose - keyingi n-Commit javobi yöqoladi.
func (e *repostEnv) lose(n int32, mode string) (restore func()) {
	real := e.srv.Store
	ls := &lostStore{Engine: real, SettingsStore: real.(storage.SettingsStore), SettingsLister: real.(storage.SettingsLister), mode: mode}
	ls.n.Store(n)
	e.srv.Store = ls
	return func() {
		e.t.Helper()
		if ls.n.Load() > 0 {
			e.t.Errorf("%d-Commit bölmadi", n)
		}
		ls.late.Wait()
		e.srv.Store = real
	}
}

// posted - hujjat ötkazilgan, harakati bitta va summasi bilan bir xil; yozuv ham, navbat ham yöq. Öqiş ketayotgan tiklaşni kutadi.
func (e *repostEnv) posted(what, id string) string {
	e.t.Helper()
	h := e.get("CashOut", id)
	recs, err := e.srv.Store.Find(context.Background(), storage.Query{Table: postgres.RegisterTable("Cash"),
		Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
	if err != nil {
		e.t.Fatal(err)
	}
	if h["posted"] != true || len(recs) != 1 || fmt.Sprint(recs[0].Fields["amount"]) != fmt.Sprint(h["amount"]) {
		e.t.Errorf("%s: posted=%v amount=%v, harakatlar %d", what, h["posted"], h["amount"], len(recs))
	}
	e.clean(what)
	if n, failed := e.status(); n != 0 {
		e.t.Errorf("%s: navbat %d %v", what, n, failed)
	}
	return fmt.Sprint(h["amount"])
}

// Bazaga yuborilgan COMMIT'ning javobi yöqoldi: hujjat jimgina qoralamada qolmaydi (tekşiruv 2-topilmasi). Avval bekor qiliş
// bazada yozilgan bölsa ham "heç narsa özgarmagan" deb hisoblanardi.
func TestUnposted_LostCommit(t *testing.T) {
	const jan2, jan5 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z"
	modes := []string{"yetib bordi", "keçikdi", "yetib bormadi"}
	for i, step := range []string{"bekor qiliş", "yoziş", "ötkaziş"} {
		for _, mode := range modes {
			t.Run("tahrir, "+step+", "+mode, func(t *testing.T) {
				onRepostBases(t, func(t *testing.T, e *repostEnv) {
					e.doc("CashIn", "10", jan2, true)
					out := e.doc("CashOut", "4", jan5, true)
					back := e.lose(int32(i+1), mode)
					code, b := e.call("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "6"}})
					back()
					if code != http.StatusInternalServerError {
						t.Errorf("javob: %d %v", code, b)
					}
					want := "4.00"
					if step == "ötkaziş" && mode != "yetib bormadi" {
						want = "6.00" // hammasi yozilib bölgan
					}
					e.is("summa", e.posted("tahrir", out), want)
				})
			})
		}
	}
	for i, step := range []string{"bekor qiliş", "yoziş", "ötkaziş"} {
		for _, mode := range modes {
			t.Run("almaşuv, "+step+", "+mode, func(t *testing.T) {
				onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
					hq.doc("CashIn", "10", jan2, true)
					out := hq.doc("CashOut", "4", jan5, true)
					send(hq, br)
					hq.ok("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "6"}})
					fresh := hq.doc("CashOut", "1", jan5, true)
					m := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
					back := br.lose(int32(i+1), mode)
					br.call("POST", exImport, m)
					back()
					want := "4.00"
					if step == "ötkaziş" || step == "yoziş" && mode != "yetib bormadi" {
						want = "6.00"
					}
					br.is("summa", br.posted("almaşuv", out), want)
					if want == "6.00" {
						br.is("yangi hujjat", br.posted("yangi hujjat", fresh), "1.00")
					}
					send(hq, br)
					br.is("keyingi xabardan keyin", br.posted("keyingi xabar", out), "6.00")
					br.is("qoldiq", br.cash(), "3.00")
				})
			})
		}
	}
}
