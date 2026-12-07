package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Maketli bosma shakllar (2026-12-07, B76): demo Sale - skriptsiz Waybill va skriptli Receipt80 (80 mm). Ikkala backend.

func TestSQLite_PrintLayout(t *testing.T) { runPrintLayout(t, testServerSQLiteDemo(t, fixedNow)) }
func TestIntegration_PrintLayout(t *testing.T) {
	runPrintLayout(t, testServerPostgresDemo(t, fixedNow))
}

func runPrintLayout(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1"
	_, unit := doJSON(t, http.MethodPost, base+"/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, base+"/catalogs/Items", map[string]any{"title": "Qovun ğ ş", "unit": unit["id"], "price": "1500.00"})
	cp := demoCounterparty(t, ts, "Xaridor ʼA")
	resp, sale := doJSON(t, http.MethodPost, base+"/documents/Sale", map[string]any{"header": map[string]any{"customer": cp},
		"sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "1234.5", "price": "1500.00"}, {"item": item["id"], "quantity": "2", "price": "10.25"}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("sale: %d %v", resp.StatusCode, sale)
	}
	id := sale["id"].(string)
	sheet := func(form string) map[string]any {
		t.Helper()
		resp, b := doJSON(t, http.MethodGet, base+"/documents/Sale/"+id+"/print-sheet?form="+form+"&lang=ru", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", form, resp.StatusCode, b)
		}
		return b
	}
	texts := func(sh map[string]any) []string {
		var out []string
		for _, r := range sh["rows"].([]any) {
			var cells []string
			for _, c := range r.(map[string]any)["cells"].([]any) {
				txt, _ := c.(map[string]any)["text"].(string)
				cells = append(cells, txt)
			}
			out = append(out, strings.Join(cells, "|"))
		}
		return out
	}
	w := texts(sheet("Waybill"))
	joined := strings.Join(w, "\n")
	for _, want := range []string{"Nakladnoy № SAL-", "Xaridor: Xaridor ʼA, STIR 123456789", "1|Qovun ğ ş|1 234,500|1 500,00", "2|Qovun ğ ş|2,000|10,25", "Topşirdi"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Waybill: %q yo'q:\n%s", want, joined)
		}
	}
	rc := sheet("Receipt80")
	if pg := rc["page"].(map[string]any); pg["width"].(float64) != 80 || pg["height"].(float64) != 200 {
		t.Errorf("chek sahifasi: %v", pg)
	}
	r := strings.Join(texts(rc), "\n")
	if !strings.Contains(r, "Qovun ğ ş|1 851 750,00") || !strings.Contains(r, "JAMI|1 851 770,50") || !strings.Contains(r, "Chek № SAL-") {
		t.Errorf("chek:\n%s", r)
	}
	// PDF.
	req, _ := http.NewRequest(http.MethodGet, base+"/documents/Sale/"+id+"/print.pdf?form=Waybill", nil)
	pr, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(pr.Body)
	pr.Body.Close()
	if pr.StatusCode != http.StatusOK || pr.Header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(body, []byte("%PDF-")) ||
		!strings.Contains(pr.Header.Get("Content-Disposition"), "Waybill-SAL-") {
		t.Fatalf("pdf: %d %s %q", pr.StatusCode, pr.Header.Get("Content-Disposition"), body[:min(len(body), 40)])
	}
	// Maketsiz shakl va noma'lum shakl - 404.
	if resp, _ := doJSON(t, http.MethodGet, base+"/documents/Sale/"+id+"/print-sheet?form=Invoice", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("maketsiz shakl: %d", resp.StatusCode)
	}
	// ПВХ (jsonb) ustunini tanlash va saralash (PostgreSQL'da COLLATE xatosi bo'lardi, 2026-12-07).
	if resp, b := doJSON(t, http.MethodPost, base+"/query", map[string]any{"query": "SELECT i.title, i.properties FROM Catalog.Items AS i ORDER BY i.properties"}); resp.StatusCode != http.StatusOK {
		t.Errorf("ПВХ ustuni: %d %v", resp.StatusCode, b)
	}
	// /metadata - layout bayrog'i.
	_, meta := doJSON(t, http.MethodGet, base+"/metadata", nil)
	b, _ := json.Marshal(meta["documents"])
	if !strings.Contains(string(b), `"layout":true`) {
		t.Error("/metadata: layout bayrog'i yo'q")
	}
}
