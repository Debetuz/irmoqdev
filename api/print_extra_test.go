package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Bosma shaklning kengaytirilgan o'rinbosarlari (2026-12-07): {customer.tin}, {const.x}, {words:...}.

const printExtraHeading = "Hisob {number} {customer.tin} {customer.bank.title} {const.company_name} | {words:total} | {words:sum:rows.amount:USD}"

func printExtraSchema(t *testing.T, heading string) (*metadata.SchemaRegistry, error) {
	t.Helper()
	return metadata.LoadFS(fstest.MapFS{
		"catalogs/banks.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Banks\nattributes:\n  - name: title\n    type: string\n    length: 50\n")},
		"catalogs/counterparties.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Counterparties\nattributes:\n" +
			"  - name: title\n    type: string\n    length: 50\n  - name: tin\n    type: string\n    length: 9\n  - name: bank\n    type: ref\n    ref: Catalog.Banks\n")},
		"constants.yaml": &fstest.MapFile{Data: []byte("kind: constants\nconstants:\n  - name: company_name\n    type: string\n    length: 50\n    default: \"Irmoq MChJ\"\n")},
		"documents/bill.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Bill\nheader:\n  - name: customer\n    type: ref\n    ref: Catalog.Counterparties\n" +
			"  - name: total\n    type: decimal\n    precision: 18\n    scale: 2\ntabular_sections:\n  rows:\n    - name: amount\n      type: decimal\n      precision: 18\n      scale: 2\n" +
			"numbering:\n  prefix: \"B-\"\nprint_forms:\n  - name: Bill\n    heading: \"" + heading + "\"\n")},
	}, ".")
}

func TestPrintExtra_Validation(t *testing.T) {
	if _, err := printExtraSchema(t, printExtraHeading); err != nil {
		t.Fatal(err)
	}
	for heading, want := range map[string]string{
		"{customer.nope}":       "rekviziti yo'q",
		"{customer.title.x}":    "havola emas",
		"{const.nope}":          "konstantasi yo'q",
		"{words:customer}":      "son sarlavha",
		"{words:total:EUR}":     "valyuta",
		"{words:sum:rows.nope}": "son sarlavha",
		"{rows.amount}":         "tabel qismi ustuni",
	} {
		if _, err := printExtraSchema(t, heading); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q kutilgandi, %v", heading, want, err)
		}
	}
}

func TestSQLite_PrintExtra(t *testing.T) {
	reg, err := printExtraSchema(t, printExtraHeading)
	if err != nil {
		t.Fatal(err)
	}
	runPrintExtra(t, testServerSQLiteReg(t, reg, nil, nil))
}

func TestIntegration_PrintExtra(t *testing.T) {
	reg, err := printExtraSchema(t, printExtraHeading)
	if err != nil {
		t.Fatal(err)
	}
	runPrintExtra(t, testServerPostgresReg(t, reg, nil, nil))
}

func runPrintExtra(t *testing.T, ts *httptest.Server) {
	resp, bank := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Banks", map[string]any{"title": "Asaka"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("bank: %d %v", resp.StatusCode, bank)
	}
	resp, cp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Counterparties", map[string]any{"title": "Mijoz", "tin": "301234567", "bank": bank["id"]})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("cp: %d %v", resp.StatusCode, cp)
	}
	resp, doc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Bill", map[string]any{
		"header":   map[string]any{"customer": cp["id"], "total": "1250000.50"},
		"sections": map[string]any{"rows": []map[string]any{{"amount": "100.25"}, {"amount": "20"}}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("doc: %d %v", resp.StatusCode, doc)
	}
	resp, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Bill/"+doc["id"].(string)+"/print-values?form=Bill&lang=ru", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("print-values: %d %v", resp.StatusCode, got)
	}
	vals := got["values"].(map[string]any)
	if vals["customer.tin"] != "301234567" || vals["customer.bank.title"] != "Asaka" || vals["const.company_name"] != "Irmoq MChJ" {
		t.Fatalf("qiymatlar = %v", vals)
	}
	if w, _ := vals["words:total"].(string); !strings.HasPrefix(w, "Один миллион двести пятьдесят тысяч") || !strings.Contains(w, "50") {
		t.Errorf("words:total = %q", w)
	}
	if w, _ := vals["words:sum:rows.amount:USD"].(string); !strings.HasPrefix(w, "Сто двадцать долларов") || !strings.Contains(w, "25") {
		t.Errorf("words:sum = %q", w)
	}
	if _, ok := vals["number"]; ok {
		t.Errorf("oddiy o'rinbosar qaytmasligi kerak: %v", vals)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Bill/"+doc["id"].(string)+"/print-values?form=Nope", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum shakl: 404 kutilgandi, %d", resp.StatusCode)
	}
}
