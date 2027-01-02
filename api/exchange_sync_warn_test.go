package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

// outrun - markazning B1 manzili: har xabar yölda ekan filial ham sinxronlaydi - öz yangi hujjatini markazga yetkazib, tasdig'ini oladi
// (markaznikini olişga hali ulgurmagan). Markaz xabari şundan eskiradi. false - oddiy manzil.
func outrun(t *testing.T, hq, br *repostEnv) (on *atomic.Bool) {
	on = &atomic.Bool{}
	on.Store(true)
	hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
		if !on.Load() || !strings.HasSuffix(r.URL.Path, "/import") {
			return true
		}
		if code, b := br.try("POST", "documents/CashIn", map[string]any{"header": map[string]any{"date": twoJan2, "amount": "1"}}); code != http.StatusCreated {
			t.Errorf("filial hujjati: %d %v", code, b)
		}
		_, msg := br.try("GET", "exchange/Branches/nodes/HQ/export", nil)
		code, b := hq.try("POST", "exchange/Branches/nodes/B1/import", msg)
		if code != http.StatusOK {
			t.Errorf("filial xabari: %d %v", code, b)
		}
		if _, err := br.srv.updateNode(context.Background(), "Branches", "HQ", func(n *exNode) { n.ack(int64(b["received"].(float64)), true) }); err != nil {
			t.Error(err)
		}
		return true
	})})
	return on
}

// reuse - markaz nusxadan tiklangan va jurnal raqamlari qayta işlatilgan: filial şu raqamgaça olgan, lekin boşqa özgarişlarni.
func reuse(t *testing.T, hq, br *repostEnv) (top int64) {
	t.Helper()
	top, err := hq.srv.Store.(storage.ChangeLog).MaxChangeSeq(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := br.srv.updateNode(t.Context(), "Branches", "HQ", func(n *exNode) { n.ReceivedUpto = top }); err != nil {
		t.Fatal(err)
	}
	return top
}

// collided - bitta bazadagi ikki server narigi bazaning bitta xabarini birga qabul qildi: ikkinçisiga «qayta urining» deyiladi (O23).
func collided(code int, b map[string]any) bool {
	return code == http.StatusConflict && b["code"] == "stale_state"
}

// notRestored - oddiy baza tiklangan deb hisoblanmagan: aks holda u narigi bazadan töliq xabar kutib, hammasini qaytadan olardi.
func notRestored(e *repostEnv) {
	e.t.Helper()
	nodes, err := e.srv.exchangeNodes(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	for _, n := range nodes["Branches"] {
		if n.Log != 0 || n.PeerLog != 0 || n.Restored {
			e.t.Errorf("oddiy baza tiklangan deb hisoblandi: %+v", n)
		}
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
		"proksi":      {http.StatusServiceUnavailable, `{"error":"upstream unavailable"}`, "exchange_unreachable"},
		"proksi kodi": {http.StatusGatewayTimeout, `{"error":{"text":"timeout"},"code":504}`, "exchange_unreachable"},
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
		outrun(t, hq, br)
		hq.doc("CashIn", "3", twoJan2, true)
		r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		if b, _ := r["busy"].(map[string]any); b["code"] != "exchange_undelivered" {
			t.Errorf("sabab: %v", r["busy"])
		}
	})
}

// Jurnal sahifasi töla, lekin unda faqat narigi bazadan kelgan yozuvlar: yuboradigan narsa yöq, ogohlantiriş ham yöq. Oliş yiqiladi:
// aks holda tiklangan baza şu sinxronlaşning özida tuzalib, test heç narsani bildirmasdi.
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
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool { return !strings.HasSuffix(r.URL.Path, "/export") })})
		exchangeBatchLimit = 1
		if code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code != http.StatusBadGateway {
			t.Errorf("yuboradigan narsa yöq, lekin: %d %v", code, r["busy"])
		}
		if s, r := nodeErrors(hq); s != "" || r != "exchange_unreachable" {
			t.Errorf("saqlangan xatolar: %q %q", s, r)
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
// yuboradi, lekin bu "yetib bordi" degani emas. Baza tiklanganini şundan biladi va özgarişlar şu sinxronlaşda yetib boradi.
func TestExchange_SyncReusedSequence(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": br.ts.URL})
		hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		first := hq.doc("CashIn", "3", twoJan2, true)
		reuse(t, hq, br)
		for i := range 2 {
			if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
				t.Errorf("%d-sinxronlaş: %v", i+1, r["busy"])
			}
			br.want("CashIn", first, "posted=true amount=3.00")
		}
		if n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1"); err != nil || n.Log == 0 || n.Restored || n.AckedUpto != n.SentUpto {
			t.Errorf("tugun: %+v %v", n, err)
		}
		second := hq.doc("CashIn", "4", twoJan2, true)
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("yangi raqam bilan: %v", r["busy"])
		}
		br.want("CashIn", second, "posted=true amount=4.00")
	})
}

