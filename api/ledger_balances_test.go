package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// ledger_balances skript global'i (2026-10-02): Settlement hujjati kreditorlik qarzidan ortiq zachyot qila olmaydi.

func TestSQLite_LedgerBalancesInScript(t *testing.T) {
	runLedgerBalancesInScript(t, testServerSQLiteDemo(t, nil))
}

func TestIntegration_LedgerBalancesInScript(t *testing.T) {
	runLedgerBalancesInScript(t, testServerPostgresDemo(t, nil))
}

func runLedgerBalancesInScript(t *testing.T, ts *httptest.Server) {
	cp := demoCounterparty(t, ts, "K")
	_, accs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	ids := map[string]string{}
	for _, a := range accs {
		ids[a["code"].(string)], _ = a["id"].(string)
	}
	// Kreditorlik qarzi: Expense Dt 9410 / Kt 6010 = 100.00.
	_, e := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": ids["9410"], "amount": "100.00", "note": "n"}, "sections": map[string]any{}})
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense/"+e["id"].(string)+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("expense: %d %v", resp.StatusCode, b)
	}
	settle := func(amount string) (int, map[string]any) {
		t.Helper()
		_, d := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Settlement", map[string]any{"header": map[string]any{"counterparty": cp, "amount": amount}, "sections": map[string]any{}})
		return doJSON2(t, ts.URL+"/api/v1/documents/Settlement/"+d["id"].(string)+"/post")
	}
	if code, b := settle("100.01"); code != http.StatusUnprocessableEntity || b["code"] != "rejected" {
		t.Errorf("ortiqcha zachyot rad etilishi kerak: %d %v", code, b)
	}
	if code, b := settle("60.00"); code != http.StatusOK {
		t.Fatalf("60.00: %d %v", code, b)
	}
	// Qoldiq endi 40.00: 40.01 rad, 40.00 o'tadi.
	if code, _ := settle("40.01"); code != http.StatusUnprocessableEntity {
		t.Errorf("40.01: %d", code)
	}
	if code, b := settle("40.00"); code != http.StatusOK {
		t.Errorf("40.00: %d %v", code, b)
	}
}

func doJSON2(t *testing.T, url string) (int, map[string]any) {
	t.Helper()
	resp, b := doJSON(t, http.MethodPost, url, map[string]any{"period": "2026-01-06T09:00:00Z"})
	return resp.StatusCode, b
}
