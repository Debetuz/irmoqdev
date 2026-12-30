package api

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Bitta bazadagi ikki server (O23) bir vaqtda bir hujjat ustida işlaydi: oxirgi holat yöqolmaydi va ular bir-birini kutib qolmaydi.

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