// Narigi baza jurnal davrini bilmaydigan eski platformada: tiklangan bazaning özgarişlari tasdiqlanmaydi, navbatda qoladi va bu
// aytiladi. Raqam narigi baza olganidan oşgaç yetib boradi.
func TestExchange_SyncReusedOldPeer(t *testing.T) {
	for name, ahead := range map[string]bool{"aynan teng": false, "orqada": true} {
		t.Run(name, func(t *testing.T) {
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				synced(hq, br)
				ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					rec := httptest.NewRecorder()
					br.ts.Config.Handler.ServeHTTP(rec, r)
					var b map[string]any
					if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
						t.Errorf("filial javobi: %v", err)
					}
					for _, k := range []string{"after", "log", "peer_log", "restored", "received_at"} {
						delete(b, k)
					}
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(rec.Code)
					_ = json.NewEncoder(w).Encode(b)
				}))
				t.Cleanup(ts.Close)
				hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": ts.URL})
				first := hq.doc("CashIn", "3", twoJan2, true)
				top := reuse(t, hq, br)
				if ahead {
					if _, err := br.srv.updateNode(t.Context(), "Branches", "HQ", func(n *exNode) { n.ReceivedUpto = top + 1 }); err != nil {
						t.Fatal(err)
					}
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
		})
	}
}

// Raqam qayta işlatilgan va xabar yölda ekan narigi baza öz xabarini yuboradi: undagi eski "shu raqamgaça oldim" yetmagan
// özgarişni tasdiqlamaydi.
func TestExchange_SyncReusedSequenceCrossed(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		crossed := 0
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/import") {
				crossed++
				_, msg := br.try("GET", "exchange/Branches/nodes/HQ/export", nil)
				if code, b := hq.try("POST", "exchange/Branches/nodes/B1/import", msg); code != http.StatusOK {
					t.Errorf("filial xabari: %d %v", code, b)
				}
			}
			return true
		})})
		first := hq.doc("CashIn", "3", twoJan2, true)
		reuse(t, hq, br)
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("sinxronlaş: %v", r["busy"])
		}
		br.want("CashIn", first, "posted=true amount=3.00")
		second := hq.doc("CashIn", "4", twoJan2, true)
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("yangi raqam bilan: %v", r["busy"])
		}
		br.want("CashIn", second, "posted=true amount=4.00")
		if crossed < 2 {
			t.Errorf("narigi baza yuborgan xabarlar: %d", crossed)
		}
	})
}

// Oddiy holat: narigi baza xabarimizni oldi, hujjatni tahrirladi va javobi bizga yetmasdan öz xabarini yubordi. Uning tahriri
// uçraşuv emas, sinxronlaşdan keyin esa hammasi tasdiqlangan (keyingi sinxronlaş heç narsa yubormaydi).
func TestExchange_SyncCrossedReplyIsNotConflict(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		id := hq.doc("CashIn", "3", twoJan2, false)
		done := false
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			first := !done && strings.HasSuffix(r.URL.Path, "/import")
			if first {
				done = true
				rec := httptest.NewRecorder()
				br.ts.Config.Handler.ServeHTTP(rec, r)
				if code, b := br.try("PUT", "documents/CashIn/"+id, map[string]any{"header": map[string]any{"date": twoJan2, "amount": "7"}}); code != http.StatusNoContent {
					t.Errorf("tahrir: %d %v", code, b)
				}
				_, msg := br.try("GET", "exchange/Branches/nodes/HQ/export", nil)
				if code, b := hq.try("POST", "exchange/Branches/nodes/B1/import", msg); code != http.StatusOK || b["met"] != float64(0) {
					t.Errorf("filial tahriri: %d %v", code, b)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(rec.Code)
				_, _ = w.Write(rec.Body.Bytes())
				return
			}
			br.ts.Config.Handler.ServeHTTP(w, r)
		}))
		t.Cleanup(ts.Close)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": ts.URL})
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil || r["receive_error"] != nil {
			t.Errorf("sinxronlaş: %v", r)
		}
		hq.want("CashIn", id, "posted=false amount=7.00")
		br.want("CashIn", id, "posted=false amount=7.00")
		if n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1"); err != nil || n.AckedUpto != n.SentUpto || n.Sending != nil {
			t.Errorf("tasdiq: %+v %v", n, err)
		}
		notRestored(hq)
	})
}

