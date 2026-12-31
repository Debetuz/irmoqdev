package api

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
)

// Davrda ötkazilişi kerak, lekin ötkazilmay qolgan hujjat bor (O58): davr yopilmaydi. Aks holda oy u hujjatsiz hisoblanar,
// keyin uni ötkazişga yopiq davr töskinlik qilardi.

const unpostedDay = "2026-01-05T09:00:00Z"

// numberedOut - raqamli çiqim va oy yopiş hujjati bor sxema.
func numberedOut(fs fstest.MapFS) {
	repostJobFS(fs)
	f := fs["documents/cashout.yaml"]
	f.Data = append([]byte("numbering: {prefix: \"OUT-\"}\n"), f.Data...)
}

func (e *repostEnv) monthEnd(date string) (id string, code int, body map[string]any) {
	e.t.Helper()
	id = e.create("documents/MonthEnd", map[string]any{"header": map[string]any{"date": date}})
	code, body = e.call("POST", "documents/MonthEnd/"+id+"/post", map[string]any{})
	return id, code, body
}

// refused - yopiliş rad etildi, sababda şu hujjat bor va davr oçiq qoldi.
func (e *repostEnv) refused(what, doc string, code int, b map[string]any) {
	e.t.Helper()
	info, _ := b["info"].(map[string]any)
	d, _ := info["document"].(map[string]any)
	if code != http.StatusConflict || b["code"] != "unposted_in_period" || d["name"] != "CashOut" || d["id"] != doc || d["number"] == nil || d["date"] == nil {
		e.t.Errorf("%s: %d %v", what, code, b)
	}
	if l := e.lockDate(); l != "" {
		e.t.Errorf("%s: davr yopildi (%s)", what, l)
	}
}

// stuckOut - tiklaş ötkaza olmagan, navbatda qolgan çiqim: puli yetmaydi.
func (e *repostEnv) stuckOut() (in, out string) {
	e.t.Helper()
	in, out = e.doc("CashIn", "10", "2026-01-02T09:00:00Z", true), e.doc("CashOut", "4", unpostedDay, true)
	e.halfEdit062("CashOut", out, nil)
	e.ok("POST", "documents/CashIn/"+in+"/unpost", map[string]any{})
	e.restart()
	if n, failed := e.status(); n != 1 || len(failed) != 1 || e.broken() != "" {
		e.t.Fatalf("navbat qurilmadi: %d %v, belgi %q", n, failed, e.broken())
	}
	return in, out
}

