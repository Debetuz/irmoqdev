package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// movement_kind (2026-09-19) — demo sxema: Receipt "receipt", Sale "expense",
// resurs qiymatlari MUSBAT kiritilgan; qoldiq va hisobot yo'nalish bo'yicha ishoralanadi.

func TestSQLite_MovementKind(t *testing.T) { runMovementKind(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_MovementKind(t *testing.T) {
	runMovementKind(t, testServerPostgresDemo(t, fixedNow))
}

func runMovementKind(t *testing.T, ts *httptest.Server) {
	resp, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unit: %d %v", resp.StatusCode, unit)
	}
	resp, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "1000.00"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, item)
	}
	supplier := demoCounterparty(t, ts, "Yetkazuvchi")
	customer := demoCounterparty(t, ts, "Xaridor")
	post := func(doc string, header map[string]any, qty, period string) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, map[string]any{
			"header": header, "sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": qty, "price": "1000.00"}}},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, resp.StatusCode, body)
		}
		resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+body["id"].(string)+"/post", map[string]any{"period": period})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", doc, resp.StatusCode, body)
		}
	}
	post("Receipt", map[string]any{"supplier": supplier}, "10", "2026-09-01T09:00:00Z")
	post("Sale", map[string]any{"customer": customer}, "4", "2026-09-02T09:00:00Z")

	// Xom harakatlar: ikkalasida ham quantity MUSBAT, yo'nalish alohida ustunda.
	resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock", nil)
	if resp.StatusCode != http.StatusOK || len(rows) != 2 {
		t.Fatalf("Stock harakatlari: %d %v", resp.StatusCode, rows)
	}
	kinds := map[string]string{}
	for _, r := range rows {
		kinds[r["movement_kind"].(string)] = trimDec(r["quantity"].(string))
	}
	if kinds["receipt"] != "10" || kinds["expense"] != "4" {
		t.Errorf("harakatlar: %v, kutilgan receipt=10 expense=4 (ikkalasi musbat)", kinds)
	}

	// Yo'nalish bo'yicha filtr; noto'g'ri qiymat — 400.
	resp, rows = doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock?movement_kind=expense", nil)
	if resp.StatusCode != http.StatusOK || len(rows) != 1 || rows[0]["movement_kind"] != "expense" {
		t.Errorf("filtr expense: %d %v", resp.StatusCode, rows)
	}
	if resp, _ := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock?movement_kind=out", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri movement_kind filtri: %d, kutilgan 400", resp.StatusCode)
	}

	// Qoldiq: 10 − 4 = 6.
	resp, bal := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/registers/Stock/balances", map[string]any{
		"resources": []string{"quantity"}, "keys": []map[string]any{{"item": item["id"]}},
	})
	if resp.StatusCode != http.StatusOK || len(bal) != 1 {
		t.Fatalf("balans: %d %v", resp.StatusCode, bal)
	}
	res, _ := bal[0]["resources"].(map[string]any)
	if got := trimDec(res["quantity"].(string)); got != "6" {
		t.Errorf("qoldiq = %s, kutilgan 6", got)
	}

	// Hisobot (StockByItem, guruhlangan): yig'indi ishoralangan — 6, xom yig'indi (14) emas.
	resp, rep := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("hisobot: %d %v", resp.StatusCode, rep)
	}
	totals, _ := rep["totals"].(map[string]any)
	if got := trimDec(totals["quantity"].(string)); got != "6" {
		t.Errorf("hisobot jami = %s, kutilgan 6 (ishoralangan)", got)
	}
}
