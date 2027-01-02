package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// B72: jonli ro'yxat va bildirishnomalar (SSE).

func liveSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"catalogs/goods.yaml":    &fstest.MapFile{Data: []byte("kind: catalog\nname: Goods\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"catalogs/secrets.yaml":  &fstest.MapFile{Data: []byte("kind: catalog\nname: Secrets\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/stock.yaml":   &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\nlock_order: [good]\ndimensions:\n  - {name: good, type: ref, ref: Catalog.Goods}\nresources:\n  - {name: qty, type: decimal, precision: 15, scale: 3}\n")},
		"documents/receipt.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Receipt\nheader:\n  - {name: good, type: ref, ref: Catalog.Goods}\npost_registers: [Stock]\nscript_inline: |\n  movements.Stock.add({good: header.good, qty: decimal(\"1\"), movement_kind: \"receipt\"})\n  notify(\"*\", \"kirim o'tkazildi\")\n")},
		"processors/hello.yaml":  &fstest.MapFile{Data: []byte("kind: processor\nname: Hello\nparams:\n  - {name: who, type: string, length: 20}\nscript_inline: |\n  catalogs.Goods.add({title: \"P-\" + params.who})\n  notify(\"role:Keeper\", \"salom \" + params.who)\n  notify(\"boss\", \"faqat boss\")\n")},
		"roles/keeper.yaml":      &fstest.MapFile{Data: []byte("kind: role\nname: Keeper\npermissions:\n  catalogs: {Goods: [read, write]}\n  processors: {Hello: [run]}\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

type sseEvent struct {
	Type string
	Data map[string]any
}

// sseOpen — /api/v1/events oqimini ochadi, hodisalarni kanalga beradi ("ready" kutiladi).
func sseOpen(t *testing.T, base, token string) (<-chan sseEvent, func()) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, base+"/api/v1/events", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("events: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	ch := make(chan sseEvent, 64)
	go func() {
		defer close(ch)
		sc := bufio.NewScanner(resp.Body)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "event: "):
				ev.Type = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev.Data)
			case line == "" && ev.Type != "":
				ch <- ev
				ev = sseEvent{}
			}
		}
	}()
	if ev := sseNext(t, ch); ev.Type != "ready" {
		t.Fatalf("birinchi hodisa ready emas: %v", ev)
	}
	return ch, func() { resp.Body.Close() }
}

func sseNext(t *testing.T, ch <-chan sseEvent) sseEvent {
	t.Helper()
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("oqim yopildi")
		}
		return ev
	case <-time.After(3 * time.Second):
		t.Fatal("hodisa kelmadi")
	}
	return sseEvent{}
}

func sseNone(t *testing.T, ch <-chan sseEvent) {
	t.Helper()
	select {
	case ev := <-ch:
		t.Fatalf("kutilmagan hodisa: %v", ev)
	case <-time.After(300 * time.Millisecond):
	}
}

func postClient(t *testing.T, url, client string, body any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(clientHdr, client)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode/100 != 2 {
		t.Fatalf("%s: %d %v", url, resp.StatusCode, out)
	}
	return out
}

func TestSQLite_LiveEvents(t *testing.T) {
	runLiveEvents(t, testServerSQLiteReg(t, liveSchema(t), nil, nil))
}

func TestIntegration_LiveEvents(t *testing.T) {
	runLiveEvents(t, testServerPostgresReg(t, liveSchema(t), nil, nil))
}

