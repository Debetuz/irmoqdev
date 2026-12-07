package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Forma buyruqlari va on_change'da tabel qismlari (2026-12-07, P2) — demo sxema (Sale.form_commands.fill_by_stock).

func TestSQLite_FormCommand(t *testing.T) { runFormCommand(t, testServerSQLiteDemo(t, fixedNow)) }
func TestIntegration_FormCommand(t *testing.T) {
	runFormCommand(t, testServerPostgresDemo(t, fixedNow))
}

func runFormCommand(t *testing.T, ts *httptest.Server) {
	resp, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unit: %d %v", resp.StatusCode, unit)
	}
	item := func(title string) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": title, "unit": unit["id"], "price": "100.00"})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("item: %d %v", resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	a, b, c := item("A"), item("B"), item("C")
	cp := demoCounterparty(t, ts, "Ta'minotçi")
	resp, rc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{
		"header": map[string]any{"supplier": cp},
		"sections": map[string]any{"rows": []map[string]any{
			{"item": a, "quantity": "3", "price": "10.00"},
			{"item": b, "quantity": "1.5", "price": "10.00"},
		}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("receipt: %d %v", resp.StatusCode, rc)
	}
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/"+rc["id"].(string)+"/post", map[string]any{"period": "2026-09-01T09:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("post: %d %v", resp.StatusCode, body)
	}

	// /metadata buyruqni beradi.
	resp, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metadata: %d", resp.StatusCode)
	}
	found := false
	for _, d := range meta["documents"].([]any) {
		dm := d.(map[string]any)
		if dm["name"] == "Sale" {
			for _, fc := range dm["form_commands"].([]any) {
				found = found || fc.(map[string]any)["name"] == "fill_by_stock"
			}
		}
	}
	if !found {
		t.Fatalf("/metadata: Sale.form_commands'da fill_by_stock yo'q")
	}

	// Buyruq: formadagi eski qator almashtiriladi, qoldiqli tovarlar qo'yiladi, C (qoldiqsiz) yo'q.
	resp, res := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/command", map[string]any{
		"command":  "fill_by_stock",
		"header":   map[string]any{"customer": cp},
		"sections": map[string]any{"rows": []map[string]any{{"item": c, "quantity": "1", "price": "5"}}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("command: %d %v", resp.StatusCode, res)
	}
	sec, _ := res["sections"].(map[string]any)["rows"].(map[string]any)
	if sec == nil || sec["replace"] != true {
		t.Fatalf("rows almashtirilishi kerak edi: %v", res)
	}
	rows := sec["rows"].([]any)
	got := map[string]string{}
	for _, r := range rows {
		rm := r.(map[string]any)
		got[rm["item"].(string)] = trimDec(rm["quantity"].(string))
	}
	if len(got) != 2 || got[a] != "3" || got[b] != "1.5" {
		t.Fatalf("qatorlar = %v, kutilgan A=3, B=1.5", got)
	}

	// Noma'lum buyruq - 404; noma'lum tabel qismi - 400; bazaga hech narsa yozilmagan.
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/command", map[string]any{"command": "nope"}); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum buyruq: 404 kutilgandi, %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/command", map[string]any{
		"command": "fill_by_stock", "sections": map[string]any{"lines": []map[string]any{}}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum tabel qismi: 400 kutilgandi, %d", resp.StatusCode)
	}
	resp, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale", nil)
	if resp.StatusCode != http.StatusOK || len(list) != 0 {
		t.Errorf("buyruq bazaga yozmasligi kerak: %d %v", resp.StatusCode, list)
	}
}

// Подбор (2026-12-07, pick:): /metadata ta'rifi va qoldiq tovar kesimida (dimensions).
func TestSQLite_Pick(t *testing.T) {
	ts := testServerSQLiteDemo(t, fixedNow)
	resp, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metadata: %d", resp.StatusCode)
	}
	var pick map[string]any
	for _, d := range meta["documents"].([]any) {
		if dm := d.(map[string]any); dm["name"] == "Sale" {
			pick = dm["pick"].([]any)[0].(map[string]any)
		}
	}
	bal, _ := pick["balance"].(map[string]any)
	if pick["catalog"] != "Items" || pick["price_from"] != "price" || bal["register"] != "Stock" || bal["dimension"] != "item" || bal["resource"] != "quantity" {
		t.Fatalf("pick = %v", pick)
	}
	if resp, b := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/balances?dimensions=item&hide_zero=true", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("dimensions: %d %v", resp.StatusCode, b)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/balances?dimensions=nope", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum o'lchov: 400 kutilgandi, %d", resp.StatusCode)
	}
}
