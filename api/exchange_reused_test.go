package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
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

// slowLast - almaşuv yakunida jurnalning oxirgi raqami javob bermaydi.
type slowLast struct {
	storage.Engine
	storage.ChangeLog
	storage.SettingsStore
	storage.SettingsLister
	on atomic.Bool
}

func (l *slowLast) MaxChangeSeq(ctx context.Context) (int64, error) {
	if l.on.Load() {
		<-ctx.Done()
		return 0, ctx.Err()
	}
	return l.ChangeLog.MaxChangeSeq(ctx)
}

// Yuboriş yiqildi, jurnal esa javob bermay qoldi. Ogohlantiriş uçun kerak bölgan raqam yakunning vaqtini yeb qöymaydi: yöldagi xabar
// belgisi olinadi, aks holda keyingi sinxronlaş besh daqiqadan ortiq kutardi.
func TestExchange_SlowJournalFreesSending(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		s := hq.srv.Store
		slow := &slowLast{Engine: s, ChangeLog: s.(storage.ChangeLog), SettingsStore: s.(storage.SettingsStore), SettingsLister: s.(storage.SettingsLister)}
		hq.srv.Store = slow
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(*http.Request) bool { slow.on.Store(true); return false })})
		hq.doc("CashIn", "3", twoJan2, true)
		if code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code < 300 {
			t.Fatalf("aloqa yöq, sinxronlaş esa ötdi: %v", r)
		}
		n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1")
		if err != nil || n.Sending != nil || n.SendError == nil || n.SendErrorUpto != n.SentUpto {
			t.Errorf("tugun: %+v %v", n, err)
		}
	})
}

// Birinçi serverning xabari yetib bordi, olişi hali ketmoqda. Şu payt yozilgan yangi özgarişni ikkinçi server yubora olmadi: uning
// ogohlantirişini birinçisining muvaffaqiyatli yakuni öçirmaydi.
func TestExchange_LaterSendErrorStays(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		two, pulled, calls := hq.peer(), false, 0
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/import") {
				calls++
				return calls == 1
			}
			if !pulled && strings.HasSuffix(r.URL.Path, "/export") {
				pulled = true
				if code, b := two.try("POST", "documents/CashIn", map[string]any{"header": map[string]any{"date": twoJan2, "amount": "4"}}); code != http.StatusCreated {
					t.Errorf("yangi hujjat: %d %v", code, b)
				}
				if code, b := two.try("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code < 300 {
					t.Errorf("ikkinçi server: %d %v", code, b)
				}
			}
			return true
		})})
		hq.doc("CashIn", "3", twoJan2, true)
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil || r["receive_error"] != nil {
			t.Errorf("birinçi server: %v %v", r["busy"], r["receive_error"])
		}
		if s, _ := nodeErrors(hq); s != "exchange_unreachable" {
			t.Errorf("ikkinçi serverning ogohlantirişi: %q", s)
		}
		send(hq, br)
		send(br, hq)
		if s, _ := nodeErrors(hq); s != "" {
			t.Errorf("özgariş yetib borgandan keyin: %q", s)
		}
	})
}

// hookLast - jurnal raqami söralgan payt bir marta boşqa iş bajariladi.
type hookLast struct {
	storage.Engine
	storage.ChangeLog
	storage.SettingsStore
	storage.SettingsLister
	hook func()
}

func (l *hookLast) MaxChangeSeq(ctx context.Context) (int64, error) {
	if do := l.hook; do != nil {
		l.hook = nil
		do()
	}
	return l.ChangeLog.MaxChangeSeq(ctx)
}

// Bitta tugunni ikki server bir vaqtda qöşdi, birinçisi unga xabar ham tuzib ulgurdi. Ikkinçisi yuborilganlar tarixini öçirmaydi: aks
// holda tugunning tasdig'i begona körinib, baza tiklangan hisoblanardi.
func TestExchange_NodeCreatedTwice(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		hq.ok("DELETE", "exchange/Branches/nodes/B1", nil)
		id := hq.doc("CashIn", "3", twoJan2, true)
		two, s := hq.peer(), hq.srv.Store
		var file map[string]any
		hq.srv.Store = &hookLast{Engine: s, ChangeLog: s.(storage.ChangeLog), SettingsStore: s.(storage.SettingsStore), SettingsLister: s.(storage.SettingsLister), hook: func() {
			if code, b := two.try("PUT", "exchange/Branches/nodes/B1", map[string]any{"title": "birinçi", "user": "almaşuv"}); code != http.StatusCreated {
				t.Errorf("birinçi server: %d %v", code, b)
			}
			_, file = two.try("GET", "exchange/Branches/nodes/B1/export", nil)
		}}
		if code, b := hq.call("PUT", "exchange/Branches/nodes/B1", map[string]any{"title": "ikkinçi"}); code != http.StatusOK || b["title"] != "ikkinçi" {
			t.Errorf("ikkinçi server: %d %v", code, b)
		}
		if n, err := hq.srv.exchangeNode(t.Context(), "Branches", "B1"); err != nil || n.SentUpto == 0 || n.LastExport == nil {
			t.Errorf("yuborilganlar yöqoldi: %+v %v", n, err)
		}
		br.ok("POST", "exchange/Branches/nodes/HQ/import", file)
		hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)
		send(br, hq)
		br.want("CashIn", id, "posted=true amount=3.00")
		notRestored(hq)
	})
}

