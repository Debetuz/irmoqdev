package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Skriptda print.pdf (0.30): işlov hujjatning maketli bosma şaklini PDF qilib oladi (GET .../print.pdf bilan bir xil yo'l).
func TestSQLite_ScriptPrintPDF(t *testing.T) {
	dir := copySchemaToTemp(t)
	proc := `kind: processor
name: PdfProbe
params:
  - {name: doc, type: string, length: 40}
  - {name: form, type: string, length: 40}
script_inline: |
  f := print.pdf("Document.Sale", params.doc, params.form)
  log(string(f.bytes[0:5]), f.mime, f.name, f.size > 1000)
`
	if err := os.WriteFile(filepath.Join(dir, "processors", "pdf_probe.yaml"), []byte(proc), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, fixedNow, nil)
	base := ts.URL + "/api/v1"
	_, unit := doJSON(t, http.MethodPost, base+"/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, base+"/catalogs/Items", map[string]any{"title": "Qovun", "unit": unit["id"], "price": "1500.00"})
	cp := demoCounterparty(t, ts, "Xaridor")
	resp, sale := doJSON(t, http.MethodPost, base+"/documents/Sale", map[string]any{"header": map[string]any{"customer": cp},
		"sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "2", "price": "1500.00"}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("sale: %d %v", resp.StatusCode, sale)
	}
	id := sale["id"].(string)

	resp, out := doJSON(t, http.MethodPost, base+"/processors/PdfProbe/run", map[string]any{"params": map[string]any{"doc": id, "form": "Waybill"}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("run: %d %v", resp.StatusCode, out)
	}
	log, _ := out["log"].([]any)
	if len(log) != 1 || !strings.HasPrefix(log[0].(string), "%PDF- application/pdf Waybill-SAL-") || !strings.HasSuffix(log[0].(string), ".pdf true") {
		t.Errorf("log: %v", out["log"])
	}

	// Maketsiz / mavjud bo'lmagan şakl - aniq xato, hech narsa yozilmaydi.
	resp, out = doJSON(t, http.MethodPost, base+"/processors/PdfProbe/run", map[string]any{"params": map[string]any{"doc": id, "form": "Nope"}})
	if resp.StatusCode == http.StatusOK || !strings.Contains(out["error"].(string), "print.pdf") {
		t.Errorf("noma'lum şakl: %d %v", resp.StatusCode, out)
	}
}
