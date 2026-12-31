package api

import (
	"context"
	"net/http/httptest"
	"runtime"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Bitta bazada ikki server (O23): br markazdan xabar qabul qilmoqda, öşa bazadagi ikkinçi server (two) esa uçinçi bazaga (far)
// xabar beradi. Vaqtinça bekor qilingan hujjat u yerga oraliq holatda ketmaydi: xabar qabul tugaguniça berilmaydi.

type twoServers struct{ hq, br, two, far *repostEnv }

func eachTwoServers(t *testing.T, run func(t *testing.T, e twoServers)) {
	edit := func(fs fstest.MapFS) {
		fs["exchange/branches.yaml"] = &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: Branches\ncontent: [Document.CashIn, Document.CashOut]\n")}
	}
	onExchangeBasesWith(t, edit, func(t *testing.T, hq, br *repostEnv) {
		far, two := &repostEnv{t: t}, &repostEnv{t: t}
		far.ts = testServerSQLiteReg(t, repostReg(t, edit), nil, func(s *Server) { far.srv = s })
		far.ok("PUT", "exchange/Branches/self", map[string]any{"code": "B2", "title": "Uzoq"})
		far.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"title": "Filial"})
		br.ok("PUT", "exchange/Branches/self", map[string]any{"code": "B1", "title": "Filial", "center": true}) // ikkala baza unga ulangan
		br.ok("PUT", "exchange/Branches/nodes/B2", map[string]any{"title": "Uzoq"})
		two.srv = NewServer(br.srv.reg(), br.srv.Store)
		two.ts = httptest.NewServer(two.srv.Routes())
		t.Cleanup(two.ts.Close)
		e := twoServers{hq, br, two, far}
		send(hq, br) // birinçi xabar töliq böladi, tasdiqlangaç - faqat özgarişlar
		send(br, hq)
		e.forward("")
		run(t, e)
	})
}

// forward - ikkinçi serverdan uçinçi bazaga. Tasdiğisi ham qaytadi: keyingi xabarda faqat şundan keyingi özgarişlar böladi.
func (e twoServers) forward(full string) {
	e.far.t.Helper()
	e.far.ok("POST", "exchange/Branches/nodes/B1/import", e.two.ok("GET", "exchange/Branches/nodes/B2/export"+full, nil))
	e.two.ok("POST", "exchange/Branches/nodes/B2/import", e.far.ok("GET", "exchange/Branches/nodes/B1/export", nil))
}

// busy - almaşuvi tugamagan hujjat bor: xabar berilmaydi va yuborilgan raqam surilmaydi.
func (e twoServers) busy(full string) {
	e.far.t.Helper()
	was, err := e.two.srv.exchangeNode(context.Background(), "Branches", "B2")
	if err != nil {
		e.far.t.Fatal(err)
	}
	if code, r := e.two.call("GET", "exchange/Branches/nodes/B2/export"+full, nil); code != 409 || r["code"] != "exchange_busy" {
		e.far.t.Errorf("çiqariş: %d %v %v, kutilgan 409 exchange_busy", code, r["code"], r["objects"])
	}
	if n, err := e.two.srv.exchangeNode(context.Background(), "Branches", "B2"); err != nil || n.SentUpto != was.SentUpto {
		e.far.t.Errorf("yuborilgan raqam surildi: %v %+v", err, n)
	}
}

func (e twoServers) lock(day string) {
	e.br.t.Helper()
	if err := e.br.srv.Store.(storage.SettingsStore).SetSetting(context.Background(), storage.SettingLockDate, day); err != nil {
		e.br.t.Fatal(err)
	}
}

const twoJan2 = "2026-01-02T09:00:00Z"

