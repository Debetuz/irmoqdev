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

// Izsiz navbat faqat kelişuviga tegilmagan (yoki şu bazada kelişuvi bölmagan) hujjatni ötkazadi. Hujjatni qölda ötkaziş ham
// «Davom etiş» bilan bir xil javob beradi (O25).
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
			hand   string // qölda bu navbatlarda baribir rad etiladi: ötkazilgan mazmun nomaʼlum, şu bazadagi kelişuv kerak (O25)
		}{
			{"tegilmagan", func(string) {}, "100.00", "", "0.61"},
			{"özgarişsiz saqlangan", func(id string) { e.ok("PUT", id, "", M{"header": M{"amount": "100"}}) }, "100.00", "", ""},
			{"kelişuvi bölmagan", func(id string) {
				if err := ss.SetSetting(t.Context(), approvalKey("Purchase", id), ""); err != nil {
					t.Fatal(err)
				}
			}, "100.00", "", "0.61 0.62"},
			{"tahrir, qayta yuborilmagan", edit, "900.00", "approval_", ""},
			{"tahrir, kutilmoqda", func(id string) { edit(id); submit(id) }, "900.00", "approval_required", ""},
			{"tahrir, rad etilgan", func(id string) {
				edit(id)
				submit(id)
				e.ok("POST", id, "/approval/decide", M{"decision": "reject", "comment": "yöq"})
			}, "900.00", "approval_required", ""},
			{"tahrir, qayta kelişilgan", func(id string) { edit(id); e.approve(id) }, "900.00", "", ""},
		}
		for i := range 4 {
			old, manual := i%2 == 0, i > 1
			for _, c := range cases {
				t.Run(map[bool]string{true: "0.61 kelişuvi, ", false: "0.62 kelişuvi, "}[old]+map[bool]string{true: "qölda, "}[manual]+c.name, func(t *testing.T) {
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
					var b, f M
					if manual {
						_, b = rbacCall(t, "POST", ts.URL+"/api/v1/documents/Purchase/"+id+"/post", "", M{})
						f = b
					} else {
						b = repostCall(t, ts, M{"continue": true})
						f, _ = b["failed"].(M)
					}
					want := c.code
					if manual && strings.Contains(c.hand, map[bool]string{true: "0.61", false: "0.62"}[old]) {
						want = "approval_"
					}
					code, _ := f["code"].(string)
					if h := e.header(id); h["posted"] != (want == "") || h["amount"] != c.amount || (code == "") != (want == "") || !strings.HasPrefix(code, want) {
						t.Errorf("posted=%v amount=%v, javob %v (kutilgan %q)", h["posted"], h["amount"], b, want)
					}
				})
			}
		}
	})
}

