package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// shortExchangeTimeout - bazalar bir-birini kutib qolsa, test 5 daqiqa emas, 10 soniyada yiqiladi.
func shortExchangeTimeout(t *testing.T) {
	old := exchangeHTTP
	short := *old
	short.Timeout = 10 * time.Second
	exchangeHTTP = &short
	t.Cleanup(func() { exchangeHTTP = old })
}

// relay - to bazasining manzili: har sörovdan oldin before çaqiriladi, false qaytarsa sörov yetib bormaydi.
func relay(t *testing.T, to *repostEnv, before func(r *http.Request) bool) string {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !before(r) {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		to.ts.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	return ts.URL
}

// try - call'ning boşqa gorutina uçun turi: aloqa xatosi testni u yerda töxtatmaydi, kod 0 bölib qaytadi.
func (e *repostEnv) try(method, path string, body any) (code int, b map[string]any) {
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, map[string]any{"error": err.Error()}
	}
	req, err := http.NewRequest(method, e.ts.URL+"/api/v1/"+path, bytes.NewReader(raw))
	if err != nil {
		return 0, map[string]any{"error": err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, map[string]any{"error": err.Error()}
	}
	defer resp.Body.Close()
	_ = json.NewDecoder(resp.Body).Decode(&b) // 204 javobida mazmun yöq
	return resp.StatusCode, b
}

// result - gorutina natijasi; u hali boşlanmagan bölsa ham test çeksiz kutmaydi.
func result[T any](t *testing.T, ch <-chan T) (v T) {
	t.Helper()
	select {
	case v = <-ch:
	case <-time.After(30 * time.Second):
		t.Fatal("30 soniyada natija kelmadi")
	}
	return v
}

// Ikki baza bir vaqtda bir-biriga /sync qiladi (O84): birinçi xabarlar yölda uçraşadi. Avval har biri narigisining javobini öz
// qulfi ostida kutar, ikkalasi ham sörov muddatigaça (5 daqiqa) turib qolardi.
func TestExchange_SyncBothWays(t *testing.T) {
	shortExchangeTimeout(t)
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		both := hq.doc("CashIn", "10", twoJan2, true)
		send(hq, br)
		send(br, hq)

		var arrived atomic.Int32
		met := make(chan struct{}) // ikkala baza ham birinçi xabarini yubordi
		via := func(to *repostEnv) string {
			var first sync.Once
			return relay(t, to, func(*http.Request) bool {
				first.Do(func() {
					if arrived.Add(1) == 2 {
						close(met)
					}
					select {
					case <-met:
					case <-time.After(5 * time.Second):
						t.Error("ikkinçi baza xabar yubormadi")
					}
				})
				return true
			})
		}
		hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": via(br)})
		br.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"url": via(hq)})

		fromHQ := hq.doc("CashIn", "1", "2026-01-03T09:00:00Z", true)
		fromBR := br.doc("CashIn", "2", "2026-01-04T09:00:00Z", true)
		for e, a := range map[*repostEnv]string{hq: "11", br: "12"} {
			e.ok("POST", "documents/CashIn/"+both+"/repost", map[string]any{"header": map[string]any{"amount": a}})
		}
		done := make(chan string, 2)
		for e, node := range map[*repostEnv]string{hq: "B1", br: "HQ"} {
			go func() {
				code, r := e.try("POST", "exchange/Branches/nodes/"+node+"/sync", map[string]any{})
				if code != http.StatusOK || r["busy"] != nil {
					done <- fmt.Sprintf("%s ga sinxronlaş: %d %v", node, code, r)
					return
				}
				done <- ""
			}()
		}
		for range 2 {
			if s := result(t, done); s != "" {
				t.Fatal(s)
			}
		}
		for _, e := range []*repostEnv{hq, br} { // ikkala tomonning yangi hujjati ham yetib bordi
			e.want("CashIn", fromHQ, "posted=true amount=1.00")
			e.want("CashIn", fromBR, "posted=true amount=2.00")
		}
		hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		if a, b := hq.cashDoc(both), br.cashDoc(both); a != b {
			t.Errorf("ikkala bazada tahrirlangan hujjat: %s, %s", a, b)
		}
	})
}

// Xabar yölda ekan narigi baza öznikini yubordi, lekin bizdan ololmadi. Eskirgan xabar qabul qilinmaydi: yangisi öşa
// sinxronlaşning özida yuboriladi. Birinçi, töliq xabar ham: almaşuvdan oldin yozilgan hujjatlarning jurnalda raqami yöq.
func TestExchange_SyncResendsLateMessage(t *testing.T) {
	shortExchangeTimeout(t)
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprintf("töliq=%v", full), func(t *testing.T) {
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				if !full {
					send(hq, br)
					send(br, hq)
				}
				br.ok("PUT", "exchange/Branches/nodes/HQ", map[string]any{"url": relay(t, hq, func(r *http.Request) bool { return r.Method == http.MethodPost })})
				var first sync.Once
				hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(*http.Request) bool {
					first.Do(func() {
						if code, r := br.try("POST", "exchange/Branches/nodes/HQ/sync", map[string]any{}); code < 300 {
							t.Errorf("filial markazdan ololmasligi kerak edi: %v", r)
						}
					})
					return true
				})})
				fromHQ := hq.doc("CashIn", "1", "2026-01-03T09:00:00Z", true)
				if full {
					if _, err := hq.srv.Store.(*sqlite.Engine).DB().Exec("DELETE FROM irmoq_changes"); err != nil {
						t.Fatal(err)
					}
				}
				fromBR := br.doc("CashIn", "2", "2026-01-04T09:00:00Z", true)
				r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
				if sent := r["sent"].([]any); len(sent) != 2 || sent[0].(map[string]any)["skipped"] != true {
					t.Errorf("yuborilgani: %v", sent)
				}
				hq.want("CashIn", fromBR, "posted=true amount=2.00")
				br.want("CashIn", fromHQ, "posted=true amount=1.00")
			})
		})
	}
}

