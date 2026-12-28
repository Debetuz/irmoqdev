package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/postgres"
)

// Almaşuv xabari qöllanayotganda xodim öşa hujjatni saqladi. Avval saqlaş qabul qilinib, xodim kelişuvsiz yozgan mazmun
// ötkazilib ketardi (0.62, tekşiruv 1-topilmasi). Endi hujjat tahrirdagidek band, oçiş esa tugaşini kutadi.
func TestExchange_EditDuringImport(t *testing.T) {
	const jan2, jan5 = "2026-01-02T09:00:00Z", "2026-01-05T09:00:00Z"
	for name, hook := range map[string]func(*Server) *func(){
		"bekor qilingaç": func(s *Server) *func() { return &s.editPause },
		"yozilgaç":       func(s *Server) *func() { return &s.editWritten },
	} {
		t.Run(name, func(t *testing.T) {
			onExchangeBases(t, func(t *testing.T, hq, br *repostEnv) {
				hq.doc("CashIn", "10", jan2, true)
				out := hq.doc("CashOut", "4", jan5, true)
				send(hq, br)
				hq.ok("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "6"}})

				fired, opened := false, make(chan map[string]any, 1)
				*hook(br.srv) = func() {
					if fired {
						return
					}
					fired = true
					code, b := br.call("PUT", "documents/CashOut/"+out, map[string]any{"header": map[string]any{"amount": "9"}})
					if code != http.StatusConflict || b["code"] != "document_busy" {
						t.Errorf("almaşuv paytida saqlaş: %d %v", code, b)
					}
					if code, b := br.call("POST", "documents/CashOut/"+out+"/post", map[string]any{}); code != http.StatusConflict || b["code"] != "document_busy" {
						t.Errorf("almaşuv paytida ötkaziş: %d %v", code, b)
					}
					go func() {
						_, b := br.call("GET", "documents/CashOut/"+out, nil)
						opened <- b
					}()
					select {
					case b := <-opened:
						t.Errorf("oçiş oraliq holatni körsatdi: %v", b["header"])
						opened <- b
					case <-time.After(100 * time.Millisecond):
					}
				}
				send(hq, br)
				if !fired {
					t.Fatal("xabar qöllanmadi")
				}
				h, _ := (<-opened)["header"].(map[string]any)
				if h["posted"] != true || h["amount"] != "6.00" {
					t.Errorf("oçilgan hujjat: posted=%v amount=%v", h["posted"], h["amount"])
				}
				br.want("CashOut", out, "posted=true amount=6.00")
				br.is("qoldiq", br.cash(), "4.00")
				br.clean("almaşuvdan keyin")
				// Tugagaç hujjat böş.
				br.ok("POST", "documents/CashOut/"+out+"/repost", map[string]any{"header": map[string]any{"amount": "7"}})
				br.want("CashOut", out, "posted=true amount=7.00")
			})
		})
	}
}

// earlyStore - test hujjat öqilişidan bir zum oldin aralaşadi.
type earlyStore struct {
	storage.Engine
	storage.SettingsStore
	before func(table string)
}

func (f *earlyStore) Find(ctx context.Context, q storage.Query) ([]storage.Record, error) {
	if f.before != nil {
		f.before(q.Table)
	}
	return f.Engine.Find(ctx, q)
}

// Hujjat oçilayotganda, qulf tekşirilgaç, tahriri boşlandi: oçiş uni kutmaydi va oldingi ötkazilgan holatni körsatadi.
func TestDocumentGet_EditStartsMeanwhile(t *testing.T) {
	onRepostBases(t, func(t *testing.T, e *repostEnv) {
		in := e.doc("CashIn", "10", "2026-01-02T09:00:00Z", true)
		fs := &earlyStore{Engine: e.srv.Store, SettingsStore: e.srv.Store.(storage.SettingsStore)}
		e.srv.Store = fs
		paused, goOn, edited := make(chan struct{}), make(chan struct{}), make(chan int, 1)
		e.srv.editPause = func() { close(paused); <-goOn }
		fs.before = func(table string) {
			if table != postgres.DocumentTable("CashIn") {
				return
			}
			fs.before = nil
			go func() {
				code, _ := callCtx(context.Background(), "POST", e.ts.URL+"/api/v1/documents/CashIn/"+in+"/repost", map[string]any{"header": map[string]any{"amount": "11"}})
				edited <- code
			}()
			<-paused
		}
		e.want("CashIn", in, "posted=true amount=10.00")
		close(goOn)
		if code := <-edited; code != http.StatusOK {
			t.Errorf("tahrir: %d", code)
		}
		e.want("CashIn", in, "posted=true amount=11.00")
	})
}

// Puldagi ulaniş bitta: xabar qöllanayotgan tranzaksiya içida ikkinçi ulaniş söralmaydi. Avval özgargan maʼlumotnoma elementi
// puldan öqilardi: import özini kutib qolar, bekor qilingan hujjatlar esa ötkazilmagan holda turardi.
func TestExchange_ImportPoolOfOne(t *testing.T) {
	const jan2 = "2026-01-02T09:00:00Z"
	onExchangeBasesWith(t, func(fs fstest.MapFS) {
		fs["exchange/branches.yaml"] = &fstest.MapFile{Data: []byte("kind: exchange_plan\nname: Branches\ncontent: [Catalog.Items, Document.CashIn]\n")}
	}, func(t *testing.T, hq, br *repostEnv) {
		item := hq.create("catalogs/Items", map[string]any{"title": "Un"})
		in := hq.doc("CashIn", "10", jan2, true)
		send(hq, br)
		hq.ok("PUT", "catalogs/Items/"+item, map[string]any{"title": "Şakar", "version": hq.ok("GET", "catalogs/Items/"+item, nil)["version"]})
		added := hq.create("catalogs/Items", map[string]any{"title": "Tuz"})
		hq.ok("POST", "documents/CashIn/"+in+"/repost", map[string]any{"header": map[string]any{"amount": "12"}})
		msg := hq.ok("GET", "exchange/Branches/nodes/B1/export", nil)

		db, _ := storeDB(br.srv)
		db.SetMaxOpenConns(1)
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		code, b := callCtx(ctx, "POST", br.ts.URL+"/api/v1/exchange/Branches/nodes/HQ/import", msg)
		db.SetMaxOpenConns(4)
		if err := db.PingContext(t.Context()); err != nil { // kutib qolgan sörov bölsa yangi ulaniş unga ötadi
			t.Error(err)
		}
		if code != http.StatusOK {
			t.Fatalf("import: %d %v", code, b)
		}
		for id, title := range map[string]string{item: "Şakar", added: "Tuz"} {
			br.is("tovar", fmt.Sprint(br.ok("GET", "catalogs/Items/"+id, nil)["title"]), title)
		}
		br.want("CashIn", in, "posted=true amount=12.00")
		br.is("qoldiq", br.cash(), "12.00")
		br.clean("almaşuvdan keyin")
	})
}
