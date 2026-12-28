package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Almaşuv xabari qöllanmoqda, qayta ötkaziş uning tugaşini kutmoqda, guruhlab ötkaziş esa şu xabardagi hujjatga keldi. Avval
// guruhlab ötkaziş hujjatni band qilib, keyin qayta ötkaziş tugaşini kutardi, almaşuv esa öşa hujjatni: uçalasi dastur öçirilgunça
// turib qolardi (0.62, tekşiruv B1). Qoida: avval s.gate, keyin s.docs.
func TestLockOrder_BulkPostExchangeRepost(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		first := hq.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		draft := hq.doc("CashIn", "5", "2026-01-03T09:00:00Z", false)
		send(hq, br)
		// Xabarda birinçi - şu bazada ötkazilgan hujjat (almaşuv uni bekor qilib töxtaydi), keyin - şu bazadagi qoralama.
		hq.ok("POST", "documents/CashIn/"+first+"/repost", map[string]any{"header": map[string]any{"amount": "11"}})
		hq.ok("POST", "documents/CashIn/"+draft+"/post", map[string]any{})
		msg := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
		if objs := fmt.Sprint(msg["objects"]); len(msg["objects"].([]any)) != 2 {
			t.Fatalf("xabarda ikki hujjat bölişi kerak: %s", objs)
		}

		conds, err := bulkPostRange(bulkPostRequest{From: "2026-01-01", To: "2026-01-31"})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan string, 3)
		fired := false
		br.srv.editPause = func() {
			if fired {
				return
			}
			fired = true
			go func() {
				code, b := br.call("POST", "repost", map[string]any{"from": jan1, "all": true})
				done <- fmt.Sprintf("qayta ötkaziş: %d %v", code, b["code"])
			}()
			for !br.srv.RepostRunning() {
				time.Sleep(time.Millisecond)
			}
			go func() { // fon işining özi: sörov sifatida u qayta ötkazişdan sal oldin boşlangan
				r, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "/", nil)
				res, err := br.srv.bulkPost(r, &bgJob{}, br.srv.reg(), []string{"CashIn"}, conds)
				done <- fmt.Sprintf("guruhlab ötkaziş: %v ötmadi=%v", err, res["failed"])
			}()
			for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end) && !br.srv.docs.used(draft); {
				time.Sleep(time.Millisecond)
			}
		}
		go func() {
			code, b := br.call("POST", exImport, msg)
			done <- fmt.Sprintf("almaşuv: %d %v ötdi=%v", code, b["code"], b["posted"])
		}()

		got := map[string]bool{}
		limit := time.After(10 * time.Second)
		for len(got) < 3 {
			select {
			case s := <-done:
				got[s] = true
			case <-limit:
				t.Errorf("uçala amal bir-birini kutib qoldi, tugagani: %v", got)
				br.srv.gate.unstick()
				limit = nil
			}
		}
		if !fired {
			t.Fatal("xabar qöllanmadi")
		}
		for _, want := range []string{"almaşuv: 200 <nil> ötdi=2", "qayta ötkaziş: 200 <nil>", "guruhlab ötkaziş: <nil> ötmadi=0"} {
			if !got[want] {
				t.Errorf("%q kutilgan, natija: %v", want, got)
			}
		}
		br.srv.editPause = nil
		br.want("CashIn", first, "posted=true amount=11.00")
		br.want("CashIn", draft, "posted=true amount=5.00")
		br.is("qoldiq", br.cash(), "16.00")
		for _, id := range []string{first, draft} {
			moves, err := br.srv.Store.Find(t.Context(), storage.Query{Table: postgres.RegisterTable("Cash"), Where: []storage.Condition{{Column: "recorder_id", Op: storage.OpEq, Value: id}}})
			if err != nil || len(moves) != 1 {
				t.Errorf("%s: %d ta harakat, xato %v", id, len(moves), err)
			}
		}
		br.clean("oxirida")
	})
}

// used - hujjat ustida oddiy amal bormi.
func (g *docGate) used(id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.docs[id] != nil && g.docs[id].users > 0
}

// unstick - qotib qolgan amallarni böşatadi: test osilib qolmasdan yiqilsin.
func (g *postGate) unstick() {
	g.mu.Lock()
	defer g.mu.Unlock()
	close(g.free)
	g.running, g.free = false, make(chan struct{})
}
