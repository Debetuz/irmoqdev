package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// HTTP servislar (2026-12-01): Savdo `Shop` servisi — qoldiq so'rovi va buyurtma qabul qilish.

func TestSQLite_HTTPService_Shop(t *testing.T) { runHTTPServiceShop(t, testServerSQLiteSavdo(t)) }
func TestIntegration_HTTPService_Shop(t *testing.T) {
	runHTTPServiceShop(t, testServerPostgresSavdo(t))
}

func hsDo(t *testing.T, method, url, body string) (int, map[string]any, http.Header) {
	t.Helper()
	var rdr *bytes.Reader
	if body != "" {
		rdr = bytes.NewReader([]byte(body))
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, url, rdr)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	var got map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&got)
	return resp.StatusCode, got, resp.Header
}

func runHTTPServiceShop(t *testing.T, ts *httptest.Server) {
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	unit := mk("Units", map[string]any{"title": "dona"})
	item := mk("Items", map[string]any{"title": "Daftar", "sku": "D-001", "unit": unit})
	wh := mk("Warehouses", map[string]any{"title": "Ombor"})
	sup := mk("Counterparties", map[string]any{"title": "Ta'minotchi", "tin": "100000100"})
	mk("Counterparties", map[string]any{"title": "Xaridor", "tin": "100000200"})
	if resp, c := doJSON(t, http.MethodPut, ts.URL+"/api/v1/constants", map[string]any{"values": map[string]any{"main_warehouse": wh}, "version": 0}); resp.StatusCode != http.StatusOK {
		t.Fatalf("constants: %d %v", resp.StatusCode, c)
	}
	resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase", map[string]any{
		"header":   map[string]any{"supplier": sup, "warehouse": wh},
		"sections": map[string]any{"rows": []any{map[string]any{"item": item, "quantity": "7", "price": "100.00", "amount": "700.00"}}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Purchase: %d %v", resp.StatusCode, got)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase/"+got["id"].(string)+"/post", map[string]any{"period": "2026-01-02T09:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("post: %d %v", resp.StatusCode, b)
	}

	// GET qoldiq.
	code, body, _ := hsDo(t, http.MethodGet, ts.URL+"/hs/Shop/stock/D-001", "")
	if code != http.StatusOK || body["title"] != "Daftar" || trimDec(body["quantity"].(string)) != "7" {
		t.Fatalf("stock: %d %v", code, body)
	}
	// Servis nomi katta-kichik harfga sezgir emas; noma'lum SKU — skriptning 404 javobi.
	if code, body, _ = hsDo(t, http.MethodGet, ts.URL+"/hs/shop/stock/NOPE", ""); code != http.StatusNotFound || body["sku"] != "NOPE" {
		t.Errorf("noma'lum sku: %d %v", code, body)
	}
	// Yo'l yo'q — 404, metod yo'q — 405, servis yo'q — 404.
	if code, _, _ = hsDo(t, http.MethodGet, ts.URL+"/hs/Shop/nothing", ""); code != http.StatusNotFound {
		t.Errorf("yo'l yo'q: %d", code)
	}
	if code, _, _ = hsDo(t, http.MethodDelete, ts.URL+"/hs/Shop/orders", ""); code != http.StatusMethodNotAllowed {
		t.Errorf("metod yo'q: %d", code)
	}
	if code, _, _ = hsDo(t, http.MethodGet, ts.URL+"/hs/Nope/x", ""); code != http.StatusNotFound {
		t.Errorf("servis yo'q: %d", code)
	}

	// POST buyurtma -> CustomerOrder yaratiladi (o'tkazilmagan).
	code, body, hdr := hsDo(t, http.MethodPost, ts.URL+"/hs/Shop/orders",
		`{"customer_tin": "100000200", "comment": "saytdan", "rows": [{"sku": "D-001", "quantity": "2", "price": "15000.50"}]}`)
	if code != http.StatusCreated || body["accepted"] != float64(1) {
		t.Fatalf("order: %d %v", code, body)
	}
	if !strings.Contains(hdr.Get("X-Irmoq-Created"), "CustomerOrder") {
		t.Errorf("X-Irmoq-Created = %q", hdr.Get("X-Irmoq-Created"))
	}
	cr, _ := body["created"].([]any)
	if len(cr) != 1 {
		t.Fatalf("created = %v", body["created"])
	}
	id := cr[0].(map[string]any)["id"].(string)
	resp, doc := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/CustomerOrder/"+id, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("order get: %d %v", resp.StatusCode, doc)
	}
	h := doc["header"].(map[string]any)
	if h["comment"] != "saytdan" || h["warehouse"] != wh || h["posted"] != false {
		t.Errorf("order header = %v", h)
	}
	rows := doc["sections"].(map[string]any)["rows"].([]any)
	if r := rows[0].(map[string]any); r["item"] != item || trimDec(r["amount"].(string)) != "30001" {
		t.Errorf("order row = %v", r)
	}

	// Jismoniy shaxs: xaridor ПИНФЛ bo'yicha topiladi.
	mk("Counterparties", map[string]any{"title": "Aliyev Vali", "pinfl": "31234567890123"})
	if code, body, _ := hsDo(t, http.MethodPost, ts.URL+"/hs/Shop/orders",
		`{"customer_tin": "31234567890123", "rows": [{"sku": "D-001", "quantity": "1", "price": "100.00"}]}`); code != http.StatusCreated {
		t.Fatalf("ПИНФЛ bo'yicha buyurtma: %d %v", code, body)
	}

	// reject -> 422, hech narsa yozilmaydi.
	_, before := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/CustomerOrder", nil)
	if code, body, _ = hsDo(t, http.MethodPost, ts.URL+"/hs/Shop/orders", `{"customer_tin": "100000200", "rows": [{"sku": "NOPE", "quantity": "1", "price": "1"}]}`); code != http.StatusUnprocessableEntity {
		t.Errorf("reject: %d %v", code, body)
	}
	if code, _, _ = hsDo(t, http.MethodPost, ts.URL+"/hs/Shop/orders", `not json`); code != http.StatusBadRequest {
		t.Errorf("JSON emas: %d", code)
	}
	_, after := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/CustomerOrder", nil)
	if len(after) != len(before) {
		t.Errorf("xatolarda hujjat yozildi: %d -> %d", len(before), len(after))
	}

	// JSON kasr son float'ga AYLANMAYDI — literal matn sifatida skriptga beriladi (aniq).
	code, body, _ = hsDo(t, http.MethodPost, ts.URL+"/hs/Shop/orders", `{"customer_tin": "100000200", "rows": [{"sku": "D-001", "quantity": 3, "price": 0.10}]}`)
	if code != http.StatusCreated {
		t.Fatalf("son literal: %d %v", code, body)
	}
	id2 := body["created"].([]any)[0].(map[string]any)["id"].(string)
	_, doc2 := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/CustomerOrder/"+id2, nil)
	if r := doc2["sections"].(map[string]any)["rows"].([]any)[0].(map[string]any); trimDec(r["amount"].(string)) != "0.3" {
		t.Errorf("0.10 * 3 = %v (kutilgan 0.30)", r["amount"])
	}

	// /metadata ro'yxati.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if hs, _ := meta["http_services"].([]any); len(hs) != 1 {
		t.Errorf("http_services = %v", meta["http_services"])
	}
}