// Bitta bazadagi ikki server şu tugunga bir vaqtda sinxronlaydi: ikkinçisining xabari birinçisining javobigaça yuborilmaydi, keyin
// esa natija bitta serverdagidek.
func TestExchange_SyncTwoServersAtOnce(t *testing.T) {
	for _, reused := range []bool{true, false} {
		t.Run(fmt.Sprintf("qayta=%v", reused), func(t *testing.T) {
			shortExchangeTimeout(t)
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				synced(hq, br)
				const path = "exchange/Branches/nodes/B1/sync"
				type reply struct {
					code int
					body map[string]any
				}
				var calls atomic.Int32
				two, second := hq.peer(), make(chan reply, 1)
				hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
					if strings.HasSuffix(r.URL.Path, "/import") && calls.Add(1) == 1 {
						go func() {
							code, b := two.try("POST", path, map[string]any{})
							second <- reply{code, b}
						}()
						time.Sleep(700 * time.Millisecond)
						if n := calls.Load(); n != 1 {
							t.Errorf("birinçi xabar yölda ekan yuborilgani: %d", n)
						}
					}
					return true
				})})
				id := hq.doc("CashIn", "3", twoJan2, true)
				if reused {
					reuse(t, hq, br)
				}
				code, b := hq.call("POST", path, map[string]any{})
				for i, r := range []reply{{code, b}, result(t, second)} {
					if !collided(r.code, r.body) && (r.code != http.StatusOK || r.body["busy"] != nil) {
						t.Errorf("%d-server: %d %v", i+1, r.code, r.body)
					}
				}
				if n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1"); err != nil || n.Sending != nil || reused != (n.Log > 0) {
					t.Errorf("tugun: %+v %v", n, err)
				}
				last := hq.doc("CashIn", "4", twoJan2, true)
				if r := hq.ok("POST", path, map[string]any{}); r["busy"] != nil {
					t.Errorf("keyingi sinxronlaş: %v", r["busy"])
				}
				br.want("CashIn", id, "posted=true amount=3.00")
				br.want("CashIn", last, "posted=true amount=4.00")
			})
		})
	}
}

// Server xabar yölda ekan öçib qolgan: uning belgisi sörov muddati ötgunça boşqa sinxronlaşni kuttiradi, keyin tösiq bölmaydi.
func TestExchange_SyncAfterKilledServer(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": br.ts.URL})
		id := hq.doc("CashIn", "3", twoJan2, true)
		left := func(age time.Duration) {
			if _, err := hq.srv.updateNode(t.Context(), "Branches", "B1", func(n *exNode) {
				n.Sending = &exSending{Sync: "öçgan", At: time.Now().UTC().Add(-age), Before: n.SentUpto}
			}); err != nil {
				t.Fatal(err)
			}
		}
		left(0)
		if _, err := hq.srv.updateNode(t.Context(), "Branches", "B1", func(n *exNode) {
			n.noteErrors(&errorCause{Code: "exchange_undelivered"}, &errorCause{Code: "exchange_version"})
			n.SendErrorUpto = 1e6
		}); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		defer cancel()
		r := localReq("POST", "/api/v1/exchange/Branches/nodes/B1/sync", strings.NewReader("{}")).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		hq.ts.Config.Handler.ServeHTTP(httptest.NewRecorder(), r)
		if n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1"); err != nil || n.Sending == nil || n.Sending.Sync != "öçgan" {
			t.Errorf("kutmagan sinxronlaş boşqasining belgisini olib taşladi: %+v %v", n, err)
		}
		if s, r := nodeErrors(hq); s != "exchange_undelivered" || r != "exchange_version" {
			t.Errorf("kutmagan sinxronlaşdan keyin xatolar: %q %q", s, r)
		}
		left(exchangeHTTP.Timeout + exchangeSendingSpare + time.Second)
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("sinxronlaş: %v", r["busy"])
		}
		br.want("CashIn", id, "posted=true amount=3.00")
	})
}

