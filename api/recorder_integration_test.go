package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Hujjatga bo'ysunuvchi ma'lumot registri (recorder: true) — 2026-09-14,
// Postgres va SQLite ustida. Foydalanuvchi bilan kelishilgan qoidalar:
// qatorlar faqat hujjat orqali (to'g'ridan-to'g'ri POST — 409), bir xil
// o'lchov+sana ikkinchi hujjat tomonidan yozilsa — o'tkazish xatosi (409).

func createPriceSetting(t *testing.T, ts *httptest.Server, number string, rows ...map[string]any) string {
	t.Helper()
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/PriceSetting", map[string]any{
		"header":   map[string]any{"number": number},
		"sections": map[string]any{"rows": rows},
	})
	id, _ := body["id"].(string)
	if resp.StatusCode != http.StatusCreated || id == "" {
		t.Fatalf("PriceSetting yaratilmadi: %d %v", resp.StatusCode, body)
	}
	return id
}

func runRecorderInfoRegister(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/info-registers/SetPrices"
	docURL := ts.URL + "/api/v1/documents/PriceSetting/"
	itemA := createTestItem(t, ts, "Choy")
	itemB := createTestItem(t, ts, "Qahva")

	post := func(id, period string) (*http.Response, map[string]any) {
		t.Helper()
		return doJSON(t, http.MethodPost, docURL+id+"/post", map[string]any{"period": period})
	}
	count := func(recorder string) int {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, base+"?recorder_id="+recorder, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET SetPrices?recorder_id: %d", resp.StatusCode)
		}
		return len(rows)
	}
	slice := func(req map[string]any) map[string]string {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodPost, base+"/slice-last", req)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("slice-last: %d", resp.StatusCode)
		}
		out := map[string]string{}
		for _, r := range rows {
			item, _ := r["item"].(string)
			price, _ := r["price"].(string)
			out[item] = price
		}
		return out
	}

	doc1 := createPriceSetting(t, ts, "N-1", map[string]any{"item": itemA, "price": "10"}, map[string]any{"item": itemB, "price": "5"})
	resp, body := post(doc1, "2026-09-01T00:00:00Z")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("doc1 Post: %d %v", resp.StatusCode, body)
	}
	if recs, _ := body["records"].([]any); len(recs) != 2 {
		t.Errorf("Post javobida 2 ta records kutilgandi: %v", body["records"])
	}
	resp, rows := doJSONArray(t, http.MethodGet, base+"?recorder_id="+doc1, nil)
	if resp.StatusCode != http.StatusOK || len(rows) != 2 || rows[0]["recorder_type"] != "PriceSetting" {
		t.Fatalf("doc1 yozgan qatorlar: %d %v", resp.StatusCode, rows)
	}

	resp, body = doJSON(t, http.MethodPost, base, map[string]any{"item": itemA, "period": "2026-09-02T00:00:00Z", "price": "1"})
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("hujjatga bo'ysunuvchi registrga to'g'ridan-to'g'ri POST 409 bo'lishi kerak: %d %v", resp.StatusCode, body)
	}

	if got := slice(map[string]any{}); got[itemA] != "10.00" || got[itemB] != "5.00" {
		t.Errorf("doc1'dan keyin slice-last: %v", got)
	}

	doc2 := createPriceSetting(t, ts, "N-2", map[string]any{"item": itemA, "price": "12"})
	if resp, body := post(doc2, "2026-09-10T00:00:00Z"); resp.StatusCode != http.StatusOK {
		t.Fatalf("doc2 Post: %d %v", resp.StatusCode, body)
	}
	if got := slice(map[string]any{}); got[itemA] != "12.00" {
		t.Errorf("doc2'dan keyin joriy narx: %v", got)
	}
	if got := slice(map[string]any{"as_of": "2026-09-05T00:00:00Z"}); got[itemA] != "10.00" {
		t.Errorf("as_of=09-05 narx: %v", got)
	}

	// Bir xil tovar + bir xil sana — boshqa hujjat: o'tkazish rad etiladi.
	doc3 := createPriceSetting(t, ts, "N-3", map[string]any{"item": itemA, "price": "99"})
	resp, body = post(doc3, "2026-09-10T00:00:00Z")
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("takroriy o'lchov+sana uchun 409 kutilgandi: %d %v", resp.StatusCode, body)
	}
	if n := count(doc3); n != 0 {
		t.Errorf("rad etilgan doc3 qator yozmasligi kerak: %d", n)
	}
	_, got := doJSON(t, http.MethodGet, docURL+doc3, nil)
	if h, _ := got["header"].(map[string]any); h["posted"] != false {
		t.Errorf("rad etilgan doc3 posted=false qolishi kerak: %v", h)
	}

	// Unpost — shu hujjat qatorlari o'chadi, narx oldingisiga qaytadi.
	if resp, body := doJSON(t, http.MethodPost, docURL+doc2+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("doc2 Unpost: %d %v", resp.StatusCode, body)
	}
	if n := count(doc2); n != 0 {
		t.Errorf("Unpost'dan keyin doc2 qatorlari qolgan: %d", n)
	}
	if got := slice(map[string]any{}); got[itemA] != "10.00" {
		t.Errorf("doc2 Unpost'dan keyin narx 10.00 ga qaytishi kerak: %v", got)
	}
	// Endi doc3 (09-10) o'tkazilishi mumkin.
	if resp, body := post(doc3, "2026-09-10T00:00:00Z"); resp.StatusCode != http.StatusOK {
		t.Errorf("doc2 bekor qilingach doc3 o'tishi kerak: %d %v", resp.StatusCode, body)
	}
}

func TestIntegration_RecorderInfoRegister(t *testing.T) {
	ts, _ := testServer(t)
	runRecorderInfoRegister(t, ts)
}

func TestSQLite_RecorderInfoRegister(t *testing.T) {
	runRecorderInfoRegister(t, testServerSQLite(t))
}
