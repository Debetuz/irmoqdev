package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Outbox (2026-12-07): xabar o'tkazish tranzaksiyasida yoziladi, Commit'dan keyin yuboriladi, qayta urinish,
// Idempotency-Key, kalit bo'yicha takrorlanmaslik, Unpost - kutayotganlar bekor. Ikkala backend.

const outboxDocYAML = `kind: document
name: Invoice
header:
  - {name: title, type: string, length: 50}
  - {name: amount, type: decimal, precision: 15, scale: 2}
script_inline: |
  if header.title == "fail" { reject("rad") }
  outbox.send("soliq", {path: "/inv", body: {title: header.title, amount: decimal(header.amount)}, key: "inv-" + document_id})
`

func outboxSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"app.yaml":               &fstest.MapFile{Data: []byte("kind: app\noutbox_endpoints:\n  - {name: soliq, synonyms: {ru: \"Налоговая\"}}\n")},
		"documents/invoice.yaml": &fstest.MapFile{Data: []byte(outboxDocYAML)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

type outboxFake struct {
	mu     sync.Mutex
	codes  []int // navbatdagi javob kodlari (tugasa 200)
	reqs   []map[string]string
	server *httptest.Server
}

func newOutboxFake(t *testing.T) *outboxFake {
	f := &outboxFake{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.reqs = append(f.reqs, map[string]string{"path": r.URL.Path, "method": r.Method, "key": r.Header.Get("Idempotency-Key"),
			"auth": r.Header.Get("Authorization"), "ctype": r.Header.Get("Content-Type"), "body": string(b)})
		code := 200
		if len(f.codes) > 0 {
			code, f.codes = f.codes[0], f.codes[1:]
		}
		f.mu.Unlock()
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *outboxFake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs)
}

func TestSQLite_Outbox(t *testing.T) {
	clk := &testClock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	runOutbox(t, testServerSQLiteReg(t, outboxSchema(t), clk.now, nil), clk)
}

func TestIntegration_Outbox(t *testing.T) {
	clk := &testClock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	runOutbox(t, testServerPostgresReg(t, outboxSchema(t), clk.now, nil), clk)
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *testClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func runOutbox(t *testing.T, ts *httptest.Server, clk *testClock) {
	base := ts.URL + "/api/v1"
	fake := newOutboxFake(t)
	list := func(q string) []map[string]any {
		t.Helper()
		resp, err := http.Get(base + "/outbox" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out []map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	deliver := func() int {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+"/outbox/deliver", map[string]any{})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("deliver: %d %v", resp.StatusCode, b)
		}
		return int(b["attempts"].(float64))
	}
	invoice := func(title string) (string, int) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+"/documents/Invoice", map[string]any{"header": map[string]any{"title": title, "amount": "12.50"}, "sections": map[string]any{}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create: %d %v", resp.StatusCode, b)
		}
		id := b["id"].(string)
		resp, _ = doJSON(t, http.MethodPost, base+"/documents/Invoice/"+id+"/post", map[string]any{"period": "2026-12-07T10:00:00Z"})
		return id, resp.StatusCode
	}

	// Manzil sozlanmagan bo'lsa ham xabar navbatga tushadi; yuborish - keyinroq qayta urinish.
	id1, code := invoice("A")
	if code != http.StatusOK {
		t.Fatalf("post: %d", code)
	}
	msgs := list("")
	if len(msgs) != 1 || msgs[0]["status"] != "pending" || msgs[0]["recorder_id"] != id1 || msgs[0]["key"] != "inv-"+id1 {
		t.Fatalf("navbat: %v", msgs)
	}
	if deliver() != 1 {
		t.Fatal("sozlanmagan manzilga urinish bo'lmadi")
	}
	if m := list("")[0]; m["status"] != "pending" || !strings.Contains(m["last_error"].(string), "sozlanmagan") {
		t.Fatalf("sozlanmagan: %v", m)
	}

	// Rad etilgan o'tkazish - xabar yo'q (tranzaksiya bilan birga bekor).
	if _, code := invoice("fail"); code == http.StatusOK {
		t.Fatal("rad etilishi kerak edi")
	}
	if n := len(list("")); n != 1 {
		t.Fatalf("rad etilgan o'tkazish xabar qoldirdi: %d", n)
	}

	// Sozlash: kalit javobda qaytarilmaydi.
	resp, ep := doJSON(t, http.MethodPut, base+"/outbox/endpoints/soliq", map[string]any{"url": fake.server.URL + "/api", "headers": map[string]any{"Authorization": "Bearer secret"}})
	if resp.StatusCode != http.StatusOK || strings.Contains(outboxJSONText(ep), "secret") {
		t.Fatalf("endpoint put: %d %v", resp.StatusCode, ep)
	}
	resp, eps := doJSON(t, http.MethodGet, base+"/outbox/endpoints", nil)
	if resp.StatusCode != http.StatusOK || strings.Contains(outboxJSONText(eps), "secret") || !strings.Contains(outboxJSONText(eps), "Authorization") {
		t.Fatalf("endpoints: %v", eps)
	}
	// Sarlavha qiymatini saqlab (null) URL'ni o'zgartirish.
	if resp, b := doJSON(t, http.MethodPut, base+"/outbox/endpoints/soliq", map[string]any{"url": fake.server.URL + "/api", "headers": map[string]any{"Authorization": nil}}); resp.StatusCode != http.StatusOK {
		t.Fatalf("endpoint put 2: %d %v", resp.StatusCode, b)
	}

	// Tashqi tizim 503 - qayta urinish keyinroq; "Hozir yuborish" kutayotganni darhol yuboradi.
	fake.codes = []int{503}
	deliver()
	if m := list("")[0]; m["status"] != "pending" || m["attempts"].(float64) != 2 || m["response_status"].(float64) != 503 || m["next_at"].(string) <= clk.now().Format(time.RFC3339) {
		t.Fatalf("503: %v", m)
	}
	deliver()
	m := list("")[0]
	if m["status"] != "sent" || m["sent_at"] == nil {
		t.Fatalf("200: %v", m)
	}
	if fake.count() != 2 {
		t.Fatalf("so'rovlar = %d", fake.count())
	}
	last := fake.reqs[1]
	if last["path"] != "/api/inv" || last["method"] != "POST" || last["key"] != "inv-"+id1 || last["auth"] != "Bearer secret" || last["ctype"] != "application/json" {
		t.Fatalf("so'rov: %v", last)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(last["body"]), &body); err != nil || body["amount"] != "12.5" && body["amount"] != "12.50" || body["title"] != "A" {
		t.Fatalf("tana: %s", last["body"])
	}

	// Unpost + qayta o'tkazish: kalit bo'yicha yuborilgan xabar takrorlanmaydi.
	if resp, b := doJSON(t, http.MethodPost, base+"/documents/Invoice/"+id1+"/unpost", map[string]any{}); resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		t.Fatalf("unpost: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/documents/Invoice/"+id1+"/post", map[string]any{"period": "2026-12-07T10:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("repost: %d %v", resp.StatusCode, b)
	}
	if n := len(list("")); n != 1 {
		t.Fatalf("qayta o'tkazish xabarni takrorladi: %d", n)
	}

	// Yuborilmasdan Unpost - bekor; administrator qayta yoqadi va bekor qiladi; yuborilganini bekor qilib bo'lmaydi.
	id2, _ := invoice("B")
	if resp, _ := doJSON(t, http.MethodPost, base+"/documents/Invoice/"+id2+"/unpost", map[string]any{}); resp.StatusCode >= 300 {
		t.Fatalf("unpost2: %d", resp.StatusCode)
	}
	m2 := list("?recorder_id=" + id2)
	if len(m2) != 1 || m2[0]["status"] != "canceled" {
		t.Fatalf("unpost - bekor: %v", m2)
	}
	if deliver() != 0 || fake.count() != 2 {
		t.Fatal("bekor qilingan xabar yuborildi")
	}
	mid := m2[0]["id"].(string)
	if resp, b := doJSON(t, http.MethodPost, base+"/outbox/"+mid+"/retry", map[string]any{}); resp.StatusCode != http.StatusOK || b["status"] != "pending" {
		t.Fatalf("retry: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/outbox/"+mid+"/cancel", map[string]any{}); resp.StatusCode != http.StatusOK || b["status"] != "canceled" {
		t.Fatalf("cancel: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/outbox/"+m["id"].(string)+"/cancel", map[string]any{}); resp.StatusCode != http.StatusConflict || b["code"] != "outbox_state" {
		t.Fatalf("yuborilganni bekor qilish: %d %v", resp.StatusCode, b)
	}

	// 400 - qayta urinishsiz failed.
	fake.codes = []int{400}
	id3, _ := invoice("C")
	deliver()
	if m3 := list("?recorder_id=" + id3); len(m3) != 1 || m3[0]["status"] != "failed" || m3[0]["attempts"].(float64) != 1 {
		t.Fatalf("400: %v", m3)
	}
	if resp, _ := doJSON(t, http.MethodGet, base+"/outbox/nope", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("yo'q xabar: %d", resp.StatusCode)
	}
}

func outboxJSONText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
