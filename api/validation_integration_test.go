package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Qo'shimcha integratsion qamrov (2026-09-14): ilgari UMUMAN tekshirilmagan
// yo'llar — PUT /documents (0% edi), catalog GET noma'lum id, decimal'ni
// JSON SON sifatida yuborish (AGENTS.md rule 1 — uchidan-uchiga HTTP orqali),
// registr balans so'rovi validatsiyasi.

// TestIntegration_DocumentUpdate — Create -> PUT (header qisman + bo'lim
// to'liq almashtiriladi) -> GET -> Post -> PUT RAD etiladi (o'tkazilgan
// hujjat tahrirlanmaydi) -> Unpost -> PUT yana ruxsat.
func TestIntegration_DocumentUpdate(t *testing.T) {
	ts, _ := testServer(t)
	runDocumentUpdate(t, ts)
}

func runDocumentUpdate(t *testing.T, ts *httptest.Server) {

	_, itemResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Printer"})
	itemID, _ := itemResp["id"].(string)
	if itemID == "" {
		t.Fatalf("item yaratilmadi: %v", itemResp)
	}

	resp, created := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
		"header": map[string]any{"number": "U-1", "warehouse": "W1", "amount": "10.00"},
		"sections": map[string]any{
			"rows": []map[string]any{{"item": itemID, "qty": "1.000"}, {"item": itemID, "qty": "2.000"}},
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: status=%d body=%v", resp.StatusCode, created)
	}
	docURL := ts.URL + "/api/v1/documents/Sale/" + created["id"].(string)

	resp, body := doJSON(t, http.MethodPut, docURL, map[string]any{
		"header":   map[string]any{"number": "U-1-tahrir"},
		"sections": map[string]any{"rows": []map[string]any{{"item": itemID, "qty": "5.000"}}},
	})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("update: status=%d body=%v", resp.StatusCode, body)
	}

	_, got := doJSON(t, http.MethodGet, docURL, nil)
	header, _ := got["header"].(map[string]any)
	if header["number"] != "U-1-tahrir" || header["warehouse"] != "W1" {
		t.Fatalf("header qisman yangilanmadi (warehouse saqlanishi kerak edi): %v", header)
	}
	sections, _ := got["sections"].(map[string]any)
	rows, _ := sections["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("bo'lim TO'LIQ almashtirilishi kerak edi (1 qator): %v", rows)
	}
	if row, _ := rows[0].(map[string]any); row["qty"] != "5.000" {
		t.Fatalf("kutilmagan qator: %v", rows[0])
	}

	resp, body = doJSON(t, http.MethodPost, docURL+"/post", map[string]any{"period": "2026-09-14T00:00:00Z"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post: status=%d body=%v", resp.StatusCode, body)
	}

	resp, body = doJSON(t, http.MethodPut, docURL, map[string]any{"header": map[string]any{"number": "taqiqlangan"}})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("o'tkazilgan hujjatni tahrirlash 409 bilan rad etilishi kerak edi: status=%d body=%v", resp.StatusCode, body)
	}
	_, got = doJSON(t, http.MethodGet, docURL, nil)
	if h, _ := got["header"].(map[string]any); h["number"] != "U-1-tahrir" {
		t.Fatalf("rad etilgan PUT baribir yozib yuborgan: %v", h)
	}

	resp, body = doJSON(t, http.MethodPost, docURL+"/unpost", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost: status=%d body=%v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodPut, docURL, map[string]any{"header": map[string]any{"number": "U-1-qayta"}})
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost'dan keyin tahrirlash ruxsat etilishi kerak edi: status=%d body=%v", resp.StatusCode, body)
	}
}

func TestIntegration_DocumentUpdate_UnknownDocument_404(t *testing.T) {
	ts, _ := testServer(t)
	resp, body := doJSON(t, http.MethodPut, ts.URL+"/api/v1/documents/Sale/0190c0de-0000-7000-8000-000000000099",
		map[string]any{"header": map[string]any{"number": "X"}})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d body=%v", resp.StatusCode, body)
	}
}

func TestIntegration_CatalogGet_UnknownID_404(t *testing.T) {
	ts, _ := testServer(t)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items/0190c0de-0000-7000-8000-000000000099", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d body=%v", resp.StatusCode, body)
	}
}

// TestIntegration_DocumentCreate_DecimalAsJSONNumber_400 — AGENTS.md rule 1
// uchidan-uchiga: "amount": 150000.00 (JSON SON) — 400, hujjat YARATILMAYDI.
func TestIntegration_DocumentCreate_DecimalAsJSONNumber_400(t *testing.T) {
	ts, _ := testServer(t)
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
		"header": map[string]any{"number": "F-1", "warehouse": "W", "amount": 150000.00},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("decimal JSON son uchun 400 kutilgandi: status=%d body=%v", resp.StatusCode, body)
	}
}

func TestIntegration_DocumentCreate_UnknownSection_400(t *testing.T) {
	ts, _ := testServer(t)
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
		"header":   map[string]any{"number": "F-2", "warehouse": "W", "amount": "1.00"},
		"sections": map[string]any{"yoq": []map[string]any{{"qty": "1.000"}}},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d body=%v", resp.StatusCode, body)
	}
}

func TestIntegration_RegisterBalances_Validation(t *testing.T) {
	ts, _ := testServer(t)
	cases := []struct {
		name   string
		url    string
		body   map[string]any
		status int
	}{
		{"noma'lum registr", "/api/v1/registers/Yoq/balances",
			map[string]any{"resources": []string{"quantity"}, "keys": []map[string]any{{"warehouse": "W"}}}, http.StatusNotFound},
		{"bo'sh resources", "/api/v1/registers/Stock/balances",
			map[string]any{"resources": []string{}, "keys": []map[string]any{{"warehouse": "W"}}}, http.StatusBadRequest},
		{"noma'lum resurs", "/api/v1/registers/Stock/balances",
			map[string]any{"resources": []string{"yoq"}, "keys": []map[string]any{{"warehouse": "W"}}}, http.StatusBadRequest},
		{"bo'sh keys", "/api/v1/registers/Stock/balances",
			map[string]any{"resources": []string{"quantity"}, "keys": []map[string]any{}}, http.StatusBadRequest},
		{"noma'lum o'lchov", "/api/v1/registers/Stock/balances",
			map[string]any{"resources": []string{"quantity"}, "keys": []map[string]any{{"yoq": "W"}}}, http.StatusBadRequest},
		{"noto'g'ri as_of", "/api/v1/registers/Stock/balances",
			map[string]any{"resources": []string{"quantity"}, "keys": []map[string]any{{"warehouse": "W"}}, "as_of": "14.09.2026"}, http.StatusBadRequest},
	}
	for _, c := range cases {
		resp, body := doJSON(t, http.MethodPost, ts.URL+c.url, c.body)
		if resp.StatusCode != c.status {
			t.Errorf("%s: status=%d, kutilgan %d, body=%v", c.name, resp.StatusCode, c.status, body)
		}
	}
}

func TestIntegration_RegisterFind_UnknownFilter_400(t *testing.T) {
	ts, _ := testServer(t)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock?yoq=1", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d body=%v", resp.StatusCode, body)
	}
}