// Ruxsat: Seller roli servisni chaqira olmaydi, ShopBot (API token) — chaqiradi; OpenAPI'da yo'llar bor.
func TestSQLite_HTTPService_Auth(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteSavdoWith(t, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	for _, u := range []struct{ name, role string }{{"seller", "Seller"}, {"bot", "ShopBot"}} {
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": u.name, "password": pw, "roles": []string{u.role}}); code != http.StatusCreated {
			t.Fatalf("user %s: %d %v", u.name, code, b)
		}
	}
	seller := rbacLogin(t, base, "seller", pw)
	_, tk := rbacCall(t, "POST", base+"/api/v1/tokens", admin, map[string]any{"name": "sayt", "user": "bot"})
	tok := tk["token"].(string)
	if code, _ := rbacCall(t, "GET", base+"/hs/Shop/stock/X", "", nil); code != http.StatusUnauthorized {
		t.Errorf("tokensiz: %d", code)
	}
	if code, _ := rbacCall(t, "GET", base+"/hs/Shop/stock/X", seller, nil); code != http.StatusForbidden {
		t.Errorf("Seller: %d", code)
	}
	if code, b := rbacCall(t, "GET", base+"/hs/Shop/stock/X", tok, nil); code != http.StatusNotFound || b["sku"] != "X" {
		t.Errorf("ShopBot token: %d %v", code, b)
	}
	// ShopBot faqat servisni ko'radi — ma'lumotnomani to'g'ridan-to'g'ri emas.
	if code, _ := rbacCall(t, "GET", base+"/api/v1/catalogs/Items", tok, nil); code != http.StatusForbidden {
		t.Errorf("ShopBot ma'lumotnoma: %d", code)
	}
	_, oa := rbacCall(t, "GET", base+"/api/v1/openapi.json", admin, nil)
	ps, _ := oa["paths"].(map[string]any)
	if _, ok := ps["/hs/Shop/stock/{sku}"]; !ok {
		t.Errorf("OpenAPI'da /hs/Shop/stock/{sku} yo'q")
	}
	if p, _ := ps["/hs/Shop/orders"].(map[string]any); p["post"] == nil {
		t.Errorf("OpenAPI'da POST /hs/Shop/orders yo'q")
	}
}