func runLiveEvents(t *testing.T, ts *httptest.Server) {
	ch, closeFn := sseOpen(t, ts.URL, "")
	defer closeFn()

	// Ma'lumotnoma elementi - o'zgarish hodisasi id va yorliq bilan.
	g := postClient(t, ts.URL+"/api/v1/catalogs/Goods", "tab-1", map[string]any{"title": "Daftar"})
	ev := sseNext(t, ch)
	if ev.Type != "change" || ev.Data["kind"] != "catalog" || ev.Data["object"] != "Goods" || ev.Data["id"] != g["id"] || ev.Data["action"] != "create" || ev.Data["client"] != "tab-1" {
		t.Fatalf("catalog change: %v", ev)
	}

	// Hujjat: yaratish, o'tkazish -> hujjat + registr hodisalari, keyin skriptdagi notify.
	d := postClient(t, ts.URL+"/api/v1/documents/Receipt", "", map[string]any{"header": map[string]any{"good": g["id"]}, "sections": map[string]any{}})
	if ev := sseNext(t, ch); ev.Data["kind"] != "document" || ev.Data["action"] != "create" {
		t.Fatalf("doc create: %v", ev)
	}
	postClient(t, ts.URL+"/api/v1/documents/Receipt/"+d["id"].(string)+"/post", "", map[string]any{"period": "2026-12-01T10:00:00Z"})
	got := map[string]bool{}
	for i := 0; i < 3; i++ {
		ev := sseNext(t, ch)
		got[ev.Type+":"+sv(ev.Data["kind"])+":"+sv(ev.Data["message"])] = true
	}
	for _, want := range []string{"notify::kirim o'tkazildi", "change:document:", "change:register:"} {
		if !got[want] {
			t.Fatalf("o'tkazish hodisalari: %v (kutilgan %s)", got, want)
		}
	}

	// Ishlov: yaratilgan elementlar - ro'yxat hodisasi (id'siz); ochiq rejimda bildirishnomalar hammaga.
	postClient(t, ts.URL+"/api/v1/processors/Hello/run", "", map[string]any{"params": map[string]any{"who": "Ali"}})
	got = map[string]bool{}
	for i := 0; i < 3; i++ {
		ev := sseNext(t, ch)
		got[ev.Type+":"+sv(ev.Data["message"])+":"+sv(ev.Data["id"])] = true
	}
	if !got["change::"] || !got["notify:salom Ali:"] || !got["notify:faqat boss:"] {
		t.Fatalf("ishlov hodisalari: %v", got)
	}

	// Rad etilgan amal hech narsa yubormaydi.
	b, _ := json.Marshal(map[string]any{"title": "x", "nope": 1}) // noma'lum maydon - 400
	resp, err := http.Post(ts.URL+"/api/v1/catalogs/Goods", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	sseNone(t, ch)
}

// Ruxsat bo'yicha filtr va manzilli bildirishnoma; server to'xtaganda oqim yopiladi.
func TestSQLite_LiveEventsRBAC(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	var srv *Server
	ts := testServerSQLiteReg(t, liveSchema(t), nil, func(s *Server) { s.AuthPath = authPath; srv = s })
	base := ts.URL
	const pw = "correct-horse-1"
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %d %v", code, b)
	}
	admin := rbacLogin(t, base, "boss", pw)
	if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "keeper", "password": pw, "roles": []string{"Keeper"}}); code != http.StatusCreated {
		t.Fatalf("keeper: %d %v", code, b)
	}
	keeper := rbacLogin(t, base, "keeper", pw)
	req, _ := http.NewRequest(http.MethodGet, base+"/api/v1/events", nil)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tokensiz events: %v %v", resp, err)
	}
	kch, kclose := sseOpen(t, base, keeper)
	defer kclose()
	ach, aclose := sseOpen(t, base, admin)
	defer aclose()

	// Secrets - keeper o'qiy olmaydi: hodisa faqat adminga.
	if code, b := rbacCall(t, "POST", base+"/api/v1/catalogs/Secrets", admin, map[string]any{"title": "s"}); code != http.StatusCreated {
		t.Fatalf("secret: %d %v", code, b)
	}
	if ev := sseNext(t, ach); ev.Data["object"] != "Secrets" {
		t.Fatalf("admin: %v", ev)
	}
	sseNone(t, kch)

	// Ishlov keeper tomonidan: role:Keeper - keeper'ga (va adminga emas), "boss" - faqat adminga.
	if code, b := rbacCall(t, "POST", base+"/api/v1/processors/Hello/run", keeper, map[string]any{"params": map[string]any{"who": "Vali"}}); code != http.StatusOK {
		t.Fatalf("run: %d %v", code, b)
	}
	kgot, agot := map[string]bool{}, map[string]bool{}
	for i := 0; i < 2; i++ {
		ev := sseNext(t, kch)
		kgot[ev.Type+":"+sv(ev.Data["message"])] = true
	}
	for i := 0; i < 2; i++ {
		ev := sseNext(t, ach)
		agot[ev.Type+":"+sv(ev.Data["message"])] = true
	}
	if !kgot["notify:salom Vali"] || !kgot["change:"] || !agot["notify:faqat boss"] || !agot["change:"] {
		t.Fatalf("keeper %v, admin %v", kgot, agot)
	}
	sseNone(t, kch)

	// Server to'xtashi (Shutdown -> StopLive): oqimlar yopiladi.
	srv.StopLive()
	select {
	case _, ok := <-kch:
		for ok {
			_, ok = <-kch
		}
	case <-time.After(3 * time.Second):
		t.Fatal("StopLive oqimni yopmadi")
	}
}

func sv(v any) string {
	s, _ := v.(string)
	return s
}

