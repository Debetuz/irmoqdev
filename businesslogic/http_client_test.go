package businesslogic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

func TestHTTPClient_AllowList_P1(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Ccy":"USD","Rate":"12850.50"}`))
	}))
	defer srv.Close()

	reg := &metadata.SchemaRegistry{
		App: &metadata.AppDef{
			HTTPAllowedDomains: []string{"127.0.0.1"},
		},
	}
	pAllowed := &metadata.ProcessorDef{
		Name: "TestHTTP",
		TengoScript: `
res := http.get("` + srv.URL + `")
log(string(res.status), res.json.Ccy, res.json.Rate)
`,
	}
	res, err := RunProcessor(reg, ProcessorContext{Processor: pAllowed})
	if err != nil {
		t.Fatalf("allowed HTTP failed: %v", err)
	}
	if len(res.Log) != 1 || res.Log[0] != "200 USD 12850.50" {
		t.Fatalf("unexpected log: %v", res.Log)
	}

	pBlocked := &metadata.ProcessorDef{
		Name:        "BlockedHTTP",
		TengoScript: `http.get("https://evil.example.com/secret")`,
	}
	_, err = RunProcessor(reg, ProcessorContext{Processor: pBlocked})
	if err == nil || !strings.Contains(err.Error(), "ruxsat etilmagan") {
		t.Fatalf("expected domain rejection, got: %v", err)
	}
}

// Ruxsat etilgan domendagi yo'naltirish ruxsat etilmagan domenga olib bormasligi kerak (2026-12-06).
func TestHTTPClient_RedirectOutsideAllowList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://evil.example.com/secret", http.StatusFound)
	}))
	defer srv.Close()
	reg := &metadata.SchemaRegistry{App: &metadata.AppDef{HTTPAllowedDomains: []string{"127.0.0.1"}}}
	p := &metadata.ProcessorDef{Name: "Redir", TengoScript: `http.get("` + srv.URL + `")`}
	_, err := RunProcessor(reg, ProcessorContext{Processor: p})
	if err == nil || !strings.Contains(err.Error(), "evil.example.com") || !strings.Contains(err.Error(), "ruxsat etilmagan") {
		t.Fatalf("yo'naltirish rad etilishi kerak edi, olindi: %v", err)
	}
}

// bodyRecorder - oxirgi yuborilgan tana; server uni boşqa goroutine'dan yozadi.
type bodyRecorder struct {
	mu   sync.Mutex
	sent string
}

func (r *bodyRecorder) Call(_, _, _, body string, headers map[string]string) (int, []byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = headers["Content-Type"] + " " + body
	return 200, nil, nil
}

func (r *bodyRecorder) Check(string) error { return nil }

func (r *bodyRecorder) ChangesData(string) bool { return false }

func (r *bodyRecorder) take() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.sent
	r.sent = ""
	return s
}

// http.post va http.call ga lug'at yoki röyxat berilsa JSON ketadi, decimal - matn (O146). Ilgari http.post Tengo yozuvini
// ({sum: "500"}) yuborardi, http.call esa decimal'ni {"Value":"500"} qilib buzardi; qabul qiluvçi server ularni öqiy olmasdi.
// Oddiy qiymat avvalgidek: http.post uni matn qilib, http.call JSON qilib yuboradi.
func TestHTTPClient_BodyJSON(t *testing.T) {
	var got bodyRecorder
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _, _ = got.Call("", "", "", string(b), map[string]string{"Content-Type": r.Header.Get("Content-Type")})
	}))
	defer srv.Close()
	reg := &metadata.SchemaRegistry{App: &metadata.AppDef{HTTPAllowedDomains: []string{"127.0.0.1"}}}
	run := func(src string, ep HTTPEndpointCaller) error {
		_, err := RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "Body", TengoScript: src}, Endpoints: ep})
		return err
	}
	const js = "application/json "
	for _, c := range []struct{ body, post, call string }{
		{`{to: "Karimov", sum: decimal("500.00"), n: 2, rows: [{qty: decimal("1.5"), ok: true}], note: undefined}`,
			js + `{"n":2,"note":null,"rows":[{"ok":true,"qty":"1.5"}],"sum":"500","to":"Karimov"}`,
			js + `{"n":2,"note":null,"rows":[{"ok":true,"qty":"1.5"}],"sum":"500","to":"Karimov"}`},
		{`[1, "a"]`, js + `[1,"a"]`, js + `[1,"a"]`},
		{`immutable({a: 1})`, js + `{"a":1}`, js + `{"a":1}`},
		{`"a=1&b=2"`, js + `a=1&b=2`, ` a=1&b=2`},
		{`5`, js + `5`, js + `5`},
		{`undefined`, js, ` `},
		{`decimal("1.50")`, js + `1.5`, js + `"1.5"`},
		{`'a'`, js + `a`, js + `97`},
		{`bytes("ab")`, js + `ab`, js + `"YWI="`},
		{`{c: 'a', b: bytes("ab")}`, js + `{"b":"YWI=","c":97}`, js + `{"b":"YWI=","c":97}`},
	} {
		if err := run(`http.post("`+srv.URL+`", `+c.body+`)`, nil); err != nil {
			t.Errorf("http.post(%s): %v", c.body, err)
		} else if s := got.take(); s != c.post {
			t.Errorf("http.post(%s): %q, kutilgan %q", c.body, s, c.post)
		}
		var rec bodyRecorder
		if err := run(`http.call("x", "POST", "/a", `+c.body+`)`, &rec); err != nil {
			t.Errorf("http.call(%s): %v", c.body, err)
		} else if s := rec.take(); s != c.call {
			t.Errorf("http.call(%s): %q, kutilgan %q", c.body, s, c.call)
		}
	}
	for _, bad := range []string{`{f: func() { return 1 }}`, `func() { return 1 }`, `[error("x")]`} {
		var rec bodyRecorder
		if err := run(`http.post("`+srv.URL+`", `+bad+`)`, nil); err == nil || !strings.Contains(err.Error(), "http.post") || got.take() != "" {
			t.Errorf("http.post(%s) rad etilişi kerak: %v", bad, err)
		}
		if err := run(`http.call("x", "POST", "/a", `+bad+`)`, &rec); err == nil || !strings.Contains(err.Error(), "http.call") || rec.take() != "" {
			t.Errorf("http.call(%s) rad etilişi kerak: %v", bad, err)
		}
	}
}
