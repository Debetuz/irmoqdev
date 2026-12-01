package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Multi-COA tarjimasi (2026-10-02): demo NationalToIFRS — Main rejasidagi Journal provodkalari IFRS rejasiga.

func TestSQLite_ChartMapping(t *testing.T) { runChartMapping(t, testServerSQLiteDemo(t, nil)) }

func TestIntegration_ChartMapping(t *testing.T) { runChartMapping(t, testServerPostgresDemo(t, nil)) }

func runChartMapping(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "A", "unit": unit["id"], "price": "10.00"})
	cp := demoCounterparty(t, ts, "K")
	_, accs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	ids := map[string]string{}
	for _, a := range accs {
		ids[a["code"].(string)], _ = a["id"].(string)
	}
	// Dasturda qo'shilgan (nomsiz) hisob.
	resp, dyn := doJSON(t, http.MethodPost, ts.URL+"/api/v1/charts/Main", map[string]any{"code": "9430", "title": "Yangi", "parent": "9400"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("hisob: %d %v", resp.StatusCode, dyn)
	}
	post := func(doc string, body map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, resp.StatusCode, b)
		}
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+b["id"].(string)+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", doc, resp.StatusCode, b)
		}
	}
	post("Receipt", map[string]any{"header": map[string]any{"supplier": cp}, "sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "2", "price": "100.00"}}}})
	post("Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": ids["9410"], "amount": "30.00", "note": "n"}, "sections": map[string]any{}})
	post("Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": ids["9420"], "amount": "20.00", "note": "n"}, "sections": map[string]any{}})
	post("Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": dyn["id"], "amount": "5.00", "note": "n"}, "sections": map[string]any{}})

	base := ts.URL + "/api/v1/chart-mappings/NationalToIFRS"
	resp, info := doJSON(t, http.MethodGet, base, nil)
	if resp.StatusCode != http.StatusOK || info["target_chart"] != "IFRS" || len(info["entries"].([]any)) != 5 {
		t.Fatalf("tavsif: %d %v", resp.StatusCode, info)
	}

	resp, res := doJSON(t, http.MethodGet, base+"/translate?ledger=Journal", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("translate: %d %v", resp.StatusCode, res)
	}
	entries := res["entries"].([]any)
	if len(entries) != 3 || len(res["untranslated"].([]any)) != 1 {
		t.Fatalf("entries=%d untranslated=%d (3 va 1 kutilgan): %v", len(entries), len(res["untranslated"].([]any)), res)
	}
	pairs := map[string]bool{}
	for _, e := range entries {
		m := e.(map[string]any)
		pairs[m["debit"].(map[string]any)["code"].(string)+">"+m["credit"].(map[string]any)["code"].(string)] = true
	}
	if !pairs["1300>2100"] || !pairs["5000>2100"] {
		t.Errorf("juftliklar: %v", pairs)
	}

	// Agregat: 9410 va 9420 bitta IFRS hisobiga (N:1) -> 5000>2100 = 50.00.
	_, agg := doJSON(t, http.MethodGet, base+"/translate?ledger=Journal&aggregate=true", nil)
	found := false
	for _, g := range agg["aggregate"].([]any) {
		m := g.(map[string]any)
		if m["debit"].(map[string]any)["code"] == "5000" {
			found = m["resources"].(map[string]any)["amount"] == "50.00" && m["count"] == float64(2)
		}
	}
	if !found {
		t.Errorf("agregat: %v", agg["aggregate"])
	}

	// Xatolar.
	if resp, _ := doJSON(t, http.MethodGet, base+"/translate", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("ledger'siz: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/chart-mappings/Yoq", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum: %d", resp.StatusCode)
	}
}
