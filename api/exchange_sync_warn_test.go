package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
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

// nodeErrors - almaşuv sahifasidagi saqlangan xato kodlari: yuboriş va oliş.
func nodeErrors(e *repostEnv) (send, receive string) {
	e.t.Helper()
	n := e.ok("GET", "exchange", nil)["plans"].([]any)[0].(map[string]any)["nodes"].([]any)[0].(map[string]any)
	code := func(key string) string {
		m, _ := n[key].(map[string]any)
		c, _ := m["code"].(string)
		return c
	}
	return code("send_error"), code("receive_error")
}

// Narigi baza xabarni qabul qilmadi, keyin oliş ham yiqildi: yuboriş haqidagi ogohlantiriş yöqolmaydi.
func TestExchange_SyncKeepsWarningWhenReceiveFails(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		code   string
	}{
		"band hujjat": {http.StatusConflict, `{"error":"band","code":"exchange_busy"}`, "exchange_busy"},
		"aloqa":       {http.StatusBadGateway, ``, "exchange_unreachable"},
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
				if send, receive := nodeErrors(hq); send != "exchange_undelivered" || receive != tc.code {
					t.Errorf("saqlangan xatolar: %q %q", send, receive)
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

// Yuboriş ötdi, oliş esa band hujjatda töxtadi: xato oliş tomonida saqlanadi.
func TestExchange_SyncReceiveErrorSide(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		id := hq.doc("CashIn", "3", twoJan2, true)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":"band","code":"exchange_busy"}`))
				return
			}
			br.ts.Config.Handler.ServeHTTP(w, r)
		}))
		t.Cleanup(ts.Close)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": ts.URL})
		r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		if b, _ := r["receive_error"].(map[string]any); b["code"] != "exchange_busy" || r["busy"] != nil {
			t.Errorf("javob: %v %v", r["busy"], r["receive_error"])
		}
		if send, receive := nodeErrors(hq); send != "" || receive != "exchange_busy" {
			t.Errorf("saqlangan xatolar: %q %q", send, receive)
		}
		br.want("CashIn", id, "posted=true amount=3.00")
	})
}

// Jurnal raqamlari qayta işlatilgan (nusxadan tiklangan) va xabar aynan narigi baza olgan raqamda tugaydi: u xabarni ötkazib
// yuboradi, lekin bu "yetib bordi" degani emas. Özgarişlar navbatda qoladi va keyingisi bilan yetib boradi.
func TestExchange_SyncReusedSequence(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": br.ts.URL})
		hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		first := hq.doc("CashIn", "3", twoJan2, true)
		top, err := hq.srv.Store.(storage.ChangeLog).MaxChangeSeq(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := br.srv.updateNode(t.Context(), "Branches", "HQ", func(n *exNode) { n.ReceivedUpto = top }); err != nil {
			t.Fatal(err)
		}
		for i := range 2 {
			r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
			if b, _ := r["busy"].(map[string]any); b["code"] != "exchange_undelivered" {
				t.Errorf("%d-sinxronlaş: %v", i+1, r["busy"])
			}
			if n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1"); err != nil || n.AckedUpto >= top {
				t.Errorf("%d-sinxronlaş: yetmagan özgariş tasdiqlangan: %+v %v", i+1, n, err)
			}
		}
		second := hq.doc("CashIn", "4", twoJan2, true)
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("yangi raqam bilan: %v", r["busy"])
		}
		br.want("CashIn", first, "posted=true amount=3.00")
		br.want("CashIn", second, "posted=true amount=4.00")
	})
}

// Xabar yölda ekan narigi baza şu özgarişlarni özi olib ketgan: uning "bor" degani raqam qayta işlatilgani emas.
func TestExchange_SyncTakenMeanwhile(t *testing.T) {
	shortExchangeTimeout(t)
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		id := hq.doc("CashIn", "3", twoJan2, true)
		taken := false
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if !taken && strings.HasSuffix(r.URL.Path, "/import") {
				taken = true
				_, msg := hq.try("GET", "exchange/Branches/nodes/B1/export", nil)
				if code, b := br.try("POST", "exchange/Branches/nodes/HQ/import", msg); code != http.StatusOK {
					t.Errorf("filial oldi: %d %v", code, b)
				}
			}
			return true
		})})
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("yetib borgan, lekin: %v", r["busy"])
		}
		br.want("CashIn", id, "posted=true amount=3.00")
	})
}

// Keyingi sahifalardagi özgariş butunlay öçirilgan obyektniki: yuboradigan narsa yöq.
func TestExchange_SyncPurgedOnLaterPages(t *testing.T) {
	old := exchangeBatchLimit
	t.Cleanup(func() { exchangeBatchLimit = old })
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		exchangeBatchLimit = old
		synced(hq, br)
		br.doc("CashIn", "3", twoJan2, true)
		send(br, hq)
		gone := hq.doc("CashIn", "4", twoJan2, false)
		db, _ := storeDB(hq.srv) // savatdan butunlay öçirilgandek: jurnalda yozuvi bor, özi yöq
		if _, err := db.Exec("DELETE FROM " + postgres.DocumentTable("CashIn") + " WHERE id = '" + gone + "'"); err != nil {
			t.Fatal(err)
		}
		behindJournal(t, br)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": br.ts.URL})
		exchangeBatchLimit = 1
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("yuboradigan narsa yöq, lekin: %v", r["busy"])
		}
	})
}
