package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Almaşuv qabul qiluvçi bazadagi ötkazilgan hujjatni bekor qiladi, yozadi va qayta ötkazadi. Orada aloqa uzilsa yoki dastur
// öçirilsa hujjat jimgina qoralama bölib qolardi: Codex 6-qism, 5-topilma.

const exImport = "exchange/Branches/nodes/HQ/import"

func TestExchangeInterrupted(t *testing.T) {
	const jan2, jan5 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z"
	bg := context.Background()
	// synced - ikkala bazada kirim 10 va çiqim 4 ötkazilgan, keyin markazda çiqim summasi özgargan.
	synced := func(hq, br *repostEnv, amount string) (out string) {
		hq.doc("CashIn", "10", jan2, true)
		out = hq.doc("CashOut", "4", jan5, true)
		send(hq, br)
		send(br, hq)
		send(hq, br) // filialning birinçi töliq xabari tasdiqlandi: endi faqat özgarişlar ketadi
		br.want("CashOut", out, "posted=true amount=4.00")
		hq.ok("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": amount}})
		return out
	}
	msg := func(hq *repostEnv) map[string]any { return hq.ok("GET", "exchange/Branches/nodes/B1/export", nil) }
	hooks := map[string]func(*Server) *func(){
		"bekor qilingaç": func(s *Server) *func() { return &s.editPause },
		"yozilgaç":       func(s *Server) *func() { return &s.editWritten },
	}

	for name, hook := range hooks {
		t.Run("aloqa uzildi, "+name, func(t *testing.T) {
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				out := synced(hq, br, "6")
				ctx, cancel := context.WithCancel(bg)
				*hook(br.srv) = cancel
				br.direct(ctx, "POST", exImport, msg(hq))
				if ctx.Err() == nil {
					t.Fatal("xabar qöllanmadi")
				}
				*hook(br.srv) = nil
				br.want("CashOut", out, "posted=true amount=6.00")
				br.is("qoldiq", br.cash(), "4.00")
				br.clean("aloqa uzilgaç")
				// Xabar qabul qilingan deb belgilangan.
				if n, err := br.srv.exchangeNode(bg, "Branches", "HQ"); err != nil || n.ReceivedUpto != int64(msg(hq)["upto"].(float64)) {
					t.Errorf("qabul raqami: %+v %v", n, err)
				}
			})
		})
		t.Run("dastur xatosi, "+name, func(t *testing.T) {
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				out := synced(hq, br, "6")
				*hook(br.srv) = func() { panic("sinov") }
				if code, b := br.call("POST", exImport, msg(hq)); code != http.StatusInternalServerError {
					t.Errorf("javob: %d %v", code, b)
				}
				*hook(br.srv) = nil
				br.want("CashOut", out, map[string]string{"bekor qilingaç": "posted=true amount=4.00", "yozilgaç": "posted=true amount=6.00"}[name])
				br.clean("xatodan keyin")
			})
		})
	}

	// Yangi mazmun hali yozilmagan: eskisi qaytadi va manbaga özgariş bölib yuborilmaydi; keyingi xabar yangisini olib keladi.
	t.Run("öçirildi, bekor qilingaç", func(t *testing.T) {
		onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
			out := synced(hq, br, "6")
			br.srv.editPause = runtime.Goexit
			br.direct(bg, "POST", exImport, msg(hq))
			br.want("CashOut", out, "posted=false amount=4.00")
			br.restart()
			br.want("CashOut", out, "posted=true amount=4.00")
			br.is("qoldiq", br.cash(), "6.00")
			br.clean("tiklangaç")
			send(br, hq)
			hq.want("CashOut", out, "posted=true amount=6.00")
			send(hq, br)
			br.want("CashOut", out, "posted=true amount=6.00")
		})
	})

	// Yangi mazmun yozilgan: öşa ötkaziladi, şu xabarda birinçi marta kelgan hujjat ham.
	t.Run("öçirildi, yozilgaç", func(t *testing.T) {
		onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
			out := synced(hq, br, "6")
			fresh, draft := hq.doc("CashIn", "3", jan5, true), hq.doc("CashIn", "9", jan5, false)
			br.srv.editWritten = runtime.Goexit
			br.direct(bg, "POST", exImport, msg(hq))
			br.want("CashOut", out, "posted=false amount=6.00")
			br.restart()
			br.want("CashOut", out, "posted=true amount=6.00")
			br.want("CashIn", fresh, "posted=true amount=3.00")
			br.want("CashIn", draft, "posted=false amount=9.00")
			br.is("qoldiq", br.cash(), "7.00")
			br.clean("tiklangaç")
			if res := send(hq, br); res["skipped"] != true {
				t.Errorf("keyingi xabar: %v", res)
			}
		})
	})

	t.Run("öçirildi, manbada bekor qilingan", func(t *testing.T) {
		onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
			out := synced(hq, br, "6")
			hq.ok("POST", "documents/CashOut/"+out+"/unpost", nil)
			br.srv.editWritten = runtime.Goexit
			br.direct(bg, "POST", exImport, msg(hq))
			br.restart()
			br.want("CashOut", out, "posted=false amount=6.00")
			br.clean("manbadagidek qoralama")
			if n, _ := br.status(); n != 0 {
				t.Errorf("navbat: %d", n)
			}
		})
	})

	// Qoldiqni boşqa hujjat işlatgan: hujjat yöqolmaydi, sababi bilan navbatda.
	t.Run("öçirildi, tiklab bölmadi", func(t *testing.T) {
		onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
			out := synced(hq, br, "6")
			br.srv.editPause = runtime.Goexit
			br.direct(bg, "POST", exImport, msg(hq))
			br.srv.editPause = nil
			br.doc("CashOut", "8", jan5, true)
			br.restart()
			br.queued(out, "4.00")
		})
	})
	t.Run("yangi mazmuni ötmadi", func(t *testing.T) {
		onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
			out := synced(hq, br, "9")
			br.doc("CashOut", "5", jan5, true)
			res := send(hq, br)
			if errs, _ := res["post_errors"].([]any); len(errs) != 1 || errs[0].(map[string]any)["id"] != out {
				t.Errorf("javob: %v", res)
			}
			br.queued(out, "9.00")
		})
	})
	// Birinçi marta kelgan hujjat ötmasa manba javobda biladi; javob yetib bormagan bölsa u ham navbatda.
	t.Run("yangi hujjat ötmadi", func(t *testing.T) {
		onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
			synced(hq, br, "4")
			br.doc("CashOut", "5", jan5, true)
			one := hq.doc("CashOut", "3", jan5, true)
			if errs, _ := send(hq, br)["post_errors"].([]any); len(errs) != 1 {
				t.Errorf("javob: %v", errs)
			}
			br.want("CashOut", one, "posted=false amount=3.00")
			if n, _ := br.status(); n != 0 {
				t.Errorf("navbat: %d", n)
			}
			two := hq.doc("CashOut", "2", jan5, true)
			ctx, cancel := context.WithCancel(bg)
			br.srv.editWritten = cancel
			br.direct(ctx, "POST", exImport, msg(hq))
			br.srv.editWritten = nil
			br.clean("aloqa uzilgaç")
			if n, _ := br.status(); n != 2 {
				t.Errorf("navbat: %d, kutilgan 2 (%s, %s)", n, one, two)
			}
		})
	})

	// Xabar rad etildi, eski mazmunlardan biri ham qayta ötmaydi: qolgani tiklanadi, u esa navbatda.
	t.Run("xabar ham, tiklaş ham rad etildi", func(t *testing.T) {
		onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
			out := synced(hq, br, "3")
			two := hq.doc("CashOut", "2", jan5, true)
			send(hq, br)
			br.want("CashOut", two, "posted=true amount=2.00")
			for _, id := range []string{out, two} {
				hq.ok("POST", "documents/CashOut/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "1"}})
			}
			m, n := msg(hq), 0
			br.srv.editPause = func() {
				if n++; n == 1 { // birinçisi (3) bekor qilingan: 10-2=8
					br.doc("CashOut", "8", jan5, true)
					return
				}
				if err := br.srv.Store.Update(bg, postgres.DocumentTable("CashOut"), out, map[string]any{"amount": "7"}, -1); err != nil {
					t.Error(err)
				}
			}
			code, b := br.call("POST", exImport, m)
			br.srv.editPause = nil
			if code != http.StatusConflict || n != 2 {
				t.Errorf("javob: %d %v (%d)", code, b, n)
			}
			br.want("CashOut", two, "posted=true amount=2.00")
			br.changedQueued("CashOut", out, "7.00") // orada yozilgani almaştirilmaydi
		})
	})
}

