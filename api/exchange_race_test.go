package api

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// logStore - midStore, almaşuvga kerakli özgarişlar jurnali bilan.
type logStore struct {
	*midStore
	storage.ChangeLog
}

// Xabar tuzilayotganda ötkazilgan hujjatning tahriri boşlanib, hujjatga navbat kelguniça yoki u öqilayotganda tugadi (O29).
// Avval öqilib qolgan oraliq "qoralama" boşqa bazaga ketardi va hujjat u yerda keyingi xabargaça ötkazilmagan turardi. Endi (0.63)
// tahrirning oraliq holati yöq, xabarda esa eng yangi versiya.
func TestExchange_EditDuringExport(t *testing.T) {
	table := postgres.DocumentTable("CashIn")
	for name, c := range map[string]struct {
		full bool
		skip int // jadvalning neçançi öqişida tahrir ketadi
	}{
		"töliq, röyxat öqilayotganda": {true, 0},
		"töliq, hujjat öqilayotganda": {true, 1},
		"oddiy, hujjat öqilayotganda": {false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				send(br, hq) // birinçi xabar doim töliq
				send(hq, br)
				id := br.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
				real := br.srv.Store

				var seen any
				paused, goOn, edited := make(chan struct{}), make(chan struct{}), make(chan struct{})
				br.srv.editPause = func() { close(paused); <-goOn }
				race := func(read func()) {
					go func() {
						defer close(edited)
						br.ok("POST", "documents/CashIn/"+id+"/repost", map[string]any{"header": map[string]any{"amount": "11"}})
					}()
					<-paused
					read()
					recs, err := real.Find(t.Context(), storage.Query{Table: table, Where: []storage.Condition{{Column: "id", Op: storage.OpEq, Value: id}}})
					if err != nil {
						t.Error(err)
					} else {
						seen = recs[0].Fields["posted"]
					}
					close(goOn)
					<-edited
				}
				var fs *midStore
				first := race
				if c.skip == 1 {
					first = func(read func()) { read(); fs.on.Store(&race) }
				}
				fs = br.mid(table, id, first)
				br.srv.Store = &logStore{fs, real.(storage.ChangeLog)}

				path := "exchange/Branches/nodes/HQ/export"
				if c.full {
					path += "?full=true"
				}
				msg := br.ok("GET", path, nil)
				if seen != true {
					t.Errorf("tahrir paytida hujjat posted=%v körindi", seen)
				}
				if msg["full"] == true != c.full {
					t.Fatalf("xabar turi: full=%v", msg["full"])
				}
				got := ""
				for _, o := range msg["objects"].([]any) {
					if o := o.(map[string]any); o["id"] == id {
						f := o["fields"].(map[string]any)
						got += fmt.Sprintf("posted=%v amount=%v;", f["posted"], f["amount"])
					}
				}
				if got != "posted=true amount=11.00;" {
					t.Errorf("xabarda: %s", got)
				}
				br.srv.Store, br.srv.editPause = real, nil
				hq.ok("POST", "exchange/Branches/nodes/B1/import", msg)
				hq.want("CashIn", id, "posted=true amount=11.00")
			})
		})
	}
}

// Xabar tuzilayotganda hujjat vaqtinça bekor qilingan: baza javob bermagan almaşuvdan keyin u fonda tiklanmoqda. Xabar tiklaniş
// tugaşini kutadi, qoralama boşqa bazaga ketmaydi.
func TestExchange_ExportWaitsRestore(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		send(br, hq)
		id := br.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		br.halfEdit062("CashIn", id, nil)
		list := br.srv.interrupted(t.Context(), t.Logf)
		free, err := br.srv.docs.edit(id)
		if err != nil || len(list) != 1 {
			t.Fatal(err, len(list))
		}
		msg := make(chan map[string]any, 1)
		go func() {
			_, m := callCtx(context.Background(), "GET", br.ts.URL+"/api/v1/exchange/Branches/nodes/HQ/export", nil)
			msg <- m
		}()
		select {
		case m := <-msg:
			t.Fatalf("xabar tiklanişni kutmadi: %v", m["objects"])
		case <-time.After(150 * time.Millisecond):
		}
		if err := br.srv.restoreUnposted(t.Context(), list[0].doc, list[0].u); err != nil {
			t.Error(err)
		}
		free()
		hq.ok("POST", "exchange/Branches/nodes/B1/import", <-msg)
		hq.want("CashIn", id, "posted=true amount=10.00")
	})
}