// Javob keçikdi va tugunga boşqa server öz xabarini yubordi: bizning javobimiz uning belgisini olib taşlamaydi, natijani u hal qiladi.
func TestExchange_SyncReplyAfterTakeover(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		other := exSending{Sync: "boşqa", At: time.Now().UTC()}
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/import") {
				if _, err := hq.srv.updateNode(context.Background(), "Branches", "B1", func(n *exNode) {
					other.Before = n.SentUpto
					n.Sending = &other
				}); err != nil {
					t.Error(err)
				}
			}
			return true
		})})
		hq.doc("CashIn", "3", twoJan2, true)
		acked := func() int64 {
			n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1")
			if err != nil {
				t.Fatal(err)
			}
			if n.Sending != nil && n.Sending.Sync != "boşqa" {
				t.Errorf("belgi: %+v", n.Sending)
			}
			return n.AckedUpto
		}
		before := acked()
		if code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); !collided(code, r) {
			t.Errorf("sinxronlaş: %d %v", code, r)
		}
		if n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1"); err != nil || n.Sending == nil || n.Sending.Sync != "boşqa" || n.AckedUpto != before {
			t.Errorf("boşqa serverning belgisi yöqoldi yoki tasdiq yozildi: %+v %v", n, err)
		}
	})
}

// Xabar tuzilayotganda boşqa server öziniki bilan ulgurdi: biznikisi yuborilmaydi, uning navbati tugagaç qayta tuziladi.
func TestExchange_SyncOvertakenWhileBuilding(t *testing.T) {
	const wait = 500 * time.Millisecond
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		var taken time.Time
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/import") && (taken.IsZero() || time.Since(taken) < wait) {
				t.Errorf("boşqa serverning xabari yölda ekan yuborildi: %v", time.Since(taken))
			}
			return true
		})})
		id := hq.doc("CashIn", "3", twoJan2, true)
		log := &journalView{}
		withLog(hq, log)
		log.read = func() {
			log.read = nil
			taken = time.Now()
			if _, err := hq.srv.updateNode(context.Background(), "Branches", "B1", func(n *exNode) {
				n.Sending = &exSending{Sync: "boşqa", At: taken.UTC().Add(wait - exchangeHTTP.Timeout - exchangeSendingSpare), Before: n.SentUpto}
			}); err != nil {
				t.Error(err)
			}
		}
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("sinxronlaş: %v", r["busy"])
		}
		br.want("CashIn", id, "posted=true amount=3.00")
	})
}

// Yuboriş ogohlantirişi narigi bazaning boşqa xabari bilan öçmaydi: u faqat özgarişlar yetib borganda yöqoladi.
func TestExchange_ImportKeepsSendWarning(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		busy := outrun(t, hq, br)
		hq.doc("CashIn", "3", twoJan2, true)
		hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		busy.Store(false)
		br.doc("CashIn", "4", twoJan2, true)
		send(br, hq)
		if s, r := nodeErrors(hq); s != "exchange_undelivered" || r != "" {
			t.Errorf("narigi baza xabaridan keyin: %q %q", s, r)
		}
		msg := br.ok("GET", "exchange/Branches/nodes/HQ/export", nil)
		msg["objects"] = []any{map[string]any{"kind": "document", "object": "Begona", "id": "x"}}
		msg["upto"] = 1e6
		if code, r := hq.call("POST", "exchange/Branches/nodes/B1/import", msg); code == http.StatusOK {
			t.Fatalf("begona obyekt qabul qilindi: %v", r)
		}
		if s, r := nodeErrors(hq); s != "exchange_undelivered" || r == "" {
			t.Errorf("qabul yiqilgandan keyin: %q %q", s, r)
		}
		send(hq, br)
		send(br, hq)
		if s, r := nodeErrors(hq); s != "" || r != "" {
			t.Errorf("özgarişlar yetib borgandan keyin: %q %q", s, r)
		}
	})
}