func TestExchange_TwoServersExportDuringImport(t *testing.T) {
	for _, full := range []string{"", "?full=true"} {
		t.Run("full="+full, func(t *testing.T) {
			eachTwoServers(t, func(t *testing.T, e twoServers) {
				id := e.hq.doc("CashIn", "10", twoJan2, true)
				send(e.hq, e.br)
				e.forward(full)
				e.far.want("CashIn", id, "posted=true amount=10.00")

				e.hq.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "11"}})
				fresh := e.hq.doc("CashIn", "3", twoJan2, true)
				e.br.srv.editPause = func() { // eski mazmun bekor qilingan, yangisi hali yozilmagan
					e.br.srv.editPause = nil
					e.two.want("CashIn", id, "posted=false amount=10.00")
					e.busy(full)
				}
				e.br.srv.editWritten = func() { // yangi mazmun yozilgan, hali ötkazilmagan
					e.br.srv.editWritten = nil
					e.busy(full)
				}
				send(e.hq, e.br)
				if e.br.srv.editPause != nil || e.br.srv.editWritten != nil {
					t.Fatal("tuzoq işlamadi")
				}
				e.far.want("CashIn", id, "posted=true amount=10.00")
				e.forward(full)
				e.far.want("CashIn", id, "posted=true amount=11.00")
				e.far.want("CashIn", fresh, "posted=true amount=3.00")
				e.far.is("qoldiq", e.far.cash(), "14.00")
			})
		})
	}
}

// Yangi hujjat şu bazada ötmadi va qoralama qoldi: uçinçi bazaga ötkazilgan bölib ketmaydi (u yerda taşqi xabar yuborilardi).
func TestExchange_TwoServersPostFails(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id := e.hq.doc("CashIn", "10", twoJan2, true)
		e.br.srv.editWritten = func() {
			e.br.srv.editWritten = nil
			e.busy("")
			e.lock("2026-12-31")
		}
		if r := send(e.hq, e.br); len(r["post_errors"].([]any)) != 1 {
			t.Fatalf("javob: %v", r)
		}
		e.lock("")
		e.two.want("CashIn", id, "posted=false amount=10.00")
		e.forward("")
		e.far.want("CashIn", id, "posted=false amount=10.00")
		e.br.ok("POST", "documents/CashIn/"+id+"/post", map[string]any{})
		e.forward("")
		e.far.want("CashIn", id, "posted=true amount=10.00")
	})
}

// Qabul yozilgaç server uzildi, manba esa hujjatni bekor qildi: kelgan qoralama bazadagidek, lekin uçinçi bazada hujjat ötkazilgan.
func TestExchange_TwoServersUnpostAfterInterrupt(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id := e.hq.doc("CashIn", "10", twoJan2, true)
		send(e.hq, e.br)
		e.forward("")
		e.hq.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "11"}})
		e.br.srv.editWritten = runtime.Goexit
		e.br.direct(context.Background(), "POST", exImport, e.hq.ok("GET", "exchange/Branches/nodes/B1/export", nil))
		e.br.srv.editWritten = nil
		e.two.want("CashIn", id, "posted=false amount=11.00")
		e.busy("")
		e.hq.ok("POST", "documents/CashIn/"+id+"/unpost", nil)
		send(e.hq, e.br)
		e.forward("")
		e.far.want("CashIn", id, "posted=false amount=11.00")
	})
}

// queuedUnposted - hujjat filialda navbatda (uçinçi bazada u ötkazilgan), markaz esa uni bekor qilgan. Natija: markaz xabari.
func (e twoServers) queuedUnposted() (id string, msg map[string]any) {
	e.br.t.Helper()
	id = e.hq.doc("CashIn", "10", twoJan2, true)
	send(e.hq, e.br)
	e.forward("")
	e.hq.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "11"}})
	e.br.srv.editWritten = func() { e.br.srv.editWritten = nil; e.lock("2026-12-31") }
	send(e.hq, e.br)
	e.lock("")
	if n, _ := e.br.status(); n != 1 {
		e.br.t.Fatalf("navbat: %d", n)
	}
	e.forward("")
	e.far.want("CashIn", id, "posted=true amount=11.00")
	e.hq.ok("POST", "documents/CashIn/"+id+"/unpost", nil)
	return id, e.hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
}

func TestExchange_TwoServersUnpostQueued(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id, msg := e.queuedUnposted()
		e.br.ok("POST", exImport, msg)
		e.forward("")
		e.far.want("CashIn", id, "posted=false amount=11.00")
		if n, _ := e.br.status(); n != 0 {
			t.Errorf("navbat: %d", n)
		}
	})
}

