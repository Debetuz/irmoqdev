package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Muallif HTML shabloni (2026-12-07, 4b): demo Sale.InvoiceHTML, Sale forma bloki Summary, Items forma bloki Card.
// Ikkala backend.

func TestSQLite_PrintHTML(t *testing.T) { runPrintHTML(t, testServerSQLiteDemo(t, fixedNow)) }
func TestIntegration_PrintHTML(t *testing.T) {
	runPrintHTML(t, testServerPostgresDemo(t, fixedNow))
}

func getHTML(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(b)
}

func runPrintHTML(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1"
	_, unit := doJSON(t, http.MethodPost, base+"/catalogs/Units", map[string]any{"title": "dona"})
	// Nom ichida HTML - ekranlanişi kerak.
	_, item := doJSON(t, http.MethodPost, base+"/catalogs/Items", map[string]any{"title": "<script>alert(1)</script> & \"Qovun\"", "unit": unit["id"], "price": "1500.00"})
	cp := demoCounterparty(t, ts, "Xaridor <b>A</b>")
	resp, sale := doJSON(t, http.MethodPost, base+"/documents/Sale", map[string]any{"header": map[string]any{"customer": cp},
		"sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "1234.5", "price": "1500.00"}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("sale: %d %v", resp.StatusCode, sale)
	}
	id := sale["id"].(string)

	r, body := getHTML(t, base+"/documents/Sale/"+id+"/print.html?form=InvoiceHTML&lang=ru")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("print.html: %d %s", r.StatusCode, body)
	}
	if ct := r.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("Content-Type: %q", ct)
	}
	if csp := r.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "script-src") {
		t.Errorf("CSP: %q", csp)
	}
	for _, want := range []string{"Hisob-faktura (HTML) № SAL-", "Xaridor &lt;b&gt;A&lt;/b&gt;", "(STIR 123456789)",
		"&lt;script&gt;alert(1)&lt;/script&gt; &amp; &#34;Qovun&#34;", "1 234,500", "1 500,00", "<td>1</td>", "http-equiv=\"Content-Security-Policy\""} {
		if !strings.Contains(body, want) {
			t.Errorf("print.html: %q yo'q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "<script>alert") || strings.Contains(body, "<b>A</b>") {
		t.Errorf("ekranlanmagan qiymat:\n%s", body)
	}

	// Forma bloklari.
	if r, body := getHTML(t, base+"/documents/Sale/"+id+"/form-html/Summary"); r.StatusCode != http.StatusOK || !strings.Contains(body, "Xaridor &lt;b&gt;A&lt;/b&gt;: 1 ta qator") {
		t.Errorf("Sale Summary: %d %s", r.StatusCode, body)
	}
	if r, body := getHTML(t, base+"/catalogs/Items/"+item["id"].(string)+"/form-html/card?lang=ru"); r.StatusCode != http.StatusOK ||
		!strings.Contains(body, "Narx: 1 500,00 / dona") || strings.Contains(body, "<script>alert") {
		t.Errorf("Items Card: %d %s", r.StatusCode, body)
	}

	// 404: HTML'siz shakl, noma'lum blok, noma'lum yozuv.
	for _, u := range []string{"/documents/Sale/" + id + "/print.html?form=Invoice", "/documents/Sale/" + id + "/form-html/Nope",
		"/catalogs/Items/" + id + "/form-html/Card"} {
		if r, body := getHTML(t, base+u); r.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d %s", u, r.StatusCode, body)
		}
	}

	// /metadata belgilari.
	_, meta := doJSON(t, http.MethodGet, base+"/metadata", nil)
	var gotPF, gotForm bool
	for _, d := range meta["documents"].([]any) {
		dm := d.(map[string]any)
		if dm["name"] != "Sale" {
			continue
		}
		for _, p := range dm["print_forms"].([]any) {
			pm := p.(map[string]any)
			if pm["name"] == "InvoiceHTML" && pm["html"] == true {
				gotPF = true
			}
		}
		if f, ok := dm["form"].(map[string]any); ok {
			bl, _ := f["html"].([]any)
			gotForm = len(bl) == 1 && bl[0].(map[string]any)["name"] == "Summary"
		}
	}
	if !gotPF || !gotForm {
		t.Errorf("metadata: print_forms html=%v, form.html=%v", gotPF, gotForm)
	}
}
