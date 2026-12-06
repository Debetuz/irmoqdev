package api

import (
	"net/http"
	"testing"
)

// Buferdan qo'yish (2026-12-06, 1C bilan ulanish 1-bosqichi): import-rows `partial` rejimida topilmagan havola
// butun so'rovni rad etmaydi - qator qaytadi (maydonsiz), xato qator va ustun bilan; son matni ("1 234,50", 1C
// nusxasidagi bo'linmas bo'sh joy bilan) aniq matnga aylanadi, float yo'q.
func TestSQLite_ImportRows_PartialPaste(t *testing.T) {
	ts := testServerSQLiteDemo(t, nil)
	create := func(url string, body map[string]any) string {
		resp, out := doJSON(t, http.MethodPost, url, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", url, resp.StatusCode, out)
		}
		return out["id"].(string)
	}
	unit := create(ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	item := create(ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit, "price": "10.00"})

	rows := []map[string]string{
		{"item": "daftar", "quantity": "1 234,500", "price": "12 345,67"},
		{"item": "Yo'q tovar", "quantity": "2", "price": "1"},
	}
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/import-rows", map[string]any{"section": "rows", "rows": rows, "partial": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("partial: %d %v", resp.StatusCode, body)
	}
	out, _ := body["rows"].([]any)
	if len(out) != 2 {
		t.Fatalf("qatorlar: %v", out)
	}
	r0 := out[0].(map[string]any)
	if r0["item"] != item || r0["quantity"] != "1234.500" || r0["price"] != "12345.67" {
		t.Errorf("1-qator: %v", r0)
	}
	r1 := out[1].(map[string]any)
	if _, has := r1["item"]; has || r1["quantity"] != "2" {
		t.Errorf("2-qator (topilmagan tovar maydonsiz, qolgani bor): %v", r1)
	}
	errs, _ := body["errors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("xatolar: %v", errs)
	}
	if e := errs[0].(map[string]any); e["row"] != float64(2) || e["field"] != "item" || e["code"] != "not_found" {
		t.Errorf("xato: %v", e)
	}
	// Bir xil nomli ikkinchi tovar - "noaniq" (UI tanlashni so'raydi, "topilmadi" emas).
	create(ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit, "price": "11.00"})
	_, body2 := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/import-rows", map[string]any{"section": "rows", "rows": rows[:1], "partial": true})
	if errs, _ := body2["errors"].([]any); len(errs) != 1 || errs[0].(map[string]any)["code"] != "ambiguous" {
		t.Errorf("noaniq: %v", body2)
	}

	// partial'siz - avvalgidek: xato bo'lsa hech qator qaytmaydi (Excel import).
	resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/import-rows", map[string]any{"section": "rows", "rows": rows})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("partial'siz: %d %v", resp.StatusCode, body)
	}
}
