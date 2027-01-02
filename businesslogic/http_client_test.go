package businesslogic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

type bodyRecorder struct{ body, contentType string }

func (r *bodyRecorder) Call(_, _, _, body string, headers map[string]string) (int, []byte, error) {
	r.body, r.contentType = body, headers["Content-Type"]
	return 200, nil, nil
}

// http.post va http.call ga lug'at yoki röyxat berilsa JSON ketadi, decimal - matn (O146). Ilgari http.post Tengo yozuvini
// ({sum: "500"}) yuborardi, http.call esa decimal'ni {"Value":"500"} qilib buzardi; qabul qiluvçi server ularni öqiy olmasdi.
func TestHTTPClient_BodyJSON(t *testing.T) {
	var got bodyRecorder
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = bodyRecorder{string(b), r.Header.Get("Content-Type")}
	}))
	defer srv.Close()
	reg := &metadata.SchemaRegistry{App: &metadata.AppDef{HTTPAllowedDomains: []string{"127.0.0.1"}}}
	run := func(src string, ep HTTPEndpointCaller) error {
		_, err := RunProcessor(reg, ProcessorContext{Processor: &metadata.ProcessorDef{Name: "Body", TengoScript: src}, Endpoints: ep})
		return err
	}
	for body, want := range map[string]string{
		`{to: "Karimov", sum: decimal("500.00"), n: 2, rows: [{qty: decimal("1.5"), ok: true}], note: undefined}`: `{"n":2,"note":null,"rows":[{"ok":true,"qty":"1.5"}],"sum":"500","to":"Karimov"}`,
		`[1, "a"]`:          `[1,"a"]`,
		`immutable({a: 1})`: `{"a":1}`,
		`"a=1&b=2"`:         `a=1&b=2`,
		`5`:                 `5`,
		`undefined`:         ``,
	} {
		got = bodyRecorder{}
		if err := run(`http.post("`+srv.URL+`", `+body+`)`, nil); err != nil || got.body != want || got.contentType != "application/json" {
			t.Errorf("http.post(%s): %q (%s), kutilgan %q, xato %v", body, got.body, got.contentType, want, err)
		}
		var rec bodyRecorder
		if err := run(`http.call("x", "POST", "/a", `+body+`)`, &rec); err != nil || rec.body != want {
			t.Errorf("http.call(%s): %q, kutilgan %q, xato %v", body, rec.body, want, err)
		}
	}
	got = bodyRecorder{body: "sörov ketmadi"}
	if err := run(`http.post("`+srv.URL+`", {f: func() { return 1 }})`, nil); err == nil || !strings.Contains(err.Error(), "http.post") || got.body != "sörov ketmadi" {
		t.Errorf("JSON bölmaydigan qiymat rad etilişi kerak: %v, ketgani %q", err, got.body)
	}
}