// Sinxronlaş ketayotganda tugun va şu bazaning sozlamasi özgarmaydi: aks holda eski manzildan kelgan xabar yangi tugunniki bölib
// yozilardi (Codex topilmasi, 2027-01-01). Özgartiriş sinxronlaş tugaşini kutadi, xabar qabul qiliş esa yöq.
func TestExchange_SyncHoldsNodeSettings(t *testing.T) {
	shortExchangeTimeout(t)
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		send(hq, br)
		send(br, hq)
		changes := map[string]func() (int, map[string]any){
			"şu baza": func() (int, map[string]any) {
				return hq.try("PUT", "exchange/Branches/self", map[string]any{"code": "HQ", "title": "Yangi"})
			},
			"tugun": func() (int, map[string]any) {
				return hq.try("PUT", "exchange/Branches/nodes/B1", map[string]any{"title": "Yangi", "url": br.ts.URL})
			},
			"öçiriş": func() (int, map[string]any) { return hq.try("DELETE", "exchange/Branches/nodes/B1", nil) },
		}
		for _, name := range []string{"şu baza", "tugun", "öçiriş"} {
			done := make(chan int, 1)
			var first sync.Once
			hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": relay(t, br, func(*http.Request) bool {
				first.Do(func() {
					go func() {
						code, _ := changes[name]()
						done <- code
					}()
					select {
					case code := <-done:
						t.Errorf("%s: sinxronlaş ketayotganda özgardi (%d)", name, code)
						done <- code
					case <-time.After(300 * time.Millisecond):
					}
				})
				return true
			})})
			if code, r := hq.call("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); code != http.StatusOK {
				t.Fatalf("%s: sinxronlaş: %d %v", name, code, r)
			}
			if c := result(t, done); c < 200 || c >= 300 {
				t.Errorf("%s: %d", name, c)
			}
		}
	})
}

// Har xabarimiz yölda ekan narigi baza öz xabarini yetkazadi va bizniki eskiradi: narigi baza uni qabul qilmaydi. Sinxronlaş buni
// aytadi (avval muvaffaqiyatli körinardi), çeksiz qayta yuboravermaydi va narigi bazaning özgarişlarini baribir oladi.
func TestExchange_SyncReportsUndelivered(t *testing.T) {
	onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
		synced(hq, br)
		busy := outrun(t, hq, br)
		fromHQ := hq.doc("CashIn", "3", "2026-01-03T09:00:00Z", true)
		fromBR := br.doc("CashIn", "4", "2026-01-04T09:00:00Z", true)
		r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
		if b, _ := r["busy"].(map[string]any); b["code"] != "exchange_undelivered" {
			t.Errorf("sabab: %v", r["busy"])
		}
		if sent := r["sent"].([]any); len(sent) != 1+exchangeLateRetries {
			t.Errorf("%d marta yuborildi, kutilgan %d", len(sent), 1+exchangeLateRetries)
		}
		hq.want("CashIn", fromBR, "posted=true amount=4.00")
		if code, _ := br.call("GET", "documents/CashIn/"+fromHQ, nil); code != http.StatusNotFound {
			t.Errorf("hujjat yetib borgan: %d", code)
		}
		busy.Store(false)
		if r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{}); r["busy"] != nil {
			t.Errorf("ikkinçi sinxronlaş: %v", r["busy"])
		}
		br.want("CashIn", fromHQ, "posted=true amount=3.00")
	})
}

// Bazalardan biri eski nusxadan tiklangan (`-restore` belgisisiz): sinxronlaşning özi buni sezadi va ikkala tomonning özgarişlari
// şu sinxronlaşda yetib boradi, ogohlantiriş yöq.
func TestExchange_SyncHealsRestored(t *testing.T) {
	for name, restore := range map[string]func(hq, br *repostEnv) error{
		"qabul raqami orqada": func(hq, _ *repostEnv) error {
			_, err := hq.srv.updateNode(t.Context(), "Branches", "B1", func(n *exNode) { n.ReceivedUpto = 0 })
			return err
		},
		"jurnal orqada": func(_, br *repostEnv) error {
			_, err := br.srv.updateNode(t.Context(), "Branches", "HQ", func(n *exNode) { n.ReceivedUpto = 1e6 })
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				synced(hq, br)
				hq.ok("PUT", "exchange/Branches/nodes/B1", map[string]any{"url": br.ts.URL})
				for _, edit := range []bool{false, true} {
					if err := restore(hq, br); err != nil {
						t.Fatal(err)
					}
					var fromHQ, fromBR string
					if edit {
						fromHQ = hq.doc("CashIn", "3", "2026-01-03T09:00:00Z", true)
						fromBR = br.doc("CashIn", "4", "2026-01-04T09:00:00Z", true)
					}
					r := hq.ok("POST", "exchange/Branches/nodes/B1/sync", map[string]any{})
					if s, rec := nodeErrors(hq); r["busy"] != nil || r["receive_error"] != nil || s != "" || rec != "" {
						t.Errorf("edit=%v: %v %v, saqlangan: %q %q", edit, r["busy"], r["receive_error"], s, rec)
					}
					if edit {
						hq.want("CashIn", fromBR, "posted=true amount=4.00")
						br.want("CashIn", fromHQ, "posted=true amount=3.00")
					}
				}
			})
		})
	}
}