// Kelişuvi şart hujjat manbada kelişilgan: uzilişdan keyin ham, navbatga tuşganda ham şu bazada soralmaydi (O13), navbatda
// özgartirilgani esa soraladi.
func TestExchangeInterrupted_Approval(t *testing.T) {
	for name, start := range map[string]func(*testing.T, func(*Server)) *httptest.Server{
		"SQLite": func(t *testing.T, mod func(*Server)) *httptest.Server {
			return testServerSQLiteReg(t, boundReg(t), nil, mod)
		},
		"PostgreSQL": func(t *testing.T, mod func(*Server)) *httptest.Server {
			return testServerPostgresReg(t, boundReg(t), nil, mod)
		},
	} {
		t.Run(name, func(t *testing.T) {
			hq, br := &repostEnv{t: t}, &repostEnv{t: t}
			hq.ts = testServerSQLiteReg(t, boundReg(t), nil, func(s *Server) { hq.srv = s })
			br.ts = start(t, func(s *Server) { br.srv = s })
			pair(hq, br)
			b := boundEnv{t: t, base: hq.ts.URL}
			arrive := func() string { // hujjat markazda kelişilib ötkazilgan, filialda yozilgaç dastur öçirildi
				id := b.mk("5")
				b.approve(id)
				b.ok("POST", id, "/post", map[string]any{})
				br.srv.editWritten = runtime.Goexit
				br.direct(context.Background(), "POST", exImport, hq.ok("GET", "exchange/Branches/nodes/B1/export", nil))
				br.srv.editWritten = nil
				br.want("Purchase", id, "posted=false amount=5.00")
				return id
			}
			one := arrive()
			br.restart()
			br.want("Purchase", one, "posted=true amount=5.00")

			set := func(day string) {
				if err := br.srv.Store.(storage.SettingsStore).SetSetting(context.Background(), storage.SettingLockDate, day); err != nil {
					t.Fatal(err)
				}
			}
			same, changed := arrive(), arrive()
			set("2026-12-31")
			br.restart()
			set("")
			if n, _ := br.status(); n != 2 {
				t.Fatalf("navbat: %d, kutilgan 2", n)
			}
			br.edit("Purchase", changed, map[string]any{"amount": "900"})
			code, res := br.call("POST", "repost", map[string]any{"continue": true})
			if code != 200 || res["pending"] != float64(1) {
				t.Errorf("davom etiş: %d %v", code, res)
			}
			br.want("Purchase", same, "posted=true amount=5.00")
			br.want("Purchase", changed, "posted=false amount=900.00")
		})
	}
}