// Mazmunni özgartirmagan yozuv izsiz eski kelişuvni bekor qilmaydi, özgartirgani esa bekor qiladi.
func TestApproval_OldKept(t *testing.T) {
	type M = map[string]any
	oldBases(t, func(t *testing.T, e boundEnv, ts *httptest.Server, srv *Server) {
		query := func(t *testing.T, q string) {
			t.Helper()
			if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/query/exec", "", M{"query": q}); code != 200 || b["affected"] != float64(1) {
				t.Fatalf("%s: %d %v", q, code, b)
			}
		}
		hq := boundEnv{t: t, base: testServerSQLiteReg(t, boundReg(t), nil, nil).URL}
		H, B := hq.base+"/api/v1/exchange/Branches", e.base+"/api/v1/exchange/Branches"
		exDo(t, "hq self", "PUT", H+"/self", M{"code": "HQ"})
		exDo(t, "br self", "PUT", B+"/self", M{"code": "B1"})
		exDo(t, "hq node", "PUT", H+"/nodes/B1", M{"title": "Filial", "url": e.base}, 201)
		exDo(t, "br node", "PUT", B+"/nodes/HQ", M{"title": "Markaz"}, 201)
		sync := func() { exDo(t, "sync", "POST", H+"/nodes/B1/sync", M{}) }

		optional := func(t *testing.T) (boundEnv, string) {
			ask := boundEnv{t: t, base: e.base, doc: "Ask"}
			id := ask.mk("100.00")
			ask.ok("PUT", id, "", M{"header": M{"title": id}}) // sörov tili hujjatni şu nom bilan topadi
			ask.approve(id)
			return ask, id
		}
		posted := func(t *testing.T) (boundEnv, string) {
			e := boundEnv{t: t, base: e.base}
			id := e.mk("100.00")
			e.approve(id)
			e.ok("POST", id, "/post", M{})
			return e, id
		}
		received := func(t *testing.T) (boundEnv, string) { // almaşuvdan ötkazilgan holda kelgan, şu bazada ham kelişilgan
			id := hq.mk("100.00")
			hq.approve(id)
			hq.ok("POST", id, "/post", M{})
			sync()
			if err := srv.saveApproval(t.Context(), "Purchase", id, &approvalState{Round: 1, Status: "approved", Steps: []approvalStep{}}); err != nil {
				t.Fatal(err)
			}
			return boundEnv{t: t, base: e.base}, id
		}
		for _, c := range []struct {
			name    string
			mk      func(t *testing.T) (boundEnv, string)
			act     func(t *testing.T, e boundEnv, id string)
			status  string
			changed bool
		}{
			{"ixtiyoriy, özgarişsiz", optional, func(t *testing.T, e boundEnv, id string) {
				e.ok("PUT", id, "", M{"header": M{"amount": "100"}})
				e.ok("PUT", id, "", M{"header": M{"title": id}})
			}, "approved", false},
			{"ixtiyoriy, özgargan", optional, func(t *testing.T, e boundEnv, id string) {
				e.ok("PUT", id, "", M{"header": M{"amount": "101"}})
			}, "", true},
			{"ixtiyoriy, sörov tili, özgarişsiz", optional, func(t *testing.T, e boundEnv, id string) {
				query(t, "UPDATE Document.Ask SET amount = 100 WHERE title = '"+id+"'")
			}, "approved", false},
			{"ixtiyoriy, sörov tili, özgargan", optional, func(t *testing.T, e boundEnv, id string) {
				query(t, "UPDATE Document.Ask SET amount = 101 WHERE title = '"+id+"'")
			}, "", true},
			{"ötkazilgan, özgarişsiz qayta ötkaziş", posted, func(t *testing.T, e boundEnv, id string) {
				e.ok("POST", id, "/repost", M{"header": M{"amount": "100"}})
			}, "approved", false},
			{"almaşuv, özgarişsiz", received, func(t *testing.T, e boundEnv, id string) {
				hq.ok("POST", id, "/repost", M{"header": M{"date": "2026-12-01T11:00:00Z"}}) // kun içidagi vaqt izga kirmaydi
				sync()
				if h := e.header(id); h["posted"] != true || h["date"] != "2026-12-01T11:00:00Z" {
					t.Fatalf("almaşuv: %v", h)
				}
			}, "approved", false},
			{"almaşuv, özgargan", received, func(t *testing.T, e boundEnv, id string) {
				hq.ok("POST", id, "/unpost", M{})
				hq.ok("PUT", id, "", M{"header": M{"amount": "101"}})
				hq.approve(id)
				hq.ok("POST", id, "/post", M{})
				sync()
				if h := e.header(id); h["posted"] != true || h["amount"] != "101.00" {
					t.Fatalf("almaşuv: %v", h)
				}
			}, "", true},
		} {
			t.Run(c.name, func(t *testing.T) {
				e, id := c.mk(t)
				doc := "Purchase"
				if e.doc != "" {
					doc = e.doc
				}
				e.printless(srv, doc, id)
				if b := e.ok("GET", id, "/approval", nil); b["status"] != "approved" {
					t.Fatalf("boşlanğiç holat: %v", b)
				}
				c.act(t, e, id)
				if b := e.ok("GET", id, "/approval", nil); b["status"] != c.status || b["changed"] != c.changed {
					t.Errorf("holat %v, changed %v (kutilgan %q, %v)", b["status"], b["changed"], c.status, c.changed)
				}
			})
		}
		t.Run("ixtiyoriy, kutilmoqda, özgarişsiz", func(t *testing.T) {
			ask := boundEnv{t: t, base: e.base, doc: "Ask"}
			id := ask.mk("100.00")
			ask.ok("POST", id, "/approval/submit", M{})
			ask.printless(srv, "Ask", id)
			ask.ok("PUT", id, "", M{"header": M{"amount": "100"}})
			if b := ask.ok("POST", id, "/approval/decide", M{"decision": "approve"}); b["status"] != "approved" {
				t.Errorf("qaror: %v", b)
			}
		})
		// Kelişuvi şart, hali ötkazilmagan hujjat avvalgidek qayta yuboriladi: eski kelişuv nimaga berilgani nomaʼlum.
		t.Run("kelişuvi şart qoralama", func(t *testing.T) {
			e := boundEnv{t: t, base: e.base}
			id := e.mk("100.00")
			e.approve(id)
			e.printless(srv, "Purchase", id)
			e.ok("PUT", id, "", M{"header": M{"amount": "100"}})
			code, b := e.call("POST", id, "/post", M{})
			e.refused(id, code, b, "approval_required", false, "100.00")
		})
	})
}
