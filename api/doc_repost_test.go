package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// O'tkazilgan hujjatni tahrirlab qayta o'tkazish (0.56, POST .../repost) - demo sxema, Stock tartibga bog'liq deb belgilangan.

func TestSQLite_DocumentRepost(t *testing.T) {
	runDocumentRepost(t, testServerSQLiteReg(t, sequenced(demoSchema(t), "Stock"), fixedNow, nil))
}

func TestIntegration_DocumentRepost(t *testing.T) {
	runDocumentRepost(t, testServerPostgresReg(t, sequenced(demoSchema(t), "Stock"), fixedNow, nil))
}

func runDocumentRepost(t *testing.T, ts *httptest.Server) {
	resp, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unit: %d %v", resp.StatusCode, unit)
	}
	resp, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "5000.00"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, item)
	}
	itemID := item["id"].(string)
	cp := demoCounterparty(t, ts, "Kontragent")

	rows := func(qty, price string) map[string]any {
		return map[string]any{"rows": []map[string]any{{"item": itemID, "quantity": qty, "price": price}}}
	}
	create := func(doc string, header map[string]any, qty, price string) string {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, map[string]any{"header": header, "sections": rows(qty, price)})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s yaratilmadi: %d %v", doc, resp.StatusCode, body)
		}
		return body["id"].(string)
	}
	post := func(doc, id, period string) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/post", map[string]any{"period": period})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", doc, resp.StatusCode, body)
		}
	}
	get := func(doc, id string) (map[string]any, string) {
		t.Helper()
		resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/"+doc+"/"+id, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("get: %d %v", resp.StatusCode, body)
		}
		header := body["header"].(map[string]any)
		secs := body["sections"].(map[string]any)["rows"].([]any)
		q, _ := secs[0].(map[string]any)["quantity"].(string)
		return header, trimZeros(q)
	}
	repost := func(doc, id string, body map[string]any) (int, map[string]any) {
		t.Helper()
		resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/repost", body)
		return resp.StatusCode, out
	}
	stock := func() string {
		t.Helper()
		resp, got := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/registers/Stock/balances", map[string]any{
			"resources": []string{"quantity"}, "keys": []map[string]any{{"item": itemID}},
		})
		if resp.StatusCode != http.StatusOK || len(got) != 1 {
			t.Fatalf("balances: %d %v", resp.StatusCode, got)
		}
		q, _ := got[0]["resources"].(map[string]any)["quantity"].(string)
		return trimZeros(q)
	}

	receipt := create("Receipt", map[string]any{"supplier": cp, "date": "2026-09-01T09:00:00Z"}, "10", "5000.00")
	post("Receipt", receipt, "2026-09-01T09:00:00Z")
	sale := create("Sale", map[string]any{"customer": cp, "date": "2026-09-16T10:00:00Z"}, "3", "6000.00")
	post("Sale", sale, "2026-09-16T10:00:00Z")
	if q := stock(); q != "7" {
		t.Fatalf("boshlang'ich qoldiq: %s", q)
	}

	// Oddiy PUT o'tkazilgan hujjatni hamon rad etadi (REST shartnomasi o'zgarmadi).
	if resp, body := doJSON(t, http.MethodPut, ts.URL+"/api/v1/documents/Sale/"+sale, map[string]any{"sections": rows("5", "6000.00")}); resp.StatusCode != http.StatusConflict {
		t.Fatalf("PUT o'tkazilgan hujjat: 409 kutilgandi, %d %v", resp.StatusCode, body)
	}

	// 1. Muvaffaqiyatli qayta o'tkazish: 3 -> 5.
	h, _ := get("Sale", sale)
	if code, body := repost("Sale", sale, map[string]any{"sections": rows("5", "6000.00"), "version": h["version"]}); code != http.StatusOK || body["reposted"] != true {
		t.Fatalf("repost: %d %v", code, body)
	}
	h, q := get("Sale", sale)
	if h["posted"] != true || q != "5" {
		t.Fatalf("qayta o'tkazilgandan keyin: posted=%v quantity=%s", h["posted"], q)
	}
	if s := stock(); s != "5" {
		t.Fatalf("qoldiq 5 bo'lishi kerak edi: %s", s)
	}

	// 2. Eskirgan versiya - 409, hech narsa o'zgarmaydi.
	if code, body := repost("Sale", sale, map[string]any{"sections": rows("1", "6000.00"), "version": 1}); code != http.StatusConflict {
		t.Fatalf("eskirgan versiya: 409 kutilgandi, %d %v", code, body)
	}

	// 3. Qoldiq yetmaydi (operativ sotuv 20 > 10) - 422, hujjat ESKI mazmuni bilan o'tkazilgan qoladi.
	code, body := repost("Sale", sale, map[string]any{"sections": rows("20", "6000.00")})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("yetmaydigan qoldiq: 422 kutilgandi, %d %v", code, body)
	}
	if e, _ := body["error"].(string); !strings.Contains(e, "qoldiq yetarli emas") {
		t.Errorf("xato matni: %v", body)
	}
	h, q = get("Sale", sale)
	if h["posted"] != true || q != "5" {
		t.Fatalf("tiklash: posted=%v quantity=%s (5 va true kutilgandi)", h["posted"], q)
	}
	if s := stock(); s != "5" {
		t.Fatalf("tiklashdan keyin qoldiq 5 bo'lishi kerak edi: %s", s)
	}

	// Ikkinchi kirim (kechroq sana, shu ta'minotchi) - Journal'da kirimning hisoblariga keyingi provodka ham bor.
	receipt2 := create("Receipt", map[string]any{"supplier": cp, "date": "2026-09-02T09:00:00Z"}, "2", "5000.00")
	post("Receipt", receipt2, "2026-09-02T09:00:00Z")

	// 4. Oldingi hujjat (kirim): oddiy bekor qilishni keyingi sotuv hamon bloklaydi (409), qayta o'tkazish esa 1C kabi
	// o'tadi va ketma-ketlikni kirim sanasidan buzilgan deb belgilaydi.
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/"+receipt+"/unpost", nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("oddiy unpost: 409 kutilgandi, %d %v", resp.StatusCode, body)
	}
	if code, body := repost("Receipt", receipt, map[string]any{"sections": rows("8", "5000.00")}); code != http.StatusOK {
		t.Fatalf("oldingi kirimni qayta o'tkazish: %d %v", code, body)
	}
	if h, q := get("Receipt", receipt); h["posted"] != true || q != "8" {
		t.Fatalf("kirim: posted=%v quantity=%s (true va 8 kutilgandi)", h["posted"], q)
	}
	if s := stock(); s != "5" {
		t.Fatalf("kirim 8 + 2, sotuv 5 - qoldiq 5 bo'lishi kerak edi: %s", s)
	}
	if resp, st := doJSON(t, http.MethodGet, ts.URL+"/api/v1/repost", nil); resp.StatusCode != http.StatusOK || st["sequence_from"] != "2026-09-01T09:00:00Z" {
		t.Fatalf("ketma-ketlik kirim sanasidan buzilgan bo'lishi kerak edi: %d %v", resp.StatusCode, st)
	}

	// 5. O'tkazilmagan hujjat - 409 (u oddiy PUT bilan saqlanadi).
	draft := create("Sale", map[string]any{"customer": cp, "date": "2026-09-16T11:00:00Z"}, "1", "6000.00")
	if code, body := repost("Sale", draft, map[string]any{"sections": rows("2", "6000.00")}); code != http.StatusConflict {
		t.Fatalf("o'tkazilmagan hujjat: 409 kutilgandi, %d %v", code, body)
	}

	// 6. O'chirishga belgilangan hujjat - 409.
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+draft+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("belgilash: %d %v", resp.StatusCode, body)
	}
	if code, body := repost("Sale", draft, map[string]any{"sections": rows("2", "6000.00")}); code != http.StatusConflict {
		t.Fatalf("belgilangan hujjat: 409 kutilgandi, %d %v", code, body)
	}

	// 7. Noma'lum hujjat - 404.
	if code, body := repost("Sale", "00000000-0000-0000-0000-000000000000", map[string]any{}); code != http.StatusNotFound {
		t.Fatalf("noma'lum hujjat: 404 kutilgandi, %d %v", code, body)
	}
}

func trimZeros(q string) string {
	if strings.Contains(q, ".") {
		q = strings.TrimRight(strings.TrimRight(q, "0"), ".")
	}
	return q
}
