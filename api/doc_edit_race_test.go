package api

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

// Ötkazilgan hujjat tahrirlanayotganda (bekor qilingaç, ötkazilguniça) hujjatni boşqasi özgartirdi (reja, O26). Avval uning
// yozgani tahrirga jimgina qöşilib ötib ketardi: tahrirlagan odam körmagan sana yoki summa bilan.
func TestEdit_ChangedMeanwhile(t *testing.T) {
	const jan2, jan5, jan7 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z", "2026-01-07T09:00:00Z"
	six := map[string]any{"header": map[string]any{"amount": "6"}}

	// Ikkinçi server qulfni körmaydi: tahrir versiya böyiça rad etiladi, hujjat u yozganiça navbatda qoladi.
	for name, c := range map[string]struct {
		hook         func(*Server) *func()
		code, amount string
	}{
		"bekor qilingaç": {func(s *Server) *func() { return &s.editPause }, "stale_state", "4.00"},
		"yozilgaç":       {func(s *Server) *func() { return &s.editWritten }, "restore_changed", "6.00"},
	} {
		t.Run("ikkinçi server, "+name, func(t *testing.T) {
			onRepostBases(t, func(t *testing.T, e *repostEnv) {
				e.doc("CashIn", "10", jan2, true)
				out, peer := e.doc("CashOut", "4", jan5, true), e.peer()
				*c.hook(e.srv) = func() { peer.edit("CashOut", out, map[string]any{"date": jan7}) }
				code, b := e.call("POST", "documents/CashOut/"+out+"/repost", six)
				*c.hook(e.srv) = nil
				if info, _ := b["info"].(map[string]any); code != http.StatusConflict || b["code"] != c.code || info["unposted"] != true {
					t.Errorf("javob: %d %v", code, b)
				}
				if got := e.get("CashOut", out)["date"]; got != jan7 {
					t.Errorf("ikkinçi serverda yozilgan sana yöqoldi: %v", got)
				}
				e.changedQueued("CashOut", out, c.amount)
				e.is("davom etiş", e.goOn(map[string]any{}), "done=true pending=0")
				e.want("CashOut", out, "posted=true amount="+c.amount)
			})
		})
	}

	withNote := func(fs fstest.MapFS) {
		f := fs["documents/cashout.yaml"]
		f.Data = []byte(strings.Replace(string(f.Data), "header:\n", "header:\n  - {name: note, type: string, length: 50, optional: true}\n", 1))
	}
	// Şu serverda sörov tilidagi UPDATE tahrirlanayotgan hujjatni DELETE kabi rad etadi, boşqa hujjatlarga taʼsiri yöq.
	for name, hook := range map[string]func(*Server) *func(){
		"bekor qilingaç": func(s *Server) *func() { return &s.editPause },
		"yozilgaç":       func(s *Server) *func() { return &s.editWritten },
	} {
		t.Run("sörov tili, "+name, func(t *testing.T) {
			onRepostBasesWith(t, withNote, func(t *testing.T, e *repostEnv) {
				e.doc("CashIn", "10", jan2, true)
				out, other := e.doc("CashOut", "4", jan5, true), e.doc("CashOut", "1", jan5, false)
				update := func(id string) (int, map[string]any) {
					return e.call("POST", "query/exec", map[string]any{"query": "UPDATE Document.CashOut AS d SET note = 'begona' WHERE d.id = &I", "params": map[string]any{"I": id}})
				}
				fired := false
				*hook(e.srv) = func() {
					fired = true
					if code, b := update(out); code != http.StatusConflict || b["code"] != "document_busy" {
						t.Errorf("tahrirlanayotgan hujjat: %d %v", code, b)
					}
					if code, b := update(other); code != http.StatusOK || b["affected"] != float64(1) {
						t.Errorf("boşqa hujjat: %d %v", code, b)
					}
				}
				e.ok("POST", "documents/CashOut/"+out+"/repost", six)
				*hook(e.srv) = nil
				if !fired {
					t.Fatal("tahrir kutilgan joyga yetmadi")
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
