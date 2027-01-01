package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Bitta bazadagi ikki server (O23) bir vaqtda bir hujjat ustida işlaydi: oxirgi holat yöqolmaydi va ular bir-birini kutib qolmaydi.

// Ikki xabar bir vaqtda qabul qilinmoqda. Keçikkani rad etiladi va qayta yuboriladi: eski mazmun yangisini almaştirmaydi.
func TestExchange_TwoServersTwoMessages(t *testing.T) {
	for name, amounts := range map[string][2]string{"eskisi keçikdi": {"11", "12"}, "yangisi keçikdi": {"11", "10"}} {
		t.Run(name, func(t *testing.T) {
			eachTwoServers(t, func(t *testing.T, e twoServers) {
				id := e.hq.doc("CashIn", "10", twoJan2, true)
				send(e.hq, e.br)
				send(e.br, e.hq)
				var msg [2]map[string]any
				for i, a := range amounts {
					e.hq.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": a}})
					msg[i] = e.hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
				}
				late := 0
				if name == "eskisi keçikdi" {
					real := e.br.srv.Store
					e.br.mid(postgres.DocumentTable("CashIn"), id, func(read func()) {
						e.two.ok("POST", exImport, msg[1])
						read()
					})
					late, _ = e.br.call("POST", exImport, msg[0])
					e.br.srv.Store = real
				} else { // yangi xabar mazmuni bazadagidek (10): solişturilgandan keyin eskisi 11 ni yozadi
					e.two.beforeTx(func() { e.br.ok("POST", exImport, msg[0]) })
					late, _ = e.two.call("POST", exImport, msg[1])
				}
				if late != 409 {
					t.Errorf("keçikkan xabar: %d, kutilgan 409", late)
				}
				send(e.hq, e.br)
				e.br.want("CashIn", id, "posted=true amount="+amounts[1]+".00")
				if n, _ := e.br.status(); n != 0 {
					t.Errorf("navbat: %d", n)
				}
			})
		})
	}
}

// Hujjat band bölsa ham sinxronlaşning qolgan qismi bajariladi. Javobda ham band hujjat, ham ötmagan hujjatlar bor.
func TestExchange_TwoServersSyncWhileBusy(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		busy := e.br.doc("CashIn", "10", twoJan2, true)
		e.br.halfEdit062("CashIn", busy, nil)
		e.two.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"url": e.hq.ts.URL})
		e.hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": e.two.ts.URL})
		sync := func(from *repostEnv, node, list, side string) {
			t.Helper()
			fine := e.hq.doc("CashIn", "3", "2026-02-02T09:00:00Z", true)
			late := e.hq.doc("CashIn", "4", twoJan2, true)
			e.lock("2026-01-31")
			r := from.ok("POST", "exchange/Branches/nodes/"+node+"/sync", map[string]any{})
			e.lock("")
			b, _ := r[side].(map[string]any)
			info, _ := b["info"].(map[string]any)
			d, _ := info["document"].(map[string]any)
			if b["code"] != "exchange_busy" || !strings.Contains(fmt.Sprint(b["error"]), "CashIn") || d["name"] != "CashIn" || d["id"] != busy {
				t.Errorf("%s, band: %v", node, r)
			}
			res := r[list].([]any)[0].(map[string]any)
			if failed := fmt.Sprint(res["post_errors"]); !strings.Contains(failed, "id:"+late) {
				t.Errorf("%s, ötmagan: %s", node, failed)
			}
			e.two.want("CashIn", fine, "posted=true amount=3.00")
			e.two.want("CashIn", late, "posted=false amount=4.00")
			if n, err := from.srv.exchangeNode(t.Context(), "Branches", node); err != nil || n.LastError == "" || n.LastSync == nil {
				t.Errorf("%s: %v %+v", node, err, n)
			}
		}
		sync(e.two, "HQ", "received", "busy")
		sync(e.hq, "B1", "sent", "receive_error")
	})
}

// Navbatdagi qoralama belgilanganda belgi va navbatdan çiqariş bitta tranzaksiyada: orada boşqa server belgini ololmaydi.
func TestExchange_TwoServersMarkQueued(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id, _ := e.queuedUnposted()
		e.br.beforeTx(func() {
			e.two.ok("POST", "documents/CashIn/"+id+"/deletion-mark", map[string]any{"deleted": false})
			e.forward("")
		})
		e.br.ok("POST", "documents/CashIn/"+id+"/deletion-mark", map[string]any{"deleted": true})
		e.forward("")
		e.far.want("CashIn", id, "posted=false amount=11.00")
	})
}

type queueReadStore struct {
	*midStore
	storage.ChangeLog
	storage.SettingsLister
	n  atomic.Int32
	fn func()
}

func (h *queueReadStore) Setting(ctx context.Context, key string) (string, bool, error) {
	if key == settingRepostQueue && h.n.Add(1) == 2 {
		h.fn()
	}
	return h.midStore.Setting(ctx, key)
}

