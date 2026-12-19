package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Mapping natijasini nishon leder'ga yozish (2026-10-02): idempotent, Unpost'dan keyin qayta yozish eskisini olib tashlaydi.

func TestSQLite_MappingMaterialize(t *testing.T) { runMaterialize(t, testServerSQLiteDemo(t, nil)) }

func TestIntegration_MappingMaterialize(t *testing.T) {
	runMaterialize(t, testServerPostgresDemo(t, nil))
}

func runMaterialize(t *testing.T, ts *httptest.Server) {
	cp := demoCounterparty(t, ts, "K")
	_, accs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	ids := map[string]string{}
	for _, a := range accs {
		ids[a["code"].(string)], _ = a["id"].(string)
	}
	expense := func(code, amount string) string {
		t.Helper()
		resp, d := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": ids[code], "amount": amount, "note": "n"}, "sections": map[string]any{}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("expense: %d %v", resp.StatusCode, d)
		}
		id := d["id"].(string)
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense/"+id+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
			t.Fatalf("post: %d %v", resp.StatusCode, b)
		}
		return id
	}
	expense("9410", "30.00")
	second := expense("9420", "20.00")

	url := ts.URL + "/api/v1/chart-mappings/NationalToIFRS/materialize"
	body := map[string]any{"ledger": "Journal", "into": "JournalIFRS"}
	resp, res := doJSON(t, http.MethodPost, url, body)
	if resp.StatusCode != http.StatusOK || res["written"] != float64(2) || res["replaced"] != float64(0) {
		t.Fatalf("materialize: %d %v", resp.StatusCode, res)
	}
	count := func() ([]map[string]any, map[string]string) {
		_, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/ledgers/JournalIFRS", nil)
		_, accsI := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/IFRS", nil)
		code := map[string]string{}
		for _, a := range accsI {
			code[a["id"].(string)] = a["code"].(string)
		}
		return rows, code
	}
	rows, code := count()
	if len(rows) != 2 {
		t.Fatalf("nishon leder: %d qator", len(rows))
	}
	for _, r := range rows {
		if code[r["debit_account"].(string)] != "5000" || code[r["credit_account"].(string)] != "2100" || r["recorder_type"] != "mapping:NationalToIFRS" {
			t.Errorf("qator: %v", r)
		}
	}

	// Idempotent: qayta yozish ikkilanmaydi.
	resp, res = doJSON(t, http.MethodPost, url, body)
	if resp.StatusCode != http.StatusOK || res["written"] != float64(2) || res["replaced"] != float64(2) {
		t.Fatalf("qayta: %d %v", resp.StatusCode, res)
	}
	if rows, _ = count(); len(rows) != 2 {
		t.Errorf("qayta yozishdan keyin %d qator (2 kutilgan)", len(rows))
	}

	// Manba hujjat Unpost -> uning tarjimasi şu bekor qiliş bilan birga öçadi (tekşiruv №12, 2026-12-20).
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense/"+second+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost: %d %v", resp.StatusCode, b)
	}
	if rows, _ = count(); len(rows) != 1 {
		t.Errorf("unpost'dan keyin (qayta yozişsiz) %d qator (1 kutilgan)", len(rows))
	}
	resp, res = doJSON(t, http.MethodPost, url, body)
	if resp.StatusCode != http.StatusOK || res["written"] != float64(1) || res["replaced"] != float64(1) {
		t.Fatalf("unpost'dan keyin: %d %v", resp.StatusCode, res)
	}
	if rows, _ = count(); len(rows) != 1 {
		t.Errorf("unpost'dan keyin %d qator (1 kutilgan)", len(rows))
	}

	// Xatolar: noto'g'ri nishon, mos kelmaydigan reja, noma'lum mapping.
	for name, b := range map[string]map[string]any{
		"into manba bilan bir xil": {"ledger": "Journal", "into": "Journal"},
		"into yo'q":                {"ledger": "Journal"},
		"ledger yo'q":              {"into": "JournalIFRS"},
		"noto'g'ri sana":           {"ledger": "Journal", "into": "JournalIFRS", "from": "kecha"},
	} {
		if resp, _ := doJSON(t, http.MethodPost, url, b); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", name, resp.StatusCode)
		}
	}
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/chart-mappings/Yoq/materialize", body); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum mapping: %d", resp.StatusCode)
	}
}
