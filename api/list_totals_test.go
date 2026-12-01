package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// B23 (2026-12-01): `list_totals: [rows.amount]` — hujjatlar ro'yxatida hujjat summasi.

func TestSQLite_ListTotals(t *testing.T)      { runListTotals(t, testServerSQLiteSavdo(t)) }
func TestIntegration_ListTotals(t *testing.T) { runListTotals(t, testServerPostgresSavdo(t)) }

func runListTotals(t *testing.T, ts *httptest.Server) {
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	unit := mk("Units", map[string]any{"title": "dona"})
	item := mk("Items", map[string]any{"title": "Daftar", "sku": "D", "unit": unit})
	wh := mk("Warehouses", map[string]any{"title": "Asosiy"})
	sup := mk("Counterparties", map[string]any{"title": "T", "tin": "100000001"})
	doc := func(rows []map[string]any) string {
		t.Helper()
		resp, p := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase", map[string]any{
			"header": map[string]any{"supplier": sup, "warehouse": wh}, "sections": map[string]any{"rows": rows}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("Purchase: %d %v", resp.StatusCode, p)
		}
		return p["id"].(string)
	}
	a := doc([]map[string]any{
		{"item": item, "quantity": "1", "price": "0.10", "amount": "0.10"},
		{"item": item, "quantity": "1", "price": "0.20", "amount": "0.20"},
	})
	b := doc([]map[string]any{{"item": item, "quantity": "3", "price": "1000000.33", "amount": "3000000.99"}})

	_, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Purchase", nil)
	got := map[string]any{}
	for _, r := range list {
		m := r
		got[m["id"].(string)] = m["_totals"].(map[string]any)["rows.amount"]
	}
	// 0.1 + 0.2 aniq 0.30 (float emas).
	if got[a] != "0.30" || got[b] != "3000000.99" {
		t.Errorf("_totals = %v", got)
	}
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	for _, d := range meta["documents"].([]any) {
		if dm := d.(map[string]any); dm["name"] == "Purchase" {
			lt, _ := dm["list_totals"].([]any)
			if len(lt) != 1 || lt[0].(map[string]any)["key"] != "rows.amount" {
				t.Errorf("metadata list_totals = %v", dm["list_totals"])
			}
		}
	}
	// Excel'da ham ustun.
	resp, err := http.Get(ts.URL + "/api/v1/documents/Purchase?format=xlsx&lang=en")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("xlsx: %v %v", err, resp)
	}
	resp.Body.Close()
}
