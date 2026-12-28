package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// 0.61 dan qolgan navbat va kelişuv (mazmun izi yöq) 0.62 da.

func oldBases(t *testing.T, run func(t *testing.T, e boundEnv, ts *httptest.Server, srv *Server)) {
	for name, open := range map[string]boundOpen{"SQLite": testServerSQLiteReg, "PostgreSQL": testServerPostgresReg} {
		t.Run(name, func(t *testing.T) {
			var srv *Server
			ts := open(t, boundReg(t), nil, func(s *Server) { srv = s })
			run(t, boundEnv{t: t, base: ts.URL}, ts, srv)
		})
	}
}

// printless - kelişuvni 0.61 yozgandek qiladi: izi yöq.
func (e boundEnv) printless(srv *Server, doc, id string) {
	e.t.Helper()
	st, err := srv.loadApproval(e.t.Context(), doc, id)
	if err == nil {
		st.Print = ""
		err = srv.saveApproval(e.t.Context(), doc, id, st)
	}
	if err != nil {
		e.t.Fatal(err)
	}
}

// Izsiz navbat faqat kelişuviga tegilmagan (yoki şu bazada kelişuvi bölmagan) hujjatni ötkazadi.
func TestApproval_OldQueue(t *testing.T) {
	type M = map[string]any
	oldBases(t, func(t *testing.T, e boundEnv, ts *httptest.Server, srv *Server) {
		ss := srv.Store.(storage.SettingsStore)
		edit := func(id string) { e.ok("PUT", id, "", M{"header": M{"amount": "900.00"}}) }
		submit := func(id string) { e.ok("POST", id, "/approval/submit", M{}) }
		cases := []struct {
			name   string
			act    func(id string)
			amount string
			code   string // "" - ötişi kerak
		}{
			{"tegilmagan", func(string) {}, "100.00", ""},
			{"kelişuvi bölmagan", func(id string) {
				if err := ss.SetSetting(t.Context(), approvalKey("Purchase", id), ""); err != nil {
					t.Fatal(err)
				}
			}, "100.00", ""},
			{"tahrir, qayta yuborilmagan", edit, "900.00", "approval_"},
			{"tahrir, kutilmoqda", func(id string) { edit(id); submit(id) }, "900.00", "approval_required"},
			{"tahrir, rad etilgan", func(id string) {
				edit(id)
				submit(id)
				e.ok("POST", id, "/approval/decide", M{"decision": "reject", "comment": "yöq"})
			}, "900.00", "approval_required"},
			{"tahrir, qayta kelişilgan", func(id string) { edit(id); e.approve(id) }, "900.00", ""},
		}
		for _, old := range []bool{true, false} {
			for _, c := range cases {
				t.Run(map[bool]string{true: "0.61 kelişuvi, ", false: "0.62 kelişuvi, "}[old]+c.name, func(t *testing.T) {
					e := e
					e.t = t
					id := e.mk("100.00")
					e.approve(id)
					e.ok("POST", id, "/post", M{})
					if old {
						e.printless(srv, "Purchase", id)
					}
					stopQueue(t, nil, srv, []queueItem{{"Purchase", id, boundDate}})
					defer func() { _ = ss.SetSetting(context.Background(), settingRepostQueue, "") }()
					c.act(id)
					b := repostCall(t, ts, M{"continue": true})
					f, _ := b["failed"].(M)
					code, _ := f["code"].(string)
					if h := e.header(id); h["posted"] != (c.code == "") || h["amount"] != c.amount || (code == "") != (c.code == "") || !strings.HasPrefix(code, c.code) {
						t.Errorf("posted=%v amount=%v, javob %v (kutilgan %q)", h["posted"], h["amount"], b, c.code)
					}
				})
			}
		}
	})
}