// Navbatda qolgan hujjatni qölda ötkaziş «Davom etiş» bilan bir xil (O25): manbada kelişilgan mazmun ötadi. Özgartirilgan,
// boşqa kunga ötkazilayotgan yoki navbatdan ataylab çiqarilgan hujjatga şu bazada kelişuv kerak.
func TestExchangeInterrupted_ApprovalPostedByHand(t *testing.T) {
	eachStore(t, boundReg, func(t *testing.T, br *repostEnv, pg bool) {
		hq := &repostEnv{t: t}
		hq.ts = testServerSQLiteReg(t, boundReg(t), nil, func(s *Server) { hq.srv = s })
		pair(hq, br)
		b := boundEnv{t: t, base: hq.ts.URL}
		ss := br.srv.Store.(storage.SettingsStore)
		if err := ss.SetSetting(t.Context(), storage.SettingLockDate, "2026-12-31"); err != nil {
			t.Fatal(err)
		}
		br.srv.editWritten = runtime.Goexit
		var ids []string
		for range 4 {
			id := b.mk("5")
			b.approve(id)
			b.ok("POST", id, "/post", map[string]any{})
			br.direct(context.Background(), "POST", exImport, hq.ok("GET", "exchange/Branches/nodes/B1/export", nil))
			ids = append(ids, id)
		}
		br.srv.editWritten = nil
		br.restart()
		if err := ss.SetSetting(t.Context(), storage.SettingLockDate, ""); err != nil {
			t.Fatal(err)
		}
		if n, _ := br.status(); n != 4 {
			t.Fatalf("navbat: %d, kutilgan 4", n)
		}
		same, changed, day, dropped := ids[0], ids[1], ids[2], ids[3]
		br.edit("Purchase", changed, map[string]any{"amount": "900"})
		for _, deleted := range []bool{true, false} {
			br.ok("POST", "documents/Purchase/"+dropped+"/deletion-mark", map[string]any{"deleted": deleted})
		}
		for _, c := range []struct {
			what, id string
			body     map[string]any
			want     string
		}{
			{"özgarmagan", same, map[string]any{}, "200 <nil>"},
			{"özgartirilgan", changed, map[string]any{}, "409 approval_required"},
			{"boşqa kunga", day, map[string]any{"period": "2026-03-03T09:00:00Z"}, "409 approval_required"},
			{"navbatdan çiqarilgan", dropped, map[string]any{}, "409 approval_required"},
		} {
			code, r := br.call("POST", "documents/Purchase/"+c.id+"/post", c.body)
			br.is(c.what, fmt.Sprint(code, " ", r["code"]), c.want)
		}
		br.want("Purchase", same, "posted=true amount=5.00")
	})
}

