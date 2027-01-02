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

// Nomli tashqi manzillar (2026-12-08): kalit sozlamada, skriptda ham, javobda ham ko'rinmaydi.

const httpEndpointProcYAML = `kind: processor
name: CallGemini
params:
  - {name: path, type: string, length: 200}
script_inline: |
  res := http.call("gemini", "POST", params.path, {q: "salom"}, {"X-Trace": "t1", "x-goog-api-key": "skriptdan"})
  log(string(res.status) + " " + (is_undefined(res.json) ? "-" : res.json.answer))
`

func httpEndpointSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"app.yaml":             &fstest.MapFile{Data: []byte("kind: app\nhttp_endpoints:\n  - {name: gemini, synonyms: {ru: \"Google Gemini\"}}\n  - {name: pay, changes_data: true}\n")},
		"processors/call.yaml": &fstest.MapFile{Data: []byte(httpEndpointProcYAML)},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_HTTPEndpoints(t *testing.T) {
	runHTTPEndpoints(t, testServerSQLiteReg(t, httpEndpointSchema(t), func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC) }, nil))
}

func TestIntegration_HTTPEndpoints(t *testing.T) {
	runHTTPEndpoints(t, testServerPostgresReg(t, httpEndpointSchema(t), func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC) }, nil))
}

func runHTTPEndpoints(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1"
	var mu sync.Mutex
	var got []map[string]string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, map[string]string{"path": r.URL.Path, "query": r.URL.RawQuery, "key": r.Header.Get("x-goog-api-key"), "trace": r.Header.Get("X-Trace"),
			"ctype": r.Header.Get("Content-Type"), "body": string(b)})
		mu.Unlock()
		if r.URL.Path == "/base/redirect" {
			http.Redirect(w, r, "http://example.invalid/", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"answer":"ok"}`))
	}))
	defer fake.Close()
	run := func(path string) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+"/processors/CallGemini/run", map[string]any{"params": map[string]any{"path": path}})
		return resp.StatusCode, b
	}

	// Sozlanmagan - aniq xato.
	if code, b := run("/v1/x"); code == http.StatusOK || !strings.Contains(b["error"].(string), "sozlanmagan") {
		t.Fatalf("sozlanmagan: %d %v", code, b)
	}
	// Sozlash: kalit sarlavhada.
	resp, b := doJSON(t, http.MethodPut, base+"/http-endpoints/gemini", map[string]any{"url": fake.URL + "/base", "headers": map[string]any{"x-goog-api-key": "MAXFIY-1"}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put: %d %v", resp.StatusCode, b)
	}
	// Ro'yxatda kalit qiymati yo'q.
	resp, raw := doJSON(t, http.MethodGet, base+"/http-endpoints", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: %d", resp.StatusCode)
	}
	if j, _ := json.Marshal(raw); true {
		s := string(j)
		if strings.Count(s, `"changes_data":true`) != 1 || strings.Contains(s, "MAXFIY") || !strings.Contains(s, "x-goog-api-key") || !strings.Contains(s, "Google Gemini") {
			t.Fatalf("ro'yxat: %s", s)
		}
	}
	code, b := run("/v1/models:gen?alt=json")
	if code != http.StatusOK {
		t.Fatalf("run: %d %v", code, b)
	}
	if log, _ := b["log"].([]any); len(log) != 1 || log[0] != "200 ok" {
		t.Fatalf("log: %v", b)
	}
	mu.Lock()
	last := got[len(got)-1]
	mu.Unlock()
	// Sozlamadagi kalit skriptnikidan ustun; skript sarlavhasi va JSON tana yetib boradi.
	if last["path"] != "/base/v1/models:gen" || last["query"] != "alt=json" || last["key"] != "MAXFIY-1" || last["trace"] != "t1" ||
		last["ctype"] != "application/json" || last["body"] != `{"q":"salom"}` {
		t.Fatalf("so'rov: %v", last)
	}
	// Sarlavha qiymati null - eski qiymat saqlanadi.
	resp, _ = doJSON(t, http.MethodPut, base+"/http-endpoints/gemini", map[string]any{"url": fake.URL + "/base", "headers": map[string]any{"x-goog-api-key": nil}, "timeout_sec": 5})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put2: %d", resp.StatusCode)
	}
	if code, _ := run("/v1/y"); code != http.StatusOK {
		t.Fatalf("run2: %d", code)
	}
	mu.Lock()
	if got[len(got)-1]["key"] != "MAXFIY-1" {
		t.Fatalf("kalit saqlanmadi: %v", got[len(got)-1])
	}
	mu.Unlock()
	// Yo'naltirishga ergashilmaydi.
	if code, b := run("/redirect"); code != http.StatusOK || b["log"].([]any)[0] != "302 -" {
		t.Fatalf("redirect: %d %v", code, b)
	}
	// Nisbiy yo'l bo'lmasa - xato; noma'lum nom - 404.
	if code, _ := run("http://evil/x"); code == http.StatusOK {
		t.Fatal("to'liq URL qabul qilindi")
	}
	if resp, _ := doJSON(t, http.MethodPut, base+"/http-endpoints/yoq", map[string]any{"url": fake.URL}); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("noma'lum: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPut, base+"/http-endpoints/gemini", map[string]any{"url": fake.URL + "?k=1"}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("so'rov qatorli url: %d", resp.StatusCode)
	}
}
