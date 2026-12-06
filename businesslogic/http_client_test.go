package businesslogic

import (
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
