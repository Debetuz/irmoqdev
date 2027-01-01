package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// behindJournal - filial markaz jurnalidan köprog'ini olgan deb biladi (markaz eski nusxadan tiklangan).
func behindJournal(t *testing.T, br *repostEnv) {
	t.Helper()
	if _, err := br.srv.updateNode(t.Context(), "Branches", "HQ", func(n *exNode) { n.ReceivedUpto = 1e6 }); err != nil {
		t.Fatal(err)
	}
}

// synced - ikkala tomonda töliq yuboriş ötgan holat.
func synced(hq, br *repostEnv) {
	hq.doc("CashIn", "1", twoJan2, true)
	br.doc("CashIn", "2", twoJan2, true)
	for range 2 {
		send(hq, br)
		send(br, hq)
	}
}

func nodeCodes(hq *repostEnv) []string {
	var codes []string
	for _, p := range hq.ok("GET", "exchange", nil)["plans"].([]any) {
		for _, n := range p.(map[string]any)["nodes"].([]any) {
			list, _ := n.(map[string]any)["last_errors"].([]any)
			for _, c := range list {
				codes = append(codes, c.(map[string]any)["code"].(string))
			}
		}
	}
	return codes
}

// Narigi baza xabarni qabul qilmadi, keyin oliş ham yiqildi: yuboriş haqidagi ogohlantiriş yöqolmaydi.
func TestExchange_SyncKeepsWarningWhenReceiveFails(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		code   string
	}{
		"band hujjat": {http.StatusConflict, `{"error":"band","code":"exchange_busy"}`, "exchange_busy"},
		"aloqa":       {http.StatusBadGateway, ``, "invalid_request"},
	} {
		t.Run(name, func(t *testing.T) {
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				synced(hq, br)
				behindJournal(t, br)
				hq.doc("CashIn", "3", twoJan2, true)
				ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method == http.MethodGet {
						w.WriteHeader(tc.status)
						_, _ = w.Write([]byte(tc.body))
						return
					}
					br.ts.Config.Handler.ServeHTTP(w, r)
				}))
				t.Cleanup(ts.Close)
				hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": ts.URL})
				code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
				if code != http.StatusOK {
					t.Fatalf("sinxronlaş: %d %v", code, r)
				}
				if b, _ := r["busy"].(map[string]any); b["code"] != "exchange_undelivered" {
					t.Errorf("yuboriş: %v", r["busy"])
				}
				if b, _ := r["receive_error"].(map[string]any); b["code"] != tc.code {
					t.Errorf("oliş: %v", r["receive_error"])
				}
				if got := nodeCodes(hq); !slices.Equal(got, []string{"exchange_undelivered", tc.code}) {
					t.Errorf("saqlangan kodlar: %v", got)
				}
			})
		})
	}
}

// Xabarlar çegarasining oxirgisi eskirgan bölsa ham, sinxronlaş buni aytadi.
func TestExchange_SyncUndeliveredAtSendLimit(t *testing.T) {
	old := exchangeSendLimit
	exchangeSendLimit = 1
	t.Cleanup(func() { exchangeSendLimit = old })
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": br.ts.URL})
		if _, err := hq.srv.updateNode(t.Context(), "Branches", "B1", func(n *exNode) { n.ReceivedUpto = 0 }); err != nil {
			t.Fatal(err)
		}
		hq.doc("CashIn", "3", twoJan2, true)
		r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		if b, _ := r["busy"].(map[string]any); b["code"] != "exchange_undelivered" {
			t.Errorf("sabab: %v", r["busy"])
		}
	})
}

// Jurnal sahifasi töla, lekin unda faqat narigi bazadan kelgan yozuvlar: yuboradigan narsa yöq, ogohlantiriş ham yöq.
func TestExchange_SyncNothingToDeliverOnLaterPages(t *testing.T) {
	old := exchangeBatchLimit
	t.Cleanup(func() { exchangeBatchLimit = old })
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		exchangeBatchLimit = old
		synced(hq, br)
		br.doc("CashIn", "3", twoJan2, true)
		br.doc("CashIn", "4", twoJan2, true)
		send(br, hq)
		behindJournal(t, br)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": br.ts.URL})
		exchangeBatchLimit = 1
		r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		if r["busy"] != nil {
			t.Errorf("yuboradigan narsa yöq, lekin: %v", r["busy"])
		}
	})
}
