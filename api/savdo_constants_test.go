package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// "Savdo" 4-bosqich (2026-12-01): konstantalar, default_constant, on_change (narx).

func TestSQLite_Savdo_Constants(t *testing.T)      { runSavdoConstants(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Savdo_Constants(t *testing.T) { runSavdoConstants(t, testServerPostgresSavdo(t)) }

func runSavdoConstants(t *testing.T, ts *httptest.Server) {
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}

	// Hali saqlanmagan: default bor (ustama 20), qolganlari null.
	resp, c := doJSON(t, http.MethodGet, ts.URL+"/api/v1/constants", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET constants: %d %v", resp.StatusCode, c)
	}
	vals := c["values"].(map[string]any)
	if vals["retail_markup"] != "20.00" || vals["main_warehouse"] != nil || c["version"].(float64) != 1 { // 1: asosiy taşkilot (seedMainOrg)
		t.Errorf("boshlang'ich konstantalar = %v", c)
	}

	wh := mk("Warehouses", map[string]any{"title": "Asosiy"})
	resp, c = doJSON(t, http.MethodPut, ts.URL+"/api/v1/constants", map[string]any{"values": map[string]any{"main_warehouse": wh, "company_name": "Savdo MChJ", "retail_markup": "25.00"}, "version": 1})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT constants: %d %v", resp.StatusCode, c)
	}
	if v := c["values"].(map[string]any); v["main_warehouse"] != wh || v["retail_markup"] != "25.00" || c["set"].(map[string]any)["company_name"] != true {
		t.Errorf("saqlangandan keyin = %v", c)
	}
	// Eskirgan versiya — 409; noma'lum konstanta — 400; mavjud bo'lmagan ombor — 400.
	if resp, _ := doJSON(t, http.MethodPut, ts.URL+"/api/v1/constants", map[string]any{"values": map[string]any{"company_name": "X"}, "version": 0}); resp.StatusCode != http.StatusConflict {
		t.Errorf("eskirgan versiya: 409 kutilgandi, %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPut, ts.URL+"/api/v1/constants", map[string]any{"values": map[string]any{"yoq": "X"}, "version": 2}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum konstanta: 400 kutilgandi, %d", resp.StatusCode)
	}
	// null — tozalash.
	resp, c = doJSON(t, http.MethodPut, ts.URL+"/api/v1/constants", map[string]any{"values": map[string]any{"company_name": nil}, "version": 2})
	if resp.StatusCode != http.StatusOK || c["values"].(map[string]any)["company_name"] != nil {
		t.Errorf("tozalash: %d %v", resp.StatusCode, c)
	}

	// /metadata: konstantalar va default_constant.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if consts, _ := meta["constants"].([]any); len(consts) != 15 { // telefon roboti (O148): phone_say_name; Savdo 2.1: tax_regime yöq (sana bilan, TaxRegimes); 0.60.2: main_price_type va pos_price_type yuborilmaydi - ular havola qilgan PriceTypes use_price_types öçiq bölgani uçun yaşirin (avval «Общие настройки» sahifasi şu sabab oçilmas edi); // 0.39: retail_customer (kassa); Savdo 1.6: use_currency; 2.0: main_organization, use_organizations, main_price_type, pos_price_type, use_price_types, use_packs, use_variants
		t.Errorf("metadata constants = %v", meta["constants"])
	}

	// on_change: narx — avval Prices yo'q, oxirgi kirim narxi + 25% ustama.
	unit := mk("Units", map[string]any{"title": "dona"})
	item := mk("Items", map[string]any{"title": "Daftar", "sku": "D", "unit": unit})
	sup := mk("Counterparties", map[string]any{"title": "T", "tin": "100000001"})
	resp, p := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase", map[string]any{
		"header": map[string]any{"supplier": sup, "warehouse": wh}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": "1", "price": "100.00", "amount": "100.00"}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Purchase: %d %v", resp.StatusCode, p)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase/"+p["id"].(string)+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("post: %d %v", resp.StatusCode, b)
	}
	onChange := func() map[string]any {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/on-change", map[string]any{
			"field": "rows.item", "header": map[string]any{"warehouse": wh}, "row": map[string]any{"item": item, "quantity": "", "price": ""}})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("on-change: %d %v", resp.StatusCode, got)
		}
		row, _ := got["row"].(map[string]any)
		return row
	}
	if row := onChange(); trimDec(row["price"].(string)) != "125" {
		t.Errorf("ustama bilan narx = %v, kutilgan 125", row)
	}
	// Narxlar registrida narx bor — u ishlatiladi.
	setPrice(t, ts.URL+"/api/v1", item, "149.90", "2026-01-01T00:00:00Z")
	if row := onChange(); trimDec(row["price"].(string)) != "149.9" {
		t.Errorf("Prices narxi = %v, kutilgan 149.9", row)
	}
	// Noma'lum maydon — 404.
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/on-change", map[string]any{"field": "warehouse"}); resp.StatusCode != http.StatusNotFound {
		t.Errorf("on_change yo'q maydon: 404 kutilgandi, %d", resp.StatusCode)
	}
}