// Antiviruslar jim ulanişni 15 soniyada uzadi: jonli oqim signali undan tez-tez bölişi şart.
func TestLivePing_ShorterThanProxyTimeout(t *testing.T) {
	if livePing > 12*time.Second {
		t.Fatalf("livePing %v - 15 soniyadan zaxira bilan qisqa bölişi kerak", livePing)
	}
}

// Bitta Idempotency-Key bilan bir vaqtda kelgan sörovlardan bittasi yaratadi, qolganlari uning javobini oladi: bekor bölgan
// tranzaksiyadagi id jonli hodisa bölib çiqmaydi.
func TestLiveEvents_ParallelReplay(t *testing.T) {
	for _, b := range rvBackends() {
		t.Run(b.name, func(t *testing.T) {
			h := &stepStore{}
			ts := b.open(t, liveSchema(t), func(s *Server) { h.wrap(s); s.Store = idemStepStore{h, h.Engine.(storage.IdempotencyStore)} })
			events, off := sseOpen(t, ts.URL, "")
			defer off()
			// Ikkala sörov kalitni "yöq" deb topgandan keyin tranzaksiya oçadi.
			var both sync.WaitGroup
			both.Add(2)
			var n atomic.Int32
			h.at = func(s string) {
				if s == "begin" && n.Add(1) <= 2 {
					both.Done()
					both.Wait()
				}
			}
			ids := make([]string, 2)
			var wg sync.WaitGroup
			for i := range ids {
				wg.Add(1)
				go func() {
					defer wg.Done()
					code, m, _ := idemDo(t, ts.URL+"/api/v1/catalogs/Goods", "k1", `{"title":"a"}`)
					if code != http.StatusCreated {
						t.Errorf("%d %v", code, m)
						return
					}
					ids[i] = m["id"].(string)
				}()
			}
			wg.Wait()
			if ids[0] != ids[1] {
				t.Fatalf("ikki yozuv: %v", ids)
			}
			if ev := sseNext(t, events); ev.Data["id"] != ids[0] {
				t.Errorf("hodisa %v, yozuv %s", ev.Data, ids[0])
			}
			sseNone(t, events)
		})
	}
}

type idemStepStore struct {
	*stepStore
	storage.IdempotencyStore
}

// Fayl qöşilsa yoki öçirilsa boşqa oynalarga hodisa boradi: u yerdagi fayllar röyxati eskirib qolmasin.
func TestSQLite_FileEvents(t *testing.T) {
	runFileEvents(t, testServerSQLiteReg(t, liveSchema(t), nil, nil))
}

func TestIntegration_FileEvents(t *testing.T) {
	runFileEvents(t, testServerPostgresReg(t, liveSchema(t), nil, nil))
}

func runFileEvents(t *testing.T, ts *httptest.Server) {
	good := postClient(t, ts.URL+"/api/v1/catalogs/Goods", "", map[string]any{"title": "Qalam"})["id"]
	for _, c := range []struct {
		kind, object string
		body         map[string]any
	}{
		{"catalog", "Goods", map[string]any{"title": "Daftar"}},
		{"document", "Receipt", map[string]any{"header": map[string]any{"good": good}, "sections": map[string]any{}}},
	} {
		url := ts.URL + "/api/v1/" + c.kind + "s/" + c.object
		id := postClient(t, url, "", c.body)["id"].(string)
		url += "/" + id + "/attachments"
		ch, closeFn := sseOpen(t, ts.URL, "")
		defer closeFn()
		files := func(what string) {
			t.Helper()
			ev := sseNext(t, ch)
			if ev.Type != "change" || ev.Data["kind"] != c.kind || ev.Data["object"] != c.object || ev.Data["id"] != id || ev.Data["action"] != "files" {
				t.Errorf("%s, %s: %v", c.object, what, ev)
			}
		}
		code, a := uploadAs(t, url, "", "asos.txt", []byte("x"))
		if code != http.StatusCreated {
			t.Fatalf("%s, fayl: %d %v", c.object, code, a)
		}
		files("qöşildi")
		if resp, b := doJSON(t, "DELETE", url+"/"+a["id"].(string), nil); resp.StatusCode/100 != 2 {
			t.Fatalf("%s, öçiriş: %d %v", c.object, resp.StatusCode, b)
		}
		files("öçirildi")
		if resp, b := doJSON(t, "DELETE", url+"/"+a["id"].(string), nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s, yöq faylni öçiriş: %d %v", c.object, resp.StatusCode, b)
		}
		sseNone(t, ch)
		closeFn()
	}
}
