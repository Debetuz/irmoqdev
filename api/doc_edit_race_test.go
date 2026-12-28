package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Ötkazilgan hujjat tahrirlanayotganda uni boşqasi özgartirdi (reja, O26). Tahrir orasiga heç kim kira olmaydi (0.63), undan
// oldin yozilgani esa versiya böyiça topiladi: tahrir rad etiladi va boşqaning yozganiga tegmaydi.
func TestEdit_ChangedMeanwhile(t *testing.T) {
	const jan2, jan5, jan7 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z", "2026-01-07T09:00:00Z"
	six := map[string]any{"header": map[string]any{"amount": "6"}}
	hooks := map[string]func(*Server) *func(){
		"bekor qilingaç": func(s *Server) *func() { return &s.editPause },
		"yozilgaç":       func(s *Server) *func() { return &s.editWritten },
	}

	// Ikkinçi serverda hujjat ötkazilganiça turibdi, demak oddiy saqlaş uni özgartirmaydi va tahrirga aralaşmaydi.
	for name, hook := range hooks {
		t.Run("ikkinçi server, "+name, func(t *testing.T) {
			onRepostBases(t, func(t *testing.T, e *repostEnv) {
				e.doc("CashIn", "10", jan2, true)
				out, peer := e.doc("CashOut", "4", jan5, true), e.peer()
				*hook(e.srv) = func() {
					if code, b := peer.call("PUT", "documents/CashOut/"+out, map[string]any{"header": map[string]any{"date": jan7}}); code != http.StatusConflict || b["code"] != "already_posted" {
						t.Errorf("ikkinçi server: %d %v", code, b)
					}
				}
				e.ok("POST", "documents/CashOut/"+out+"/repost", six)
				*hook(e.srv) = nil
				if got := e.get("CashOut", out)["date"]; got != jan5 {
					t.Errorf("begona sana tahrirga qöşilib ketdi: %v", got)
				}
				e.is("oxirida", e.posted("tahrir", out), "6.00")
			})
		})
	}

	// Tahrir hujjatni öqigandan keyin, tranzaksiyasidan oldin ikkinçi serverda bekor qilinib özgartirildi.
	for name, again := range map[string]bool{"qoralama qoldi": false, "qayta ötkazildi": true} {
		t.Run("öqilgandan keyin, "+name, func(t *testing.T) {
			onRepostBases(t, func(t *testing.T, e *repostEnv) {
				e.doc("CashIn", "10", jan2, true)
				out, peer, plain := e.doc("CashOut", "4", jan5, true), e.peer(), e.srv.Store
				e.mid(postgres.DocumentTable("CashOut"), out, func(read func()) {
					read()
					peer.ok("POST", "documents/CashOut/"+out+"/unpost", nil)
					peer.edit("CashOut", out, map[string]any{"date": jan7})
					if again {
						peer.ok("POST", "documents/CashOut/"+out+"/post", map[string]any{})
					}
				})
				code, b := e.call("POST", "documents/CashOut/"+out+"/repost", six)
				e.srv.Store = plain
				if code != http.StatusConflict || b["code"] != "stale_state" && b["code"] != "not_posted" {
					t.Errorf("javob: %d %v", code, b)
				}
				if got := e.get("CashOut", out)["date"]; got != jan7 {
					t.Errorf("ikkinçi serverda yozilgan sana yöqoldi: %v", got)
				}
				e.want("CashOut", out, fmt.Sprintf("posted=%v amount=4.00", again))
				e.clean("rad etilgaç")
			})
		})
	}

	withNote := func(fs fstest.MapFS) {
		f := fs["documents/cashout.yaml"]
		f.Data = []byte(strings.Replace(string(f.Data), "header:\n", "header:\n  - {name: note, type: string, length: 50, optional: true}\n", 1))
	}
	// Sörov tilidagi UPDATE ham tahrirga aralaşmaydi, boşqa hujjatlarga taʼsiri yöq.
	for name, hook := range hooks {
		t.Run("sörov tili, "+name, func(t *testing.T) {
			onRepostBasesWith(t, withNote, func(t *testing.T, e *repostEnv) {
				e.doc("CashIn", "10", jan2, true)
				out, other := e.doc("CashOut", "4", jan5, true), e.doc("CashOut", "1", jan5, false)
				type answer struct {
					code int
					body map[string]any
				}
				update := func(id string) chan answer {
					ch := make(chan answer, 1)
					go func() {
						code, b := callCtx(context.Background(), "POST", e.ts.URL+"/api/v1/query/exec", map[string]any{"query": "UPDATE Document.CashOut AS d SET note = 'begona' WHERE d.id = &I", "params": map[string]any{"I": id}})
						ch <- answer{code, b}
					}()
					return ch
				}
				var second chan answer
				*hook(e.srv) = func() {
					if a := <-update(out); a.code != http.StatusConflict || a.body["code"] != "already_posted" {
						t.Errorf("tahrirlanayotgan hujjat: %d %v", a.code, a.body)
					}
					second = update(other) // SQLite'da tahrir tugaşini kutadi
				}
				e.ok("POST", "documents/CashOut/"+out+"/repost", six)
				*hook(e.srv) = nil
				if second == nil {
					t.Fatal("tahrir kutilgan joyga yetmadi")
				}
				if a := <-second; a.code != http.StatusOK || a.body["affected"] != float64(1) {
					t.Errorf("boşqa hujjat: %d %v", a.code, a.body)
				}
				e.want("CashOut", out, "posted=true amount=6.00")
				if got := e.get("CashOut", out)["note"]; got == "begona" {
					t.Errorf("begona qiymat tahrirga qöşilib ketdi: %v", got)
				}
				if got := e.get("CashOut", other)["note"]; got != "begona" {
					t.Errorf("boşqa hujjat özgarmadi: %v", got)
				}
				e.clean("oxirida")
			})
		})
	}

	// Qulf tartibi: UPDATE avval qayta ötkazişdan himoyaga kiradi. Qayta ötkaziş paytida u kutib qolmaydi, darhol rad etiladi.
	t.Run("qayta ötkaziş paytida", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("CashIn", "10", jan2, true)
			draft := e.doc("CashOut", "4", jan5, false)
			update := map[string]any{"query": "UPDATE Document.CashOut SET amount = 5"}
			e.paused(map[string]any{"from": jan1, "all": true}, func() {
				if code, b := e.call("POST", "query/exec", update); code != http.StatusConflict || b["code"] != "repost_running" {
					t.Errorf("UPDATE: %d %v", code, b)
				}
			})
			if b := e.ok("POST", "query/exec", update); b["affected"] != float64(1) {
				t.Errorf("tugagaç: %v", b)
			}
			e.want("CashOut", draft, "posted=false amount=5.00")
		})
	})
}
