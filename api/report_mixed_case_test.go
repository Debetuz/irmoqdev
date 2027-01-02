package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Registr resursi sxemada `grossWeight`, bazada esa ustun kiçik harfda: manbali hisobotda ham qiymat körinadi.
func mixedCaseStock(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	dir := copySchemaToTemp(t)
	for name, edit := range map[string][2]string{
		"registers/stock.yaml":   {"\nresources:\n", "\nresources:\n  - {name: grossWeight, type: decimal, precision: 18, scale: 3}\n"},
		"documents/receipt.yaml": {"item: row.item, quantity: qty}", "item: row.item, quantity: qty, grossWeight: qty}"},
		"documents/sale.yaml":    {"item: row.item, quantity: qty}", "item: row.item, quantity: qty, grossWeight: qty}"},
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.ReplaceAll(string(b), "\r\n", "\n")
		if strings.Count(s, edit[0]) != 1 {
			t.Fatalf("%s: %q bir marta kutilgandi", name, edit[0])
		}
		if err := os.WriteFile(p, []byte(strings.Replace(s, edit[0], edit[1], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, group := range map[string]string{"MixedRows": "", "MixedGroup": "group_by: [item]\n"} {
		y := "kind: report\nname: " + name + "\nsource: Register.Stock\n" + group + "totals: [grossWeight]\n"
		if err := os.WriteFile(filepath.Join(dir, "reports", strings.ToLower(name)+".yaml"), []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSQLite_ReportMixedCase(t *testing.T) {
	runReportMixedCase(t, testServerSQLiteReg(t, mixedCaseStock(t), nil, nil))
}

func TestIntegration_ReportMixedCase(t *testing.T) {
	runReportMixedCase(t, testServerPostgresReg(t, mixedCaseStock(t), nil, nil))
}

func runReportMixedCase(t *testing.T, ts *httptest.Server) {
	api, cp := ts.URL+"/api/v1/", demoCounterparty(t, ts, "K")
	_, unit := doJSON(t, http.MethodPost, api+"catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, api+"catalogs/Items", map[string]any{"title": "Tovar", "unit": unit["id"], "price": "1.00"})
	for _, d := range []struct{ doc, partner, qty string }{{"Receipt", "supplier", "5"}, {"Sale", "customer", "2"}} {
		_, b := doJSON(t, http.MethodPost, api+"documents/"+d.doc, map[string]any{"header": map[string]any{d.partner: cp, "date": "2026-01-05T09:00:00Z"},
			"sections": map[string]any{"rows": []any{map[string]any{"item": item["id"], "quantity": d.qty, "price": "1"}}}})
		if resp, r := doJSON(t, http.MethodPost, fmt.Sprint(api, "documents/", d.doc, "/", b["id"], "/post"), map[string]any{}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %v %v", d.doc, b, r)
		}
	}
	// Son filtri işora qöyilgandan keyin harakatlarning özida tekşiriladi: u yöl ham guruhlaşni xotirada bajaradi.
	for report, want := range map[string]string{"MixedRows": "-2.000 5.000 = 3.000", "MixedGroup": "3.000 = 3.000",
		"MixedRows?grossWeight__gt=3": "5.000 = 5.000", "MixedGroup?grossWeight__gt=3": "5.000 = 5.000"} {
		_, b := doJSON(t, http.MethodGet, api+"reports/"+report, nil)
		rows, _ := b["rows"].([]any)
		var got []string
		for _, r := range rows {
			got = append(got, fmt.Sprint(r.(map[string]any)["cells"].(map[string]any)["grossWeight"]))
		}
		slices.Sort(got)
		totals, _ := b["totals"].(map[string]any)
		if s := fmt.Sprint(strings.Join(got, " "), " = ", totals["grossWeight"]); s != want {
			t.Errorf("%s: %q, kutilgan %q (%v)", report, s, want, b["error"])
		}
	}
}
