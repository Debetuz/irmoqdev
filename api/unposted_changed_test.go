package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
)

// peer - öşa bazaga ulangan ikkinçi server.
func (e *repostEnv) peer() *repostEnv {
	e.t.Helper()
	srv := NewServer(e.srv.reg(), e.srv.Store)
	ts := httptest.NewServer(srv.Routes())
	e.t.Cleanup(ts.Close)
	return &repostEnv{t: e.t, ts: ts, srv: srv, item: e.item}
}

// changedQueued - hujjat xodim yozganiça navbatda, sababi körinadi.
func (e *repostEnv) changedQueued(name, id, amount string) {
	e.t.Helper()
	e.want(name, id, "posted=false amount="+amount)
	if n, failed := e.status(); n != 1 || len(failed) != 1 || failed[0] != "restore_changed "+id {
		e.t.Errorf("navbat: %d %v, kutilgan restore_changed", n, failed)
	}
	e.clean("navbatga tuşgaç")
}

// Tiklaş xodimning keyin yozganini almaştirmaydi (tekşiruv 5-topilmasi). Avval birinçi server tahrir ortasida öçsa, ikkinçi
// serverdagi xodim qoralamaga yozganini keyingi işga tuşiş eski mazmun bilan almaştirib ötkazardi.
func TestUnposted_ChangedMeanwhile(t *testing.T) {
	const jan2, jan5, jan7 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z", "2026-01-07T09:00:00Z"
	hooks := map[string]func(*Server) *func(){
		"bekor qilingaç": func(s *Server) *func() { return &s.editPause },
		"yozilgaç":       func(s *Server) *func() { return &s.editWritten },
	}
	for name, hook := range hooks {
		// killed - birinçi server tahrir ortasida öçdi; peer işlayapti.
		killed := func(e *repostEnv) (out string, peer *repostEnv) {
			e.doc("CashIn", "10", jan2, true)
			out, peer = e.doc("CashOut", "4", jan5, true), e.peer()
			*hook(e.srv) = runtime.Goexit
			e.direct(context.Background(), "POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "6"}})
			if e.get("CashOut", out)["posted"] != false {
				e.t.Fatal("tahrir uzilmadi")
			}
			return out, peer
		}
		t.Run("tahrirlandi, "+name, func(t *testing.T) {
			onRepostBases(t, func(t *testing.T, e *repostEnv) {
				out, peer := killed(e)
				peer.edit("CashOut", out, map[string]any{"amount": "7"})
				e.restart()
				e.changedQueued("CashOut", out, "7.00")
				e.is("davom etiş", e.goOn(map[string]any{}), "done=true pending=0")
				e.want("CashOut", out, "posted=true amount=7.00")
				e.is("qoldiq", e.cash(), "3.00")
			})
		})
		t.Run("ötkazilib, ataylab bekor qilindi, "+name, func(t *testing.T) {
			onRepostBases(t, func(t *testing.T, e *repostEnv) {
				out, peer := killed(e)
				peer.edit("CashOut", out, map[string]any{"amount": "7"})
				peer.ok("POST", "documents/CashOut/"+out+"/post", map[string]any{})
				peer.ok("POST", "documents/CashOut/"+out+"/unpost", nil)
				e.restart()
				e.want("CashOut", out, "posted=false amount=7.00")
				if n, failed := e.status(); n != 0 {
					t.Errorf("ataylab bekor qilingan hujjat navbatda: %d %v", n, failed)
				}
			})
		})
		t.Run("belgilandi va belgi olindi, "+name, func(t *testing.T) {
			onRepostBases(t, func(t *testing.T, e *repostEnv) {
				out, peer := killed(e)
				before := e.amount("CashOut", out)
				for _, mark := range []bool{true, false} {
					peer.ok("POST", "documents/CashOut/"+out+"/deletion-mark", map[string]any{"deleted": mark})
				}
				e.restart()
				e.want("CashOut", out, before)
				if n, _ := e.status(); n != 0 {
					t.Errorf("navbat: %d", n)
				}
			})
		})
	}

	// Birinçi server qayta işga tuşmadi: işlab turgani hujjatni biroz vaqtdan keyin özi tiklaydi, ketayotgan amalga tegmaydi.
	t.Run("ikkinçi server tiklaydi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("CashIn", "10", jan2, true)
			var ids []string
			for _, amount := range []string{"4", "3"} {
				id := e.doc("CashOut", amount, jan5, true)
				e.srv.editPause = runtime.Goexit
				e.direct(context.Background(), "POST", "documents/CashOut/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "1"}})
				ids = append(ids, id)
			}
			peer := e.peer()
			peer.srv.sweepUnposted(context.Background(), unpostedStale, t.Logf)
			if n := len(e.leftovers()); n != 2 {
				t.Errorf("hali ketayotgan bölişi mumkin bölgan amalga tegildi: %d", n)
			}
			free, err := peer.srv.docs.edit(ids[1]) // şu serverning özida tahrir ketmoqda
			if err != nil {
				t.Fatal(err)
			}
			peer.srv.sweepUnposted(context.Background(), 0, t.Logf)
			free()
			peer.want("CashOut", ids[0], "posted=true amount=4.00")
			peer.want("CashOut", ids[1], "posted=false amount=3.00")
			peer.edit("CashOut", ids[1], map[string]any{"amount": "2"})
			peer.srv.sweepUnposted(context.Background(), 0, t.Logf)
			peer.changedQueued("CashOut", ids[1], "2.00")
		})
	})

	// Server öçmagan: orada ikkinçi serverda sana özgartirilgan. Tahrir yozilmaydi, eski mazmun ham uning ustiga qaytarilmaydi.
	t.Run("tahrir rad etildi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("CashIn", "10", jan2, true)
			out, peer := e.doc("CashOut", "4", jan5, true), e.peer()
			e.srv.editPause = func() { peer.edit("CashOut", out, map[string]any{"date": jan7}) }
			code, b := e.call("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "60"}})
			e.srv.editPause = nil
			if info, _ := b["info"].(map[string]any); code != http.StatusConflict || b["code"] != "stale_state" || info["unposted"] != true {
				t.Errorf("javob: %d %v", code, b)
			}
			e.is("sana", fmt.Sprint(e.get("CashOut", out)["date"]), jan7)
			e.changedQueued("CashOut", out, "4.00")
		})
	})

	// Ikkinçi server hujjatni tiklab bölgan, undagi xodim esa öz tahririni boşlagan: birinçisining tiklaşi unga tegmaydi.
	t.Run("boşqa tahrir ketmoqda", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("CashIn", "10", jan2, true)
			out, peer := e.doc("CashOut", "4", jan5, true), e.peer()
			peer.srv.editPause = runtime.Goexit
			e.srv.editPause = func() {
				peer.srv.RestoreUnposted(t.Context(), t.Logf)
				peer.direct(context.Background(), "POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "5"}})
			}
			code, b := e.call("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "60"}})
			if code < 400 {
				t.Errorf("javob: %d %v", code, b)
			}
			if n := len(e.leftovers()); n != 1 || e.get("CashOut", out)["posted"] != false {
				t.Errorf("begona tahrir yozuviga tegildi: %d ta, %s", n, e.amount("CashOut", out))
			}
		})
	})
}