// Mijoz ulanişni uzgan bölsa ham sinxronlaş yakuni yoziladi, lekin muddatsiz kutmaydi: baza jim qolsa almaşuv qulflari boşaydi.
func TestExchange_SyncCleanupHasDeadline(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		ctx, cancel := context.WithCancel(t.Context())
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(*http.Request) bool {
			cancel()
			return false
		})})
		hq.doc("CashIn", "3", twoJan2, true)
		real, last := hq.srv.Store, context.Context(nil)
		hq.srv.Store = &txContexts{Engine: real, ChangeLog: real.(storage.ChangeLog), SettingsStore: real.(storage.SettingsStore), begin: func(ctx context.Context) { last = ctx }}
		defer func() { hq.srv.Store = real }()
		r := localReq("POST", "/api/v1/exchange/Branches/nodes/B1/sync", strings.NewReader("{}")).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		hq.ts.Config.Handler.ServeHTTP(httptest.NewRecorder(), r)
		if last == nil {
			t.Fatal("tranzaksiya oçilmadi")
		}
		if _, ok := last.Deadline(); !ok {
			t.Error("yakuniy yozuv muddatsiz")
		}
		n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1")
		if err != nil || n.Sending != nil || n.LastSync == nil {
			t.Errorf("yakun yozilmadi: %+v %v", n, err)
		}
	})
}

// txContexts - har tranzaksiya oçilgandagi kontekstni körsatadi.
type txContexts struct {
	storage.Engine
	storage.ChangeLog
	storage.SettingsStore
	begin func(ctx context.Context)
}

func (s *txContexts) BeginTx(ctx context.Context) (storage.Tx, error) {
	s.begin(ctx)
	return s.Engine.BeginTx(ctx)
}

// endlessLog - jurnalga töxtovsiz narigi bazadan kelgan özgariş yozilib turibdi.
type endlessLog struct {
	storage.Engine
	storage.ChangeLog
	read func()
	max  int64
}

func (l *endlessLog) MaxChangeSeq(context.Context) (int64, error) { return l.max, nil }

func (l *endlessLog) ChangesAfter(_ context.Context, after int64, _ int) ([]storage.Change, error) {
	l.read()
	l.max++
	return []storage.Change{{Seq: after + 1, Kind: "document", Object: "CashIn", ObjectID: "x", Origin: "B1"}}, nil
}

// Jurnal davomini tekşiriş qidiruv boşidagi oxirgi raqamda töxtaydi va almaşuvning boşqa xabarlarini kuttirmaydi.
func TestExchange_QueuedAfterIsBounded(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		real, reads := hq.srv.Store, 0
		log := &endlessLog{Engine: real, max: 5}
		log.read = func() {
			if reads++; reads > 20 {
				t.Fatal("jurnal oxiri yöq, qidiruv töxtamadi")
			}
			if !hq.srv.exchangeMu.TryLock() {
				t.Fatal("qidiruv paytida almaşuv qulfi band")
			}
			hq.srv.exchangeMu.Unlock()
		}
		hq.srv.Store = log
		defer func() { hq.srv.Store = real }()
		hq.srv.exchangeMu.Lock()
		defer hq.srv.exchangeMu.Unlock()
		plan, err := hq.srv.exchangePlan("Branches")
		if err != nil {
			t.Fatal(err)
		}
		if queued, err := hq.srv.exchangeQueuedAfter(t.Context(), plan, "B1", 2); err != nil || queued || reads != 3 {
			t.Errorf("queued=%v reads=%d err=%v", queued, reads, err)
		}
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
		notRestored(hq)
		notRestored(br)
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
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool { return !strings.HasSuffix(r.URL.Path, "/export") })})
		exchangeBatchLimit = 1
		if code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code != http.StatusBadGateway {
			t.Errorf("yuboradigan narsa yöq, lekin: %d %v", code, r["busy"])
		}
	})
}

