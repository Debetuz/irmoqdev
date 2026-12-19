package api

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Tekşiruv №10 (2026-12-20): mapping natijasini yoziş parallel ikki so'rovda qatorlarni ikkilantirmaydi va
// taqiqlaş sanasi yopgan davrga yozmaydi.

func TestSQLite_MappingMaterializeGuards(t *testing.T) {
	runMaterializeGuards(t, testServerSQLiteDemo(t, nil))
}

func TestIntegration_MappingMaterializeGuards(t *testing.T) {
	runMaterializeGuards(t, testServerPostgresDemo(t, nil))
}

func runMaterializeGuards(t *testing.T, ts *httptest.Server) {
	cp := demoCounterparty(t, ts, "K")
	_, accs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	ids := map[string]string{}
	for _, a := range accs {
		ids[a["code"].(string)], _ = a["id"].(string)
	}
	for i, code := range []string{"9410", "9420", "9410"} {
		resp, d := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": ids[code], "amount": "10.00", "note": "n"}, "sections": map[string]any{}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("expense %d: %d %v", i, resp.StatusCode, d)
		}
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense/"+d["id"].(string)+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
			t.Fatalf("post: %d %v", resp.StatusCode, b)
		}
	}

	url := ts.URL + "/api/v1/chart-mappings/NationalToIFRS/materialize"
	body := map[string]any{"ledger": "Journal", "into": "JournalIFRS"}
	var wg sync.WaitGroup
	codes := make([]int, 6)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resp, _ := doJSON(t, http.MethodPost, url, body)
			codes[i] = resp.StatusCode
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		switch c {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
		default:
			t.Fatalf("kutilmagan javob: %v", codes)
		}
	}
	if ok == 0 {
		t.Fatalf("birorta so'rov ham bajarilmadi: %v", codes)
	}
	_, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/ledgers/JournalIFRS", nil)
	if len(rows) != 3 {
		t.Fatalf("parallel yozişdan keyin %d qator (3 kutilgan)", len(rows))
	}

	// Taqiqlaş sanasi: yopilgan davrga yozilmaydi.
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/settings/lock-date", map[string]any{"date": "2026-01-31"}); resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		t.Fatalf("lock-date: %d %v", resp.StatusCode, b)
	}
	resp, res := doJSON(t, http.MethodPost, url, body)
	if resp.StatusCode != http.StatusConflict || res["code"] != "period_locked" {
		t.Fatalf("yopilgan davrga materialize: %d %v", resp.StatusCode, res)
	}
	// Davr taqiqlaş sanasidan keyin bölsa - ruxsat (yozadigan narsa yöq).
	if resp, res := doJSON(t, http.MethodPost, url, map[string]any{"ledger": "Journal", "into": "JournalIFRS", "from": "2026-02-01T00:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("oçiq davr: %d %v", resp.StatusCode, res)
	}
}