// Almaşuvdan kelgan, hali ötkazilmagan hujjatni ikkinçi serverdagi xodim özgartirdi: u kelişuvsiz ötmaydi va yöqolmaydi.
func TestUnposted_AcceptedChanged(t *testing.T) {
	for name, start := range map[string]func(*testing.T, func(*Server)) *httptest.Server{
		"SQLite": func(t *testing.T, mod func(*Server)) *httptest.Server {
			return testServerSQLiteReg(t, boundReg(t), nil, mod)
		},
		"PostgreSQL": func(t *testing.T, mod func(*Server)) *httptest.Server {
			return testServerPostgresReg(t, boundReg(t), nil, mod)
		},
	} {
		for _, killed := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, server öçdi=%v", name, killed), func(t *testing.T) {
				hq, br := &repostEnv{t: t}, &repostEnv{t: t}
				hq.ts = testServerSQLiteReg(t, boundReg(t), nil, func(s *Server) { hq.srv = s })
				br.ts = start(t, func(s *Server) { br.srv = s })
				pair(hq, br)
				b, peer := boundEnv{t: t, base: hq.ts.URL}, br.peer()
				id := b.mk("5")
				b.approve(id)
				b.ok("POST", id, "/post", map[string]any{})
				br.srv.editWritten = func() {
					peer.edit("Purchase", id, map[string]any{"amount": "900"})
					if killed {
						runtime.Goexit()
					}
				}
				br.direct(context.Background(), "POST", exImport, hq.ok("GET", "exchange/Branches/nodes/B1/export", nil))
				br.srv.editWritten = nil
				if killed {
					br.restart()
				}
				br.changedQueued("Purchase", id, "900.00")
				if got := br.goOn(map[string]any{}); got != "done=false pending=1 approval_required "+id {
					t.Errorf("davom etiş: %s", got)
				}
				br.want("Purchase", id, "posted=false amount=900.00")
				// Şu bazada kelişilgaç ötadi.
				boundEnv{t: t, base: br.ts.URL}.approve(id)
				br.is("kelişilgaç", br.goOn(map[string]any{}), "done=true pending=0")
				br.want("Purchase", id, "posted=true amount=900.00")
			})
		}
	}
}