// Ikkinçi server birinçisining xabari yölda ekan sinxronlaydi, narigi baza esa xabarni olib, hujjatni darhol tahrirladi. Ikkinçi
// xabar narigi bazada takroriy bölib ötkazib yuborilişi raqam qayta işlatilganini bildirmaydi: tahrir uçraşuv bölib yöqolmaydi.
func TestExchange_SyncSecondServerKeepsPeerEdit(t *testing.T) {
	shortExchangeTimeout(t)
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		hq.ok("PUT", "exchange/Branches/self", map[string]any{"code": "HQ", "title": "", "center": true})
		synced(hq, br)
		two, second := hq.peer(), make(chan string, 1)
		const path = "exchange/Branches/nodes/B1/sync"
		id := hq.doc("CashIn", "3", twoJan2, false)
		var calls atomic.Int32
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/import") || calls.Add(1) > 1 {
				br.ts.Config.Handler.ServeHTTP(w, r)
				return
			}
			rec := httptest.NewRecorder()
			br.ts.Config.Handler.ServeHTTP(rec, r)
			if code, b := br.try("PUT", "documents/CashIn/"+id, map[string]any{"header": map[string]any{"date": twoJan2, "amount": "7"}}); code != http.StatusNoContent {
				t.Errorf("tahrir: %d %v", code, b)
			}
			done := make(chan struct{})
			go func() {
				code, b := two.try("POST", path, map[string]any{})
				if collided(code, b) {
					code, b = http.StatusOK, nil
				}
				second <- fmt.Sprintf("%d busy=%v receive_error=%v", code, b["busy"], b["receive_error"])
				close(done)
			}()
			select { // ikkinçi server navbat kutadi, kutmasa şu yerda tugaydi
			case <-done:
			case <-time.After(700 * time.Millisecond):
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
		}))
		t.Cleanup(ts.Close)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": ts.URL})
		if code, r := hq.call("POST", path, map[string]any{}); !collided(code, r) && (code != http.StatusOK || r["busy"] != nil || r["receive_error"] != nil) {
			t.Errorf("birinçi server: %d %v", code, r)
		}
		if r := result(t, second); r != "200 busy=<nil> receive_error=<nil>" {
			t.Errorf("ikkinçi server: %s", r)
		}
		hq.want("CashIn", id, "posted=false amount=7.00")
		br.want("CashIn", id, "posted=false amount=7.00")
		hq.wantMets()
		notRestored(hq)
		if n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1"); err != nil || n.AckedUpto != n.SentUpto {
			t.Errorf("tasdiq: %+v %v", n, err)
		}
	})
}

// Raqam qayta işlatilgan, birinçi serverning xabari yölda, ikkinçisining sinxronlaşi esa yiqildi yoki mijoz uni kutmadi. Uning
// yakuni birinçi xabarning himoyasini olib taşlamaydi: yetmagan özgariş tasdiqlanmaydi.
func TestExchange_SyncSecondServerFailure(t *testing.T) {
	shortExchangeTimeout(t)
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		two := hq.peer()
		var calls atomic.Int32
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if !strings.HasSuffix(r.URL.Path, "/import") {
				return true
			}
			if calls.Add(1) > 1 {
				return true
			}
			ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
			defer cancel()
			req := localReq("POST", "/api/v1/exchange/Branches/nodes/B1/sync", strings.NewReader("{}")).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			two.ts.Config.Handler.ServeHTTP(rec, req)
			if rec.Code < 300 {
				t.Errorf("ikkinçi server: %d %s", rec.Code, rec.Body)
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

// Yuboriş yiqilgandan keyin narigi baza undan OLDIN tuzilgan xabarni oldi: keyingi özgarişlar hali navbatda, ogohlantiriş turadi.
func TestExchange_OlderAckKeepsSendWarning(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(*http.Request) bool { return false })})
		hq.doc("CashIn", "3", twoJan2, true)
		file := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
		hq.doc("CashIn", "4", twoJan2, true)
		if code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code < 300 {
			t.Fatalf("aloqa yöq, sinxronlaş esa ötdi: %v", r)
		}
		br.ok("POST", "exchange/Branches/nodes/HQ/import", file)
		send(br, hq)
		if s, _ := nodeErrors(hq); s != "exchange_unreachable" {
			t.Errorf("eski xabar tasdiqlangandan keyin: %q", s)
		}
		send(hq, br)
		send(br, hq)
		if s, _ := nodeErrors(hq); s != "" {
			t.Errorf("hammasi yetib borgandan keyin: %q", s)
		}
	})
}