// Navbatdagi hujjat qölda ötkazilmoqda (Commit oldida), ikkinçi server esa uni bekor qiladigan xabarni qabul qilmoqda (O25). Bu
// uçraşgan tahrir: markazda qölda ötkazilgani qoladi va manbaga qaytadi, markazsiz ikki bazada xabar yutadi.
func TestExchange_TwoServersPostDuringUnpost(t *testing.T) {
	for want, center := range map[string]bool{"posted=true amount=11.00": true, "posted=false amount=11.00": false} {
		t.Run(want, func(t *testing.T) {
			eachTwoServers(t, func(t *testing.T, e twoServers) { runPostDuringUnpost(e, center, want) })
		})
	}
}

func runPostDuringUnpost(e twoServers, center bool, want string) {
	id, msg := e.queuedUnposted()
	if !center {
		e.br.ok("DELETE", "exchange/Branches/nodes/B2", nil)
		e.br.ok("PUT", "exchange/Branches/self", map[string]any{"code": "B1", "center": false})
	}
	done := make(chan struct{})
	restore := e.br.lose(1, "kutadi")
	e.br.srv.Store.(*lostStore).hold = func() {
		go func() {
			defer close(done)
			e.two.call("POST", exImport, msg)
		}()
		select {
		case <-done:
		case <-time.After(500 * time.Millisecond):
		}
	}
	e.br.call("POST", "documents/CashIn/"+id+"/post", map[string]any{})
	restore()
	<-done
	send(e.hq, e.br)
	send(e.br, e.hq)
	e.br.want("CashIn", id, want)
	e.hq.want("CashIn", id, want)
	if center {
		e.forward("")
		e.far.want("CashIn", id, want)
	}
}

// Xabar tuzilayotganda boşqa server tasdiqni qabul qildi: xabar tugaganda tasdiqlangan raqam orqaga qaytmaydi.
func TestExchange_TwoServersAckDuringExport(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		node := func() *exNode {
			n, err := e.br.srv.exchangeNode(t.Context(), "Branches", "B2")
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
		e.br.doc("CashIn", "10", twoJan2, true)
		e.far.ok("POST", "exchange/Branches/nodes/B1/import", e.two.ok("GET", "exchange/Branches/nodes/B2/export", nil))
		ack := e.far.ok("GET", "exchange/Branches/nodes/B1/export", nil)
		id := e.br.doc("CashIn", "3", twoJan2, true)
		log, was, acked := e.two.srv.Store.(storage.ChangeLog), node().AckedUpto, int64(0)
		e.two.srv.Store = struct {
			*midStore
			storage.ChangeLog
		}{e.two.mid(postgres.DocumentTable("CashIn"), id, func(read func()) {
			e.br.ok("POST", "exchange/Branches/nodes/B2/import", ack)
			e.br.ok("PUT", "exchange/Branches/nodes/B2", map[string]any{"title": "Yangi nom"})
			acked = node().AckedUpto
			read()
		}), log}
		e.two.ok("GET", "exchange/Branches/nodes/B2/export", nil)
		if n := node(); acked <= was || n.AckedUpto != acked || n.Title != "Yangi nom" || n.SentUpto <= acked {
			t.Errorf("tasdiq %d -> %d, keyin %+v", was, acked, n)
		}
	})
}

// Xabar tuzilayotganda hujjat navbatga tuşdi: navbat xabar boşida öqilgan bölsa ham hujjat qoralama bölib ketmaydi.
func TestExchange_TwoServersQueuedDuringExport(t *testing.T) {
	eachTwoServers(t, func(t *testing.T, e twoServers) {
		id := e.br.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		e.forward("")
		e.br.halfEdit062("CashIn", id, nil)
		list := e.br.srv.interrupted(t.Context(), t.Logf)
		if len(list) != 1 {
			t.Fatal(len(list))
		}
		log := e.two.srv.Store.(storage.ChangeLog)
		fs := e.two.mid(postgres.DocumentTable("CashIn"), id, func(read func()) {
			if err := e.br.srv.queueUnposted(context.Background(), list[0].doc, list[0].u, errRestoreChanged); err != nil {
				t.Error(err)
			}
			read()
		})
		e.two.srv.Store = struct {
			*midStore
			storage.ChangeLog
		}{fs, log}
		e.forward("")
		e.far.want("CashIn", id, "posted=true amount=10.00")
	})
}