func TestClosing_UnpostedInQueue(t *testing.T) {
	const jan = "2026-01-31T23:59:59Z"
	for name, solve := range map[string]func(e *repostEnv, in, out string){
		"ötkazildi": func(e *repostEnv, in, out string) {
			e.ok("POST", "documents/CashIn/"+in+"/post", map[string]any{})
			e.ok("POST", "documents/CashOut/"+out+"/post", map[string]any{})
		},
		"qayta ötkaziş": func(e *repostEnv, in, _ string) {
			e.ok("POST", "documents/CashIn/"+in+"/post", map[string]any{})
			e.ok("POST", "repost", map[string]any{"continue": true})
		},
		"öçirişga belgilandi": func(e *repostEnv, _, out string) {
			e.ok("POST", "documents/CashOut/"+out+"/deletion-mark", map[string]any{"deleted": true})
		},
		"keyingi oyga surildi": func(e *repostEnv, _, out string) {
			e.ok("PUT", "documents/CashOut/"+out, map[string]any{"header": map[string]any{"amount": "4", "date": "2026-02-01T00:00:00Z"}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			onRepostBasesWith(t, numberedOut, func(t *testing.T, e *repostEnv) {
				in, out := e.stuckOut()
				end, code, b := e.monthEnd(jan)
				e.refused("oy oxiri", out, code, b)
				solve(e, in, out)
				if code, b := e.call("POST", "documents/MonthEnd/"+end+"/post", map[string]any{}); code != 200 || e.lockDate() != "2026-01-31" {
					t.Errorf("hal qilingaç yopilmadi: %d %v", code, b)
				}
			})
		})
	}
}

// Yopilayotgan kun butunlay yopiladi: hujjat yopiliş soatidan keyin, lekin şu kunda bölsa ham töskinlik qiladi. Oldingi davrga
// navbat aloqasiz.
func TestClosing_UnpostedDay(t *testing.T) {
	onRepostBasesWith(t, numberedOut, func(t *testing.T, e *repostEnv) {
		_, out := e.stuckOut()
		_, code, b := e.monthEnd("2026-01-05T08:00:00Z")
		e.refused("öşa kun", out, code, b)
		if _, code, b := e.monthEnd("2026-01-04T23:59:59Z"); code != 200 {
			t.Errorf("oldingi kun: %d %v", code, b)
		}
	})
}

// Oddiy qoralama yopilişga xalaqit bermaydi: uni heç kim ötkazmagan.
func TestClosing_PlainDraft(t *testing.T) {
	onRepostBasesWith(t, numberedOut, func(t *testing.T, e *repostEnv) {
		e.doc("CashOut", "4", unpostedDay, false)
		if _, code, b := e.monthEnd("2026-01-31T23:59:59Z"); code != 200 {
			t.Errorf("%d %v", code, b)
		}
	})
}

// Navbatga hali tuşmagan yozuv (`unposted/`): hujjat vaqtinça bekor qilingan, uni boşqa server hali tiklayotgan bölişi mumkin.
func TestClosing_UnpostedRecord(t *testing.T) {
	onRepostBasesWith(t, numberedOut, func(t *testing.T, e *repostEnv) {
		e.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		out := e.doc("CashOut", "4", unpostedDay, true)
		e.halfEdit062("CashOut", out, nil)
		end, code, b := e.monthEnd("2026-01-31T23:59:59Z")
		e.refused("yozuv", out, code, b)
		e.restart()
		e.ok("POST", "documents/MonthEnd/"+end+"/post", map[string]any{})
	})
}

// Hujjat birinçi tekşiruvdan keyin bekor qilindi: tranzaksiya içidagi tekşiruv uni köradi.
func TestClosing_UnpostedMeanwhile(t *testing.T) {
	onRepostBasesWith(t, numberedOut, func(t *testing.T, e *repostEnv) {
		e.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		out := e.doc("CashOut", "4", unpostedDay, true)
		end := e.create("documents/MonthEnd", map[string]any{"header": map[string]any{"date": "2026-01-31T23:59:59Z"}})
		e.beforeTx(func() { e.halfEdit062("CashOut", out, nil) })
		code, b := e.call("POST", "documents/MonthEnd/"+end+"/post", map[string]any{})
		e.refused("orada", out, code, b)
	})
}

// Hujjatni köra olmaydigan foydalanuvçiga uning turi ham, raqami ham aytilmaydi.
func TestClosing_UnpostedHidden(t *testing.T) {
	onRepostBasesWith(t, numberedOut, func(t *testing.T, e *repostEnv) {
		_, out := e.stuckOut()
		end := e.create("documents/MonthEnd", map[string]any{"header": map[string]any{"date": "2026-01-31T23:59:59Z"}})
		_, err := posting.PostDocument(t.Context(), e.srv.reg(), e.srv.Store, posting.Input{Document: e.srv.reg().Documents["MonthEnd"], DocumentID: end,
			Period: time.Date(2026, 1, 31, 23, 59, 59, 0, time.UTC)})
		if err == nil {
			t.Fatal("davr yopildi")
		}
		number := e.get("CashOut", out)["number"].(string)
		for name, p := range map[string]*principal{
			"huquqsiz": {Name: "u", defs: []*metadata.RoleDef{{Name: "R"}}},
			"admin":    {Name: "a", Admin: true},
		} {
			c := e.srv.errorCause(t.Context(), p, err)
			seen := c.Info != nil && c.Info.Document != nil && c.Info.Document.ID == out
			if c.Code != "unposted_in_period" || seen != p.Admin || !p.Admin && (strings.Contains(c.Error, "CashOut") || strings.Contains(c.Error, number)) {
				t.Errorf("%s: %+v %+v", name, c, c.Info)
			}
		}
	})
}

// Oy yopiş hujjatining tahriri ham davrni qayta yopadi: şu orada (tekşiruvdan keyin) bekor qilingan hujjat Commit oldidan köriladi.
func TestClosing_EditUnpostedMeanwhile(t *testing.T) {
	pgOnly(t) // SQLite'da yozuvçi bitta: tahrir oçiq turganda hujjat bekor bölmaydi
	var srv *Server
	ts := testServerPostgresReg(t, repostReg(t, numberedOut), nil, func(s *Server) { srv = s })
	e := newRepostEnv(t, ts, srv)
	e.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
	out := e.doc("CashOut", "4", unpostedDay, true)
	end, code, b := e.monthEnd("2026-01-31T23:59:59Z")
	if code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	// Sanani administrator olib taşlagan: aks holda hujjatni bekor qilib bölmaydi.
	if err := srv.setJobSetting(t.Context(), storage.SettingLockDate, ""); err != nil {
		t.Fatal(err)
	}
	edit := func(note string) (int, map[string]any) {
		return e.call("POST", "documents/MonthEnd/"+end+"/repost", map[string]any{"header": map[string]any{"date": "2026-01-31T23:59:59Z", "note": note}})
	}
	steps, at := 0, 0
	srv.editTest.fault = func() error {
		if steps++; steps == at {
			e.halfEdit062("CashOut", out, nil)
		}
		return nil
	}
	if code, b := edit("a"); code != 200 {
		t.Fatalf("%d %v", code, b)
	}
	if err := srv.setJobSetting(t.Context(), storage.SettingLockDate, ""); err != nil {
		t.Fatal(err)
	}
	at, steps = steps, 0 // oxirgi amaldan keyin: skriptdan oldingi tekşiruv ötgan, Commit hali yöq
	code, b = edit("b")
	e.refused("tahrir", out, code, b)
	if h := e.get("MonthEnd", end); h["posted"] != true || h["note"] != "a" {
		t.Errorf("hujjat: %v", h)
	}
}
