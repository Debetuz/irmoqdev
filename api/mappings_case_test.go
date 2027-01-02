package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Baza ustun nomini kiçik harfda qaytaradi, sxemada esa nom `taxAmount` bölişi mumkin: tarjima va yozişda ham qiymat
// yöqolmaydi.
func mixedCaseSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	dir := copySchemaToTemp(t)
	edit := func(name, old, text string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.ReplaceAll(string(b), "\r\n", "\n")
		if strings.Count(s, old) != 1 {
			t.Fatalf("%s: %q bir marta kutilgandi", name, old)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(s, old, text, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, l := range []string{"journal", "journal_ifrs"} {
		edit("accounting_registers/"+l+".yaml", "\nresources:\n",
			"\nattributes:\n  - {name: docNote, type: string, length: 50}\nresources:\n  - {name: taxAmount, type: decimal, precision: 18, scale: 2}\n")
	}
	edit("documents/expense.yaml", "amount: decimal(header.amount)", "amount: decimal(header.amount), taxAmount: decimal(header.amount) / decimal(\"8\"), docNote: header.note")
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_MappingMixedCase(t *testing.T) {
	runMappingMixedCase(t, testServerSQLiteReg(t, mixedCaseSchema(t), nil, nil))
}

func TestIntegration_MappingMixedCase(t *testing.T) {
	runMappingMixedCase(t, testServerPostgresReg(t, mixedCaseSchema(t), nil, nil))
}

func runMappingMixedCase(t *testing.T, ts *httptest.Server) {
	cp := demoCounterparty(t, ts, "K")
	_, accs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	acc := ""
	for _, a := range accs {
		if a["code"] == "9410" {
			acc = a["id"].(string)
		}
	}
	_, d := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": acc, "amount": "30.00", "note": "izoh"}, "sections": map[string]any{}})
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense/"+d["id"].(string)+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("ötkaziş: %d %v", resp.StatusCode, b)
	}
	base := ts.URL + "/api/v1/chart-mappings/NationalToIFRS"
	tax := func(list any) string {
		rows, _ := list.([]any)
		if len(rows) != 1 {
			return fmt.Sprintf("%d qator", len(rows))
		}
		return fmt.Sprint(rows[0].(map[string]any)["resources"].(map[string]any)["taxAmount"])
	}
	resp, res := doJSON(t, http.MethodGet, base+"/translate?ledger=Journal", nil)
	if got := tax(res["entries"]); resp.StatusCode != http.StatusOK || got != "3.75" {
		t.Errorf("translate: %d %q, 3.75 kutilgandi (%v)", resp.StatusCode, got, res)
	}
	resp, res = doJSON(t, http.MethodGet, base+"/translate?ledger=Journal&aggregate=true", nil)
	if got := tax(res["aggregate"]); resp.StatusCode != http.StatusOK || got != "3.75" {
		t.Errorf("translate aggregate: %d %q, 3.75 kutilgandi (%v)", resp.StatusCode, got, res)
	}
	resp, res = doJSON(t, http.MethodPost, base+"/materialize", map[string]any{"ledger": "Journal", "into": "JournalIFRS"})
	if resp.StatusCode != http.StatusOK || res["written"] != float64(1) {
		t.Errorf("materialize: %d %v", resp.StatusCode, res)
	}
	_, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/ledgers/JournalIFRS", nil)
	if len(rows) != 1 || rows[0]["taxamount"] != "3.75" || rows[0]["docnote"] != "izoh" {
		t.Errorf("nişon leder: %v", rows)
	}
}