// Xabar tuzilayotganda boşqa serverda qayta ötkaziş boşlanib, tugadi ham: hujjat qoralama bölib ketmaydi.
func TestExchange_TwoServersRepostDuringExport(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id := e.br.doc("CashIn", "10", twoJan2, true)
		e.forward("")
		e.br.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "11"}})
		paused, goOn, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		e.br.srv.RepostPause = func() { e.br.srv.RepostPause = nil; close(paused); <-goOn }
		real := e.two.srv.Store
		fs := e.two.mid(postgres.DocumentTable("CashIn"), id, func(read func()) {
			go func() {
				defer close(done)
				e.br.call("POST", "repost", map[string]any{"from": jan1, "all": true})
			}()
			<-paused
			read()
		})
		e.two.srv.Store = &queueReadStore{midStore: fs, ChangeLog: real.(storage.ChangeLog), SettingsLister: real.(storage.SettingsLister), fn: func() { close(goOn); <-done }}
		e.forward("")
		e.two.srv.Store = real
		e.far.want("CashIn", id, "posted=true amount=11.00")
	})
}

type dropHookStore struct {
	*postgres.Engine
	fn func()
}

type dropHookTx struct {
	storage.Tx
	storage.SettingsStore
	fn func()
}

func (s *dropHookStore) BeginTx(ctx context.Context) (storage.Tx, error) {
	tx, err := s.Engine.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	return &dropHookTx{tx, tx.(storage.SettingsStore), s.fn}, nil
}

func (x *dropHookTx) DeleteWhere(ctx context.Context, table string, w []storage.Condition) (int64, error) {
	if table == storage.SettingsTable && x.fn != nil {
		x.fn()
		x.fn = nil
	}
	return x.Tx.DeleteWhere(ctx, table, w)
}

// Bir server hujjatni navbatga qaytarmoqda, ikkinçisida u belgilanmoqda. PostgreSQL'da ular bir-birini kutib qolardi; endi
// biri ikkinçisidan keyin bajariladi va belgilangan hujjat navbatda qolmaydi.
func TestExchange_TwoServersQueueWhileMarked(t *testing.T) {
	pgOnly(t)
	for _, first := range []string{"navbat", "belgi"} {
		t.Run(first+" oldin", func(t *testing.T) {
			eachTwoServers(t, func(t *testing.T, e twoServers) {
				pg, ok := e.br.srv.Store.(*postgres.Engine)
				if !ok {
					t.Skip("SQLite'da yozuvçi bitta")
				}
				id, _ := e.queuedUnposted()
				// Navbatdagi hujjatning yangi mazmuni (12) qabul qilingan, lekin ötmagan: tiklaş yozuvi ham bor.
				e.hq.ok("POST", "documents/CashIn/"+id+"/post", map[string]any{})
				e.hq.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "12"}})
				e.br.srv.editWritten = runtime.Goexit
				e.br.direct(context.Background(), "POST", exImport, e.hq.ok("GET", "exchange/Branches/nodes/B1/export", nil))
				e.br.srv.editWritten = nil
				list := e.br.srv.interrupted(t.Context(), t.Logf)
				if len(list) != 1 {
					t.Fatal(len(list))
				}
				mark := func(on bool) string {
					code, r := e.two.call("POST", "documents/CashIn/"+id+"/deletion-mark", map[string]any{"deleted": on})
					return fmt.Sprint(code, " ", r["code"])
				}
				res := make(chan string, 1)
				if first == "belgi" { // tiklaş yozuvi öqilgan, navbat tranzaksiyasi hali oçilmagan
					e.br.beforeTx(func() { res <- mark(true) })
				} else {
					e.br.srv.Store = &dropHookStore{pg, func() {
						go func() { res <- mark(true) }()
						waitBlocked(t, pg.DB(), 1)
					}}
				}
				err := e.br.srv.queueUnposted(context.Background(), list[0].doc, list[0].u, errRestoreChanged)
				e.br.srv.Store = pg
				if got := <-res; err != nil || got != "204 <nil>" && got != "200 <nil>" {
					t.Errorf("navbat: %v, belgilaş: %s", err, got)
				}
				if got := mark(false); !strings.HasPrefix(got, "20") {
					t.Error(got)
				}
				if n, _ := e.br.status(); n != 0 {
					t.Errorf("belgi olingandan keyin navbat: %d", n)
				}
				e.br.want("CashIn", id, "posted=false amount=12.00")
			})
		})
	}
}

// Buzilgan tiklaş yozuvi (uni heç narsa tiklay olmaydi) çiqarişni töxtatib qöymaydi.
func TestExchange_BrokenUnpostedRecord(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id := e.br.doc("CashIn", "10", twoJan2, false)
		if err := e.br.srv.Store.(storage.SettingsStore).SetSetting(t.Context(), unpostedKey("CashIn", id), "{buzuq"); err != nil {
			t.Fatal(err)
		}
		var log bytes.Buffer
		was := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelError})))
		e.forward("")
		slog.SetDefault(was)
		if got := log.String(); !strings.Contains(got, "document=CashIn number=") || !strings.Contains(got, "id="+id) {
			t.Errorf("jurnalda hujjat yöq: %s", got)
		}
		e.far.want("CashIn", id, "posted=false amount=10.00")
	})
}

