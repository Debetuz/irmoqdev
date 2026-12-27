package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
)

// B30 (2026-12-01): Excel blank asosida bosma shakl (Savdo: Sale.InvoiceExcel).

func TestSQLite_PrintXLSX(t *testing.T)      { runPrintXLSX(t, testServerSQLiteSavdo(t)) }
func TestIntegration_PrintXLSX(t *testing.T) { runPrintXLSX(t, testServerPostgresSavdo(t)) }

func runPrintXLSX(t *testing.T, ts *httptest.Server) {
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	unit := mk("Units", map[string]any{"title": "dona"})
	item := mk("Items", map[string]any{"title": "Daftar A5", "sku": "D5", "unit": unit})
	item2 := mk("Items", map[string]any{"title": "Ruchka", "sku": "R1", "unit": unit})
	wh := mk("Warehouses", map[string]any{"title": "Asosiy"})
	cust := mk("Counterparties", map[string]any{"title": "Xaridor MChJ", "tin": "100000305"})
	resp, doc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
		"header": map[string]any{"customer": cust, "warehouse": wh},
		"sections": map[string]any{"rows": []map[string]any{
			{"item": item, "quantity": "2", "price": "6000.00", "amount": "12000.00", "vat_rate": "12", "vat_amount": "1285.71"},
			{"item": item2, "quantity": "5", "price": "1500.50", "amount": "7502.50", "vat_rate": "12", "vat_amount": "803.84"},
		}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Sale: %d %v", resp.StatusCode, doc)
	}
	id := doc["id"].(string)

	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	excel := false
	for _, d := range meta["documents"].([]any) {
		if d.(map[string]any)["name"] == "Sale" {
			for _, pf := range d.(map[string]any)["print_forms"].([]any) {
				if pf.(map[string]any)["name"] == "InvoiceExcel" && pf.(map[string]any)["excel"] == true {
					excel = true
				}
			}
		}
	}
	if !excel {
		t.Fatal("/metadata: InvoiceExcel excel=true emas")
	}

	r, err := http.Get(ts.URL + "/api/v1/documents/Sale/" + id + "/print/InvoiceExcel.xlsx?lang=ru")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != 200 || !strings.Contains(r.Header.Get("Content-Disposition"), "Sale-") || !strings.Contains(r.Header.Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("xlsx: %d %v %s", r.StatusCode, r.Header, body)
	}
	grid, err := xlsx.Read(body, 100)
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, row := range grid {
		all += strings.Join(row, "|") + "\n"
	}
	for _, want := range []string{"Счет на оплату № SOT-", "Дата печати:", "Xaridor MChJ", "Asosiy", "1|Daftar A5|2.000|6000.00|12000.00", "2|Ruchka|5.000|1500.50|7502.50", "Итого:||||19502.50||2089.55"} {
		if !strings.Contains(all, want) {
			t.Errorf("Excel'da %q yo'q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "{") {
		t.Errorf("to'ldirilmagan o'rinbosar qoldi:\n%s", all)
	}
	// Sotuvçi nomi - konstantadan (`{const:company_name}`), şablonda qotirilgan begona firma emas (2026-12-27 sinovi).
	if strings.Contains(all, "FINSOFT") {
		t.Errorf("şablonda qotirilgan firma nomi çop etildi:\n%s", all)
	}
	// Blanksiz shakl va noma'lum shakl - 404.
	for _, f := range []string{"Invoice", "Yoq"} {
		if r, _ := http.Get(ts.URL + "/api/v1/documents/Sale/" + id + "/print/" + f + ".xlsx"); r.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", f, r.StatusCode)
		}
	}
}