// Bitta raqamli ikki fayl soati farqli ikki serverda tuzilgan, narigi bazaning eski tasdig'i esa ikkalasining orasiga tuşadi: u baribir
// bizning xabarimizniki emas. Öz xabarlarimizning birortasi ham, qança qayta tuzilmasin, begona körinmaydi.
func TestExchange_SentBetweenClocks(t *testing.T) {
	at := func(min int) *time.Time { x := time.Date(2027, 1, 2, 12, min, 0, 0, time.UTC); return &x }
	n := &exNode{AckedUpto: 90}
	n.sent(&exMessage{Upto: 100, Created: *at(0)})
	n.sent(&exMessage{Upto: 100, Created: *at(2)})
	if !n.foreign(100, at(1)) {
		t.Error("eski tasdiq öziniki deb olindi")
	}
	for i := 3; i < 50; i++ {
		n.sent(&exMessage{Upto: 100, Created: *at(i)})
	}
	for _, i := range []int{0, 2, 3, 20, 49} {
		if n.foreign(100, at(i)) {
			t.Errorf("%d-daqiqadagi öz xabari begona", i)
		}
	}
	if !n.foreign(100, at(50)) {
		t.Error("tuzilmagan xabar öziniki deb olindi")
	}
	if len(n.Sent) != 1 || len(n.Sent[0].At) > exchangeTimesLimit {
		t.Errorf("röyxat: %+v", n.Sent)
	}
}

// Markaz filial tugunini qayta oçdi (jurnali filial olganidan oldinda) va töliq xabar yetib bormasidan nusxadan tiklandi. Filial sog'lom:
// u markaz tasdiq olmagan raqam uçun tiklangan hisoblanmaydi.
func TestExchange_NodeReopenedThenRestored(t *testing.T) {
	for _, center := range []bool{false, true} {
		for _, first := range []string{"HQ", "B1"} {
			t.Run(fmt.Sprintf("markaz=%v/birinçi %s", center, first), func(t *testing.T) { nodeReopened(t, center, first == "HQ") })
		}
	}
}

func nodeReopened(t *testing.T, center, hqFirst bool) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		hq.ok("PUT", "exchange/Branches/self", map[string]any{"code": "HQ", "title": "", "center": center})
		synced(hq, br)
		id := hq.doc("CashIn", "3", twoJan2, true)
		mine := br.doc("CashIn", "4", twoJan2, true)
		hq.ok("DELETE", "exchange/Branches/nodes/B1", nil)
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"title": "B1"})
		if err := hq.srv.Store.(storage.SettingsStore).SetSetting(t.Context(), storage.SettingRestored, "x"); err != nil {
			t.Fatal(err)
		}
		if hqFirst {
			send(hq, br)
		}
		for range 3 {
			send(br, hq)
			send(hq, br)
		}
		send(br, hq)
		if n, err := br.srv.exchangeNode(t.Context(), "Branches", "HQ"); err != nil || n.Log != 0 {
			t.Errorf("filial tiklangan deb olindi: %+v %v", n, err)
		}
		br.want("CashIn", id, "posted=true amount=3.00")
		hq.want("CashIn", mine, "posted=true amount=4.00")
		for _, e := range []*repostEnv{hq, br} {
			if nodes, err := e.srv.exchangeNodes(t.Context()); err != nil || nodes["Branches"][0].Restored || nodes["Branches"][0].FullPending || nodes["Branches"][0].AckedStart {
				t.Errorf("almaşuv tinmadi: %+v %v", nodes["Branches"][0], err)
			}
		}
		if got := metCount(hq) + metCount(br); got != 0 {
			t.Errorf("uçraşuv yozuvlari: %d", got)
		}
	})
}

// hookPurge - sinxronlaşning oxirgi işidan (jurnalni tozalaş) keyin bir marta boşqa iş bajariladi.
type hookPurge struct {
	storage.Engine
	storage.ChangeLog
	storage.SettingsStore
	storage.SettingsLister
	armed atomic.Bool
	hook  func()
}

func (l *hookPurge) PurgeChanges(ctx context.Context, upto int64) error {
	err := l.ChangeLog.PurgeChanges(ctx, upto)
	if l.armed.CompareAndSwap(true, false) {
		l.hook()
	}
	return err
}

// Hamma özgariş yetkazildi, yakun yozilişidan sal oldin ikkinçi server ulana olmadi. Yuborilmagan narsa yöq: ogohlantiriş qolmaydi.
func TestExchange_LateSendErrorNothingLeft(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		two, s, down, failed := hq.peer(), hq.srv.Store, false, ""
		h := &hookPurge{Engine: s, ChangeLog: s.(storage.ChangeLog), SettingsStore: s.(storage.SettingsStore), SettingsLister: s.(storage.SettingsLister)}
		h.hook = func() {
			down = true
			if code, b := two.try("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code < 300 {
				t.Errorf("ikkinçi server: %d %v", code, b)
			}
			down = false
			failed, _ = nodeErrors(two)
		}
		hq.srv.Store = h
		exports := 0
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(r *http.Request) bool {
			if !down && strings.HasSuffix(r.URL.Path, "/export") {
				if exports++; exports == 1 {
					h.armed.Store(true)
				}
			}
			return !down
		})})
		hq.doc("CashIn", "3", twoJan2, true)
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil || r["receive_error"] != nil {
			t.Errorf("birinçi server: %v %v", r["busy"], r["receive_error"])
		}
		if s, _ := nodeErrors(hq); s != "" || failed == "" {
			t.Errorf("ogohlantiriş: %q, oldin %q", s, failed)
		}
	})
}