// Xabar tuzilayotganda hujjat navbatdan çiqdi va qoralama qoldi: uçinçi bazaga ötkazilgan bölib ketmaydi.
type changesHookStore struct {
	*midStore
	storage.ChangeLog
	storage.SettingsLister
	fn func()
}

func (h *changesHookStore) ChangesAfter(ctx context.Context, after int64, limit int) ([]storage.Change, error) {
	if fn := h.fn; fn != nil {
		h.fn = nil
		fn()
	}
	return h.ChangeLog.ChangesAfter(ctx, after, limit)
}

func TestExchange_TwoServersSettledDuringExport(t *testing.T) {
	for _, how := range []string{"manba bekor qildi", "xodim ötkazib, bekor qildi"} {
		t.Run(how, func(t *testing.T) {
			eachTwoServers(t, func(t *testing.T, e twoServers) {
				id, msg := e.queuedUnposted()
				real := e.two.srv.Store
				fs := e.two.mid(postgres.DocumentTable("CashIn"), id, func(read func()) { read() })
				hook := &changesHookStore{midStore: fs, ChangeLog: real.(storage.ChangeLog), SettingsLister: real.(storage.SettingsLister), fn: func() {
					if how == "manba bekor qildi" {
						e.br.ok("POST", exImport, msg)
						return
					}
					e.br.ok("POST", "documents/CashIn/"+id+"/post", map[string]any{})
					e.br.ok("POST", "documents/CashIn/"+id+"/unpost", nil)
				}}
				e.two.srv.Store = hook
				e.forward("")
				e.two.srv.Store = real
				if hook.fn != nil {
					t.Fatal("tuzoq işlamadi")
				}
				e.forward("")
				e.br.want("CashIn", id, "posted=false amount=11.00")
				e.far.want("CashIn", id, "posted=false amount=11.00")
			})
		})
	}
}

// Bir server hujjatni vaqtinça bekor qilgan, ikkinçisi uning yangi mazmunini qabul qildi va u ötmadi: hujjat navbatda qoladi.
func TestExchange_TwoServersBusyDocFails(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id := e.hq.doc("CashIn", "10", twoJan2, true)
		send(e.hq, e.br)
		send(e.br, e.hq)
		var msg [2]map[string]any
		for i, a := range []string{"11", "12"} {
			e.hq.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": a}})
			msg[i] = e.hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
		}
		e.br.srv.editPause = func() {
			e.br.srv.editPause = nil
			e.lock("2026-12-31")
			if r := e.two.ok("POST", exImport, msg[1]); len(r["post_errors"].([]any)) != 1 {
				t.Errorf("ikkinçi server: %v", r)
			}
			e.lock("")
		}
		if code, r := e.br.call("POST", exImport, msg[0]); code != 409 || r["code"] != "stale_state" {
			t.Errorf("eski xabar: %d %v", code, r)
		}
		e.br.want("CashIn", id, "posted=false amount=12.00")
		if n, failed := e.br.status(); n != 1 {
			t.Errorf("navbat: %d %v", n, failed)
		}
	})
}

// Nariği bazada boşqa server ulgurdi: sinxronlaş «qayta urining» (stale_state) deydi, notöğri sörov demaydi.
func TestExchange_TwoServersSyncStale(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id := e.hq.doc("CashIn", "10", twoJan2, true)
		send(e.hq, e.br)
		send(e.br, e.hq)
		e.hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": e.two.ts.URL})
		e.hq.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "11"}})
		msg := e.hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
		real := e.two.srv.Store
		e.two.mid(postgres.DocumentTable("CashIn"), id, func(read func()) { e.br.ok("POST", exImport, msg); read() })
		code, r := e.hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		e.two.srv.Store = real
		if code != 409 || r["code"] != "stale_state" {
			t.Errorf("sinxronlaş: %d %v", code, r)
		}
		e.hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		e.br.want("CashIn", id, "posted=true amount=11.00")
	})
}

// Nariği baza qaysi hujjat bandligini aytmagan bölsa, xatoda böş nom çiqmaydi.
func TestExchange_BusyWithoutDocument(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":"band","code":"exchange_busy","info":{"restricted":true}}`))
	}))
	defer ts.Close()
	err := exchangeCall(t.Context(), http.MethodGet, ts.URL, "", nil, nil)
	if !errors.Is(err, errExchangeBusy) || err.Error() != errExchangeBusy.Error() {
		t.Errorf("xato: %v", err)
	}
	if info := new(Server).errorInfo(t.Context(), &principal{Admin: true}, err); info != nil && info.Document != nil {
		t.Errorf("hujjat: %+v", info.Document)
	}
}
