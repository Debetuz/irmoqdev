package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/posting"
	"github.com/Debetuz/irmoqdev/storage"
)

// Sanagaça tiklaş yarmida töxtadi va hujjatlar özgardi (0.62). Davom ettiriş çegaradan keyingi hujjatlarni körmaydi, şuning
// uçun avval jami qoldiq jimgina manfiy bölib qolardi: Codex 6-qism, 1-topilma.

const jan1, jan31 = "2026-01-01T00:00:00Z", "2026-01-31"

// killed - qayta ötkaziş hujjatlar bekor qilingaç uzildi (dastur öçirildi) va dastur qayta işga tuşdi. legacy - navbat 0.62
// gaça yozilgan: unda hujjat sanasi yöq.
func (e *repostEnv) killed(body map[string]any, legacy bool) {
	e.t.Helper()
	e.srv.RepostPause = runtime.Goexit
	e.direct(context.Background(), "POST", "repost", body)
	e.restart()
	ss := e.srv.Store.(storage.SettingsStore)
	v, _, err := ss.Setting(context.Background(), settingRepostQueue)
	if err != nil || v == "" {
		e.t.Fatalf("navbat saqlanmagan: %q %v", v, err)
	}
	if !legacy {
		return
	}
	var q map[string]any
	if err := json.Unmarshal([]byte(v), &q); err != nil {
		e.t.Fatal(err)
	}
	for _, it := range q["items"].([]any) {
		delete(it.(map[string]any), "date")
	}
	b, _ := json.Marshal(q)
	if err := ss.SetSetting(context.Background(), settingRepostQueue, string(b)); err != nil {
		e.t.Fatal(err)
	}
}

func (e *repostEnv) edit(name, id string, header map[string]any) {
	e.t.Helper()
	if code, b := e.call("PUT", "documents/"+name+"/"+id, map[string]any{"header": header}); code != http.StatusNoContent {
		e.t.Fatalf("tahrir: %d %v", code, b)
	}
}

// goOn - davom ettiriş; natija: "done=... pending=... kod hujjat ...".
func (e *repostEnv) goOn(body map[string]any) string {
	e.t.Helper()
	body["continue"] = true
	code, b := e.call("POST", "repost", body)
	if code != 200 {
		e.t.Fatalf("davom etiş: %d %v", code, b)
	}
	out := fmt.Sprintf("done=%v pending=%v", b["done"], b["pending"])
	failed, _ := b["failed_list"].([]any)
	for _, f := range failed {
		f := f.(map[string]any)
		out += fmt.Sprintf(" %v %v", f["code"], f["id"])
	}
	return out
}

func (e *repostEnv) is(what, got, want string) {
	e.t.Helper()
	if got != want {
		e.t.Errorf("%s: %s, kutilgan %s", what, got, want)
	}
}

