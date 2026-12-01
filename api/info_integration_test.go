package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Ma'lumot registri endpoint'lari (2026-09-14) — Postgres va SQLite ustida.

func runInfoRegisters(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/info-registers"
	itemA := createTestItem(t, ts, "Olma")
	itemB := createTestItem(t, ts, "Nok")

	// --- Periodik: Prices ---
	for _, row := range []map[string]any{
		{"item": itemA, "period": "2026-09-01T00:00:00Z", "price": "10.5"},
		{"item": itemA, "period": "2026-09-10T00:00:00Z", "price": "12"},
		{"item": itemB, "period": "2026-09-05T00:00:00Z", "price": "7.00"},
	} {
		resp, body := doJSON(t, http.MethodPost, base+"/Prices", row)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("Prices POST %v: %d %v", row, resp.StatusCode, body)
		}
	}
	resp, body := doJSON(t, http.MethodPost, base+"/Prices", map[string]any{"item": itemA, "period": "2026-09-01T00:00:00Z", "price": "99"})
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("bir xil period+o'lchov uchun 409 kutilgandi: %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodPost, base+"/Prices", map[string]any{"item": itemA, "price": "1"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("period'siz periodik yozuv uchun 400 kutilgandi: %d %v", resp.StatusCode, body)
	}

	sliceLast := func(req map[string]any) map[string]string {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodPost, base+"/Prices/slice-last", req)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("slice-last %v: %d", req, resp.StatusCode)
		}
		out := map[string]string{}
		for _, r := range rows {
			item, _ := r["item"].(string)
			price, _ := r["price"].(string)
			out[item] = price
		}
		return out
	}
	if got := sliceLast(map[string]any{}); got[itemA] != "12.00" || got[itemB] != "7.00" || len(got) != 2 {
		t.Errorf("joriy slice-last: %v", got)
	}
	if got := sliceLast(map[string]any{"as_of": "2026-09-06T00:00:00Z"}); got[itemA] != "10.50" || got[itemB] != "7.00" {
		t.Errorf("as_of=09-06 slice-last: %v", got)
	}
	if got := sliceLast(map[string]any{"as_of": "2026-09-06T00:00:00Z", "keys": []map[string]any{{"item": itemA}}}); len(got) != 1 || got[itemA] != "10.50" {
		t.Errorf("keys+as_of slice-last: %v", got)
	}
	if got := sliceLast(map[string]any{"as_of": "2026-08-01T00:00:00Z"}); len(got) != 0 {
		t.Errorf("hali qiymat bo'lmagan sana uchun bo'sh natija kutilgandi: %v", got)
	}

	resp, all := doJSONArray(t, http.MethodGet, base+"/Prices?item="+itemA, nil)
	if resp.StatusCode != http.StatusOK || len(all) != 2 {
		t.Errorf("Prices tarixi (itemA): %d %v", resp.StatusCode, all)
	}

	// --- Noperiodik: ItemWarehouse (UPSERT) ---
	for _, wh := range []string{"W1", "W2"} {
		resp, body := doJSON(t, http.MethodPost, base+"/ItemWarehouse", map[string]any{"item": itemA, "warehouse": wh})
		if resp.StatusCode != http.StatusOK || body["warehouse"] != wh {
			t.Fatalf("ItemWarehouse UPSERT %s: %d %v", wh, resp.StatusCode, body)
		}
	}
	resp, current := doJSONArray(t, http.MethodGet, base+"/ItemWarehouse", nil)
	if resp.StatusCode != http.StatusOK || len(current) != 1 || current[0]["warehouse"] != "W2" {
		t.Errorf("noperiodik registrda bitta joriy qator (W2) kutilgandi: %v", current)
	}
	resp, body = doJSON(t, http.MethodPost, base+"/ItemWarehouse/slice-last", map[string]any{})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noperiodik registrda slice-last 400 bo'lishi kerak: %d %v", resp.StatusCode, body)
	}

	resp, _ = doJSON(t, http.MethodGet, base+"/Yoq", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum registr 404 bo'lishi kerak: %d", resp.StatusCode)
	}
}

func TestIntegration_InfoRegisters(t *testing.T) {
	ts, _ := testServer(t)
	runInfoRegisters(t, ts)
}

func TestSQLite_InfoRegisters(t *testing.T) { runInfoRegisters(t, testServerSQLite(t)) }