// Töxtagan navbat hujjatlarni vaqtinça bekor qilgan: boşqa bazaga ular qoralama bölib ketmasin.
func TestExchange_QueueStopped(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		in := hq.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		out := hq.doc("CashOut", "4", "2026-01-05T09:00:00Z", true)
		send(hq, br)
		send(br, hq)
		br.killed(map[string]any{"from": jan1, "all": true}, false)
		for _, full := range []string{"", "?full=true"} {
			hq.ok("POST", "exchange/Branches/nodes/B1/import", br.ok("GET", "exchange/Branches/nodes/HQ/export"+full, nil))
			hq.want("CashIn", in, "posted=true amount=10.00")
			hq.want("CashOut", out, "posted=true amount=4.00")
			hq.is("markaz qoldig'i", hq.cash(), "6.00")
		}
		// Navbatdagi hujjat özgartirilsa yangi mazmuni ketadi, ataylab bekor qilingani esa bekor bölib ketadi.
		br.edit("CashOut", out, map[string]any{"amount": "5"})
		send(br, hq)
		hq.want("CashOut", out, "posted=true amount=5.00")
		br.is("davom etiş", br.goOn(map[string]any{}), "done=true pending=0")
		br.ok("POST", "documents/CashOut/"+out+"/unpost", nil)
		send(br, hq)
		hq.want("CashOut", out, "posted=false amount=5.00")
	})
}

// Kelişuvi şart hujjat navbatda özgartirilgan: kelişilmagan mazmun boşqa bazaga "ötkazilgan" bölib ketmaydi (O13).
func TestExchange_QueueStoppedApproval(t *testing.T) {
	hq, br := &repostEnv{t: t}, &repostEnv{t: t}
	hq.ts = testServerSQLiteReg(t, boundReg(t), nil, func(s *Server) { hq.srv = s })
	br.ts = testServerSQLiteReg(t, boundReg(t), nil, func(s *Server) { br.srv = s })
	pair(hq, br)
	b := boundEnv{t: t, base: br.ts.URL}
	var ids []string
	for range 2 {
		id := b.mk("5")
		b.approve(id)
		b.ok("POST", id, "/post", map[string]any{})
		ids = append(ids, id)
	}
	send(br, hq)
	br.killed(map[string]any{"from": jan1, "all": true}, false)
	br.edit("Purchase", ids[1], map[string]any{"amount": "900"})
	send(br, hq)
	hq.want("Purchase", ids[0], "posted=true amount=5.00")
	hq.want("Purchase", ids[1], "posted=false amount=900.00")
}

