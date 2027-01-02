package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Narigi bazada navbat bir necha sahifa: hammasi bitta sinxronlaşda keladi va har sahifa bir marta söraladi (O86 c).
func TestExchange_SyncReceivesAllPages(t *testing.T) {
	old := exchangeBatchLimit
	t.Cleanup(func() { exchangeBatchLimit = old })
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		exchangeBatchLimit = old
		synced(hq, br)
		var ids []string
		for range 5 {
			ids = append(ids, br.doc("CashIn", "3", twoJan2, true))
		}
		mine := hq.doc("CashIn", "4", twoJan2, true)
		var gets atomic.Int32
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/export") {
				gets.Add(1)
			}
			return true
		})})
		exchangeBatchLimit = 2
		r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		if r["busy"] != nil || r["receive_error"] != nil {
			t.Errorf("javob: %v %v", r["busy"], r["receive_error"])
		}
		for _, id := range ids {
			hq.want("CashIn", id, "posted=true amount=3.00")
		}
		br.want("CashIn", mine, "posted=true amount=4.00")
		pages := r["received"].([]any)
		if len(pages) < 3 || int(gets.Load()) != len(pages) {
			t.Errorf("%d sahifa, %d marta söraldi", len(pages), gets.Load())
		}
		for i, p := range pages[:len(pages)-1] { // oxirgi sahifa töla bölsa, undan keyin böş javob keladi
			if p.(map[string]any)["skipped"] == true {
				t.Errorf("%d-sahifa ikkinçi marta keldi: %v", i+1, p)
			}
		}
	})
}

// Narigi baza tasdiqni hisobga olmay bir xil sahifani qaytaraversa, sinxronlaş uni qayta-qayta söramaydi.
func TestExchange_SyncSamePageStops(t *testing.T) {
	old := exchangeBatchLimit
	t.Cleanup(func() { exchangeBatchLimit = old })
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		exchangeBatchLimit = old
		synced(hq, br)
		for range 3 {
			br.doc("CashIn", "3", twoJan2, true)
		}
		var page *httptest.ResponseRecorder
		gets := 0
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/export") {
				br.ts.Config.Handler.ServeHTTP(w, r)
				return
			}
			if gets++; page == nil {
				page = httptest.NewRecorder()
				br.ts.Config.Handler.ServeHTTP(page, r)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(page.Body.Bytes())
		}))
		t.Cleanup(ts.Close)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": ts.URL})
		exchangeBatchLimit = 2
		if hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); gets != 2 {
			t.Errorf("bitta sahifa %d marta söraldi, kutilgan 2", gets)
		}
	})
}