// journalView - jurnali ataylab boşqaça körinadigan ombor.
type journalView struct {
	storage.Engine
	storage.ChangeLog
	storage.SettingsStore
	storage.SettingsLister
	gap  int64  // bekor bölgan tranzaksiyalar olgan raqamlar (PostgreSQL ketma-ketligi orqaga qaytmaydi)
	upto int64  // >0 - bundan keyingi özgarişlar hali öqilmagan
	read func() // jurnal öqilişidan oldin
}

func (s *journalView) MaxChangeSeq(ctx context.Context) (int64, error) {
	n, err := s.ChangeLog.MaxChangeSeq(ctx)
	return n + s.gap, err
}

func (s *journalView) ChangesAfter(ctx context.Context, after int64, limit int) ([]storage.Change, error) {
	if s.read != nil {
		s.read()
	}
	chs, err := s.ChangeLog.ChangesAfter(ctx, after, limit)
	return slices.DeleteFunc(chs, func(c storage.Change) bool { return s.upto > 0 && c.Seq > s.upto }), err
}

func withLog(e *repostEnv, l *journalView) {
	s := e.srv.Store
	l.Engine, l.ChangeLog, l.SettingsStore, l.SettingsLister = s, s.(storage.ChangeLog), s.(storage.SettingsStore), s.(storage.SettingsLister)
	e.srv.Store = l
}

// Raqam qayta işlatilgan, sinxronlaş xabari yölda. Şu payt ikkinçi server yangi özgarişdan OLDIN öqilgan jurnal böyiça fayl tuzib
// bölsa, bu özgariş u bilan ketmagan: narigi bazaning eski tasdig'i uni jurnaldan öçirmaydi.
func TestExchange_SyncReusedWithOlderExport(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		log := hq.srv.Store.(storage.ChangeLog)
		before, err := log.MaxChangeSeq(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		two := hq.peer()
		withLog(two, &journalView{upto: before})
		first := true
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if first && strings.HasSuffix(r.URL.Path, "/import") {
				first = false
				if code, b := two.try("GET", "exchange/Branches/nodes/B1/export", nil); code != http.StatusOK || b["upto"] != float64(before) {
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

// Yuboriş yiqildi, keyin özgarişlar fayl bilan yetib bordi. Bekor bölgan tranzaksiya olgan raqam ogohlantirişni uşlab qolmaydi.
func TestExchange_SendWarningIgnoresSequenceGap(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		withLog(hq, &journalView{gap: 1})
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(*http.Request) bool { return false })})
		hq.doc("CashIn", "3", twoJan2, true)
		if code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code < 300 {
			t.Fatalf("aloqa yöq, sinxronlaş esa ötdi: %v", r)
		}
		if s, _ := nodeErrors(hq); s != "exchange_unreachable" {
			t.Errorf("yuboriş yiqilgandan keyin: %q", s)
		}
		send(hq, br)
		send(br, hq)
		if s, _ := nodeErrors(hq); s != "" {
			t.Errorf("hammasi yetib borgandan keyin: %q", s)
		}
	})
}

// Yuboriş yiqilsa olişga navbat kelmaydi: olişning oldingi xatosi jadvalda qoladi.
func TestExchange_SendFailureKeepsReceiveError(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(*http.Request) bool { return false })})
		if _, err := hq.srv.updateNode(t.Context(), "Branches", "B1", func(n *exNode) { n.noteErrors(nil, &errorCause{Code: "exchange_version"}) }); err != nil {
			t.Fatal(err)
		}
		if code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code < 300 {
			t.Fatalf("aloqa yöq, sinxronlaş esa ötdi: %v", r)
		}
		if s, r := nodeErrors(hq); s != "exchange_unreachable" || r != "exchange_version" {
			t.Errorf("xatolar: %q %q", s, r)
		}
	})
}