// Tahrir ketayotgan (vaqtinça bekor qilingan) hujjat xabarga oraliq holatda kirmaydi.
func TestExchange_EditInProgress(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		br.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		out := br.doc("CashOut", "4", "2026-01-05T09:00:00Z", true)
		for _, full := range []string{"?full=true", ""} {
			got := make(chan map[string]any, 1)
			br.srv.editPause = func() {
				br.srv.editPause = nil
				go func() {
					_, m := br.call("GET", "exchange/Branches/nodes/HQ/export"+full, nil)
					got <- m
				}()
				select {
				case m := <-got: // tahrirni kutmadi
					got <- m
				case <-time.After(300 * time.Millisecond):
				}
			}
			br.ok("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "6"}})
			objs, _ := (<-got)["objects"].([]any)
			seen := ""
			for _, o := range objs {
				if o := o.(map[string]any); o["id"] == out {
					f := o["fields"].(map[string]any)
					seen = fmt.Sprintf("posted=%v", f["posted"])
				}
			}
			br.is("xabarda "+full, seen, "posted=true")
		}
	})
}

// pair - ikkala bazani almaşuvga bog'laydi.
func pair(hq, br *repostEnv) {
	hq.t.Helper()
	hq.ok("PUT", "exchange/Branches/self", map[string]any{"code": "HQ", "title": "Markaz"})
	br.ok("PUT", "exchange/Branches/self", map[string]any{"code": "B1", "title": "Filial"})
	hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"title": "Filial"})
	br.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"title": "Markaz"})
}

// Baza xabar ortasida uzildi: dastur işlayveradi va baza qaytgaç hujjatlarni özi ötkazadi - eskisini ham, yangi kelganini ham.
func TestExchangeInterrupted_DatabaseDown(t *testing.T) {
	for name, tc := range map[string]struct {
		hook      func(*Server) *func()
		out, cash string
	}{
		"bekor qilingaç": {func(s *Server) *func() { return &s.editPause }, "posted=true amount=4.00", "6.00"},
		"yozilgaç":       {func(s *Server) *func() { return &s.editWritten }, "posted=true amount=6.00", "7.00"},
	} {
		t.Run(name, func(t *testing.T) {
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				hq.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
				out := hq.doc("CashOut", "4", "2026-01-05T09:00:00Z", true)
				send(hq, br)
				hq.ok("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "6"}})
				fresh := hq.doc("CashIn", "3", "2026-01-05T09:00:00Z", true)
				m := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
				var until time.Time
				real := br.srv.Store
				br.srv.Store = &flakyStore{Engine: real, SettingsStore: real.(storage.SettingsStore), ChangeLog: real.(storage.ChangeLog), down: func() bool { return time.Now().Before(until) }}
				*tc.hook(br.srv) = func() { until = time.Now().Add(300 * time.Millisecond) }
				br.call("POST", exImport, m)
				*tc.hook(br.srv) = nil
				br.want("CashOut", out, tc.out) // öqiş tiklaniş tugaşini kutadi (docgate.go)
				if name == "yozilgaç" {
					br.want("CashIn", fresh, "posted=true amount=3.00")
				}
				br.is("qoldiq", br.cash(), tc.cash)
				if n, failed := br.status(); n != 0 || len(failed) != 0 {
					t.Errorf("navbat: %d %v", n, failed)
				}
				br.srv.Store = real
				br.clean("baza qaytgaç")
				send(hq, br)
				br.want("CashOut", out, "posted=true amount=6.00")
				br.is("keyingi xabardan keyin", br.cash(), "7.00")
			})
		})
	}
}