func TestRepostToDate_Stopped(t *testing.T) {
	const jan2, jan5, feb10, feb15 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z", "2026-02-10T09:00:00Z", "2026-02-15T09:00:00Z"
	january := func() map[string]any { return map[string]any{"from": jan1, "to": jan31, "all": true} }
	type docs struct{ in, out, feb string }
	start := func(e *repostEnv) docs {
		return docs{in: e.doc("CashIn", "10", jan2, true), out: e.doc("CashOut", "4", jan5, true), feb: e.doc("CashOut", "5", feb10, true)}
	}

	// Yanvar çiqimi navbat turganda fevralga köçirildi va oşirildi.
	for name, legacy := range map[string]bool{"köçirildi, eski navbat": true, "köçirildi": false} {
		t.Run(name, func(t *testing.T) {
			onRepostBases(t, func(t *testing.T, e *repostEnv) {
				d := start(e)
				e.killed(january(), legacy)
				e.edit("CashOut", d.out, map[string]any{"amount": "8", "date": feb15})
				e.is("davom etiş", e.goOn(map[string]any{}), "done=false pending=1 repost_beyond "+d.out)
				e.want("CashOut", d.out, "posted=false amount=8.00")
				e.is("sana", fmt.Sprint(e.get("CashOut", d.out)["date"]), feb15)
				e.is("qoldiq", e.cash(), "5.00")
				if n, failed := e.status(); n != 1 || len(failed) != 1 || failed[0] != "repost_beyond "+d.out {
					t.Errorf("holat: %d %v", n, failed)
				}

				// Çegara uzaytirildi: endi haqiqiy sabab körinadi, tuzatilgaç hujjat öz sanasida ötadi.
				e.is("uzaytirildi", e.goOn(map[string]any{"to": "2026-02-28"}), "done=false pending=1 insufficient_stock "+d.out)
				e.is("qoldiq", e.cash(), "5.00")
				e.edit("CashOut", d.out, map[string]any{"amount": "5"})
				e.is("tuzatildi", e.goOn(map[string]any{}), "done=true pending=0")
				e.want("CashOut", d.out, "posted=true amount=5.00")
				e.is("sana", fmt.Sprint(e.get("CashOut", d.out)["date"]), feb15)
				e.is("davr", e.period("cash", d.out), feb15)
				e.is("qoldiq", e.cash(), "0.00")
			})
		})
	}

	// Sana özgarmagan, lekin yanvardagi summa fevral hujjati bilan birga qoldiqdan oşadi.
	t.Run("summa oşirildi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			d := start(e)
			e.killed(january(), false)
			e.edit("CashOut", d.out, map[string]any{"amount": "8"})
			e.is("davom etiş", e.goOn(map[string]any{}), "done=false pending=1 insufficient_stock "+d.out)
			e.is("qoldiq", e.cash(), "5.00")
			e.edit("CashOut", d.out, map[string]any{"amount": "4"})
			e.is("tuzatildi", e.goOn(map[string]any{}), "done=true pending=0")
			e.is("qoldiq", e.cash(), "1.00")
		})
	})

	t.Run("keyingi davrda yangi çiqim", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			d := start(e)
			e.killed(january(), false)
			if code, b := e.call("POST", "documents/CashIn/"+d.in+"/post", map[string]any{}); code != 200 {
				t.Fatalf("kirim qölda: %d %v", code, b)
			}
			e.doc("CashOut", "5", feb15, true)
			e.is("davom etiş", e.goOn(map[string]any{}), "done=false pending=1 insufficient_stock "+d.out)
			e.is("qoldiq", e.cash(), "0.00")
		})
	})

	// Kirim kamaytirildi: yanvarning özida yetadi, fevral çiqimi esa ortiqça bölib qoldi.
	t.Run("kirim kamaytirildi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			d := start(e)
			e.killed(january(), false)
			e.edit("CashIn", d.in, map[string]any{"amount": "3"})
			e.edit("CashOut", d.out, map[string]any{"amount": "2"})
			e.is("davom etiş", e.goOn(map[string]any{}), fmt.Sprintf("done=false pending=2 insufficient_stock %s insufficient_stock %s", d.in, d.out))
			// Çegarasiz davom etiş qoldiqdan oşgan fevral hujjatini topadi.
			e.is("oxirigaça", e.goOn(map[string]any{"to": ""}), "done=false pending=1 insufficient_stock "+d.feb)
			e.is("qoldiq", e.cash(), "1.00")
		})
	})

	// Dastur oxirgi hujjat ötgaç, jami qoldiq tekşirilişidan oldin öçirildi.
	t.Run("tekşiruvdan oldin öçirildi", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			d := start(e)
			e.killed(january(), false)
			e.edit("CashOut", d.out, map[string]any{"amount": "8"})
			e.killed(map[string]any{"continue": true}, false) // tekşiriladiganlar röyxatini dasturning özi yozadi
			to, _ := time.Parse(time.DateOnly, "2026-02-01")
			for _, x := range [][2]string{{"CashIn", d.in}, {"CashOut", d.out}} {
				doc := e.srv.reg().Documents[x[0]]
				h, sections, err := e.srv.fetchDocument(t.Context(), doc, x[1])
				if err != nil {
					t.Fatal(err)
				}
				day := docDateOf(h.Fields)
				if _, err := posting.PostDocument(t.Context(), e.srv.reg(), e.srv.Store, posting.Input{Document: doc, DocumentID: x[1], Period: day, Header: h.Fields, Sections: sections, BalancesUpTo: &to}); err != nil {
					t.Fatal(err)
				}
			}
			if err := e.srv.Store.(storage.SettingsStore).SetSetting(t.Context(), settingRepostQueue, `{"from":"`+jan1+`","to":"2026-01-31T23:59:59Z","all":true,"items":[]}`); err != nil {
				t.Fatal(err)
			}
			e.is("boşlanğiç qoldiq", e.cash(), "-3.00")
			e.restart()
			e.is("qoldiq", e.cash(), "5.00")
			if n, failed := e.status(); n != 1 || len(failed) != 1 || failed[0] != "insufficient_stock "+d.out {
				t.Errorf("holat: %d %v", n, failed)
			}
		})
	})

	// Çegarani faqat uzaytiriş mumkin; keyinga köçgan hujjat undan oldingilarining buzilgan sana belgisini surmaydi.
	t.Run("belgi va çegara", func(t *testing.T) {
		onRepostBases(t, func(t *testing.T, e *repostEnv) {
			e.doc("Receipt", "10", jan2, true)
			jan := e.doc("Sale", "3", jan5, true)
			feb := e.doc("Sale", "2", feb10, true)
			e.killed(map[string]any{"from": jan1, "to": jan31}, false)
			e.edit("Sale", jan, map[string]any{"date": feb15})
			if code, b := e.call("POST", "repost", map[string]any{"continue": true, "to": "2026-01-20"}); code != 400 {
				t.Errorf("çegara qisqartirildi: %d %v", code, b)
			}
			e.is("davom etiş", e.goOn(map[string]any{}), "done=false pending=1 repost_beyond "+jan)
			if at, err := time.Parse(time.RFC3339Nano, e.broken()); err != nil || at.After(time.Date(2026, 2, 10, 9, 0, 0, 0, time.UTC)) {
				t.Errorf("belgi %q: fevral sotuvi eski natijada qoldi", e.broken())
			}
			version := e.get("Sale", feb)["version"]
			e.is("oxirigaça", e.goOn(map[string]any{"to": ""}), "done=true pending=0")
			if e.get("Sale", feb)["version"] == version {
				t.Error("fevral sotuvi qayta ötkazilmadi")
			}
			e.is("belgi", e.broken(), "")
		})
	})
}

// period - hujjatning registrdagi harakati sanasi.
func (e *repostEnv) period(register, id string) string {
	e.t.Helper()
	recs, err := e.srv.Store.Find(e.t.Context(), storage.Query{Table: "register_" + register, Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
	if err != nil || len(recs) != 1 {
		e.t.Fatalf("harakatlar: %v %v", recs, err)
	}
	return recs[0].Fields["period"].(time.Time).UTC().Format(time.RFC3339)
}
