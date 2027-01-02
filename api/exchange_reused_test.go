package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Şu fayldagi bazalar nusxadan `-restore` belgisisiz tiklangan (fayl qölda almaştirilgan) va yangi özgariş raqami narigi baza olganiga
// aynan teng kelgan. Raqamning özi buni aytmaydi: narigi baza uni qaysi xabardan olganini ham bildiradi (exPeer.ReceivedAt).

// cutOnce - narigi bazaning manzili: birinçi yuborişda aloqa uziladi. reached - xabar yetib borgan, javobi yöqolgan.
func cutOnce(t *testing.T, to *repostEnv, reached bool) string {
	t.Helper()
	cut := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !cut && strings.HasSuffix(r.URL.Path, "/import") {
			cut = true
			if reached {
				to.ts.Config.Handler.ServeHTTP(httptest.NewRecorder(), r)
			}
			panic(http.ErrAbortHandler)
		}
		to.ts.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	return ts.URL
}

// Birinçi yuboriş yarim yölda uzildi. Qayta urinişda raqam endi "yuborilgan", lekin narigi baza uni eski jurnaldan olgan: özgariş
// tasdiqlanmaydi va yetib boradi.
func TestExchange_ReusedAfterCut(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": cutOnce(t, br, false)})
		id := hq.doc("CashIn", "3", twoJan2, true)
		reuse(t, hq, br)
		if code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code < 300 {
			t.Fatalf("aloqa uzildi, sinxronlaş esa ötdi: %v", r)
		}
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("sinxronlaş: %v", r["busy"])
		}
		br.want("CashIn", id, "posted=true amount=3.00")
	})
}

// Oddiy baza: aloqa uzilgan, xabar esa yetib borgan yoki bormagan. Qayta yuboriş tiklaş deb olinmaydi.
func TestExchange_CutIsNotRestored(t *testing.T) {
	for name, reached := range map[string]bool{"yetmagan": false, "javobi yöqolgan": true} {
		t.Run(name, func(t *testing.T) {
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				synced(hq, br)
				hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": cutOnce(t, br, reached)})
				id := hq.doc("CashIn", "3", twoJan2, true)
				if code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code < 300 {
					t.Fatalf("aloqa uzildi, sinxronlaş esa ötdi: %v", r)
				}
				if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
					t.Errorf("sinxronlaş: %v", r["busy"])
				}
				br.want("CashIn", id, "posted=true amount=3.00")
				notRestored(hq)
				notRestored(br)
				if n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1"); err != nil || n.AckedUpto != n.SentUpto || len(n.Sent) != 0 {
					t.Errorf("tasdiq: %+v %v", n, err)
				}
			})
		})
	}
}

// Sinxronlaş xabari yölda ekan ikkinçi server şu özgarişni faylga ham çiqardi. Fayl hali heç qayerga bormagan: raqam yetkazilgan
// hisoblanmaydi.
func TestExchange_ReusedWithParallelExport(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		two, first := hq.peer(), true
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if first && strings.HasSuffix(r.URL.Path, "/import") {
				first = false
				if code, b := two.try("GET", "exchange/Branches/nodes/B1/export", nil); code != http.StatusOK {
					t.Errorf("fayl: %d %v", code, b)
				}
			}
			return true
		})})
		id := hq.doc("CashIn", "3", twoJan2, true)
		reuse(t, hq, br)
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("sinxronlaş: %v", r["busy"])
		}
		br.want("CashIn", id, "posted=true amount=3.00")
	})
}

// Fayl almaşuvi: yangi raqam narigi bazaniki bilan teng emas, undan ötib ketgan. Narigi bazaning eski tasdig'i oradagi özgarişni
// yetkazilgan qilib qöymaydi.
func TestExchange_ReusedInsideFile(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		first := hq.doc("CashIn", "3", twoJan2, true)
		reuse(t, hq, br)
		second := hq.doc("CashIn", "4", twoJan2, true)
		hq.ok("GET", "exchange/Branches/nodes/B1/export", nil) // fayl yölda yöqoldi
		for range 3 {
			send(br, hq)
			send(hq, br)
		}
		br.want("CashIn", first, "posted=true amount=3.00")
		br.want("CashIn", second, "posted=true amount=4.00")
	})
}

// Markaz va filial bitta hujjatni tahrirladi, markazning raqami qayta işlatilgan, xabari esa yölda. Filial tahriri kelganda
// uçraşuv sezilmay qolmaydi: markazniki qoladi va yozuvga tuşadi.
func TestExchange_ReusedPeerEdit(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		hq.ok("PUT", "exchange/Branches/self", map[string]any{"code": "HQ", "title": "", "center": true})
		id := hq.doc("CashIn", "3", twoJan2, false)
		synced(hq, br)
		br.want("CashIn", id, "posted=false amount=3.00")
		first := true
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if first && strings.HasSuffix(r.URL.Path, "/import") {
				first = false
				if code, b := br.try("PUT", "documents/CashIn/"+id, map[string]any{"header": map[string]any{"date": twoJan2, "amount": "7"}}); code != http.StatusNoContent {
					t.Errorf("filial tahriri: %d %v", code, b)
				}
				_, msg := br.try("GET", "exchange/Branches/nodes/HQ/export", nil)
				if code, b := hq.try("POST", "exchange/Branches/nodes/B1/import", msg); code != http.StatusOK {
					t.Errorf("filial xabari: %d %v", code, b)
				}
			}
			return true
		})})
		hq.ok("PUT", "documents/CashIn/"+id, map[string]any{"header": map[string]any{"date": twoJan2, "amount": "5"}})
		reuse(t, hq, br)
		for range 2 {
			if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil || r["receive_error"] != nil {
				t.Errorf("sinxronlaş: %v %v", r["busy"], r["receive_error"])
			}
		}
		hq.want("CashIn", id, "posted=false amount=5.00")
		br.want("CashIn", id, "posted=false amount=5.00")
		if got := metCount(hq); got != 1 {
			t.Errorf("uçraşuv yozuvlari: %d", got)
		}
	})
}
