package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// `query:` manbali hisobot (2026-09-23) — demo sxemadagi SalesByCustomer:
// hujjat qatoridan sarlavhaga, undan xaridorga havola bo'yicha o'tish
// (yashirin JOIN), hisoblangan maydon va TOTALS. Ikkala backend'da bir xil.

func TestSQLite_QueryReport(t *testing.T) { runQueryReport(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_QueryReport(t *testing.T) {
	runQueryReport(t, testServerPostgresDemo(t, fixedNow))
}

func runQueryReport(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	resp, it := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items",
		map[string]any{"title": "A tovar", "unit": unit["id"], "price": "100.00"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, it)
	}
	item := it["id"].(string)
	alfa, beta := demoCounterparty(t, ts, "Alfa"), demoCounterparty(t, ts, "Beta")

	// sale — bitta sotuv hujjati (bir nechta qator bilan), o'tgan sana bilan
	// o'tkaziladi (operativ emas — qoldiq nazorati ishlamaydi, manfiy bo'lishi mumkin).
	sale := func(customer string, rows ...map[string]any) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
			"header": map[string]any{"customer": customer}, "sections": map[string]any{"rows": rows},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("Sale: %d %v", resp.StatusCode, body)
		}
		id := body["id"].(string)
		resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+id+"/post",
			map[string]any{"period": "2026-01-10T10:00:00Z"})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Sale post: %d %v", resp.StatusCode, body)
		}
	}
	row := func(qty, price string) map[string]any {
		return map[string]any{"item": item, "quantity": qty, "price": price}
	}
	sale(alfa, row("2.000", "100.00"), row("1.000", "50.00"))
	sale(beta, row("3.000", "10.00"))
	// O'tkazilmagan hujjat hisobotga KIRMAYDI (so'rovda posted = TRUE).
	resp, draft := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
		"header": map[string]any{"customer": beta}, "sections": map[string]any{"rows": []map[string]any{row("99.000", "99.00")}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("qoralama: %d %v", resp.StatusCode, draft)
	}

	// ---- /metadata: filtr — so'rov parametrlari ----
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	var found map[string]any
	for _, r := range meta["reports"].([]any) {
		if m := r.(map[string]any); m["name"] == "SalesByCustomer" {
			found = m
		}
	}
	if found == nil || found["query"] != true {
		t.Fatalf("metadata'da query hisoboti: %v", found)
	}
	fs := found["filters"].([]any)
	if len(fs) != 1 || fs[0].(map[string]any)["name"] != "From" || fs[0].(map[string]any)["type"] != "timestamp" {
		t.Errorf("filtr sifatida &From parametri kutilgandi: %v", fs)
	}

	// ---- Bajarish ----
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/SalesByCustomer?From=2020-01-01T00:00:00Z", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("SalesByCustomer: %d %v", resp.StatusCode, body)
	}
	rows := reportRows(t, body)
	if len(rows) != 2 {
		t.Fatalf("2 ta xaridor kutilgandi: %v", rows)
	}
	// Tartib — summa kamayishi bo'yicha: Alfa 2*100 + 1*50 = 250, Beta 3*10 = 30.
	first, second := rows[0]["cells"].(map[string]any), rows[1]["cells"].(map[string]any)
	if first["customer"] != "Alfa" || second["customer"] != "Beta" {
		t.Fatalf("tartib (summa DESC): %v", rows)
	}
	if got := fmt.Sprint(first["amount"]); got != "250.00000" {
		t.Errorf("Alfa summasi 250.00000 kutilgandi: %s", got)
	}
	if got := fmt.Sprint(second["amount"]); got != "30.00000" {
		t.Errorf("Beta summasi 30.00000 kutilgandi: %s", got)
	}
	if n := first["lines"].(float64); n != 2 {
		t.Errorf("Alfa 2 qator: %v", first["lines"])
	}
	if body["source_rows"].(float64) != 2 {
		t.Errorf("source_rows 2: %v", body["source_rows"])
	}
	if ch, _ := body["chart"].(map[string]any); ch == nil || ch["value"] != "amount" {
		t.Errorf("chart ta'rifi: %v", body["chart"])
	}
	// TOTALS daraxti (OVERALL): 250 + 30 = 280, qatorlar 3.
	root := body["query_totals"].(map[string]any)["root"].(map[string]any)
	tot := root["totals"].([]any)
	if root["level"] != "OVERALL" || fmt.Sprint(tot[0]) != "280.00000" || tot[1].(float64) != 3 {
		t.Errorf("jami: %v", root)
	}

	// ---- Parametr filtri: kelajakdagi sana — bo'sh natija ----
	_, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/SalesByCustomer?From=2099-01-01T00:00:00Z", nil)
	if len(reportRows(t, body)) != 0 {
		t.Errorf("kelajak sanasida bo'sh natija kutilgandi: %v", body["rows"])
	}

	// ---- &From berilmasa (2026-12-01): o'rnatilgan sana parametri — joriy oy boshi, xato emas ----
	if resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/SalesByCustomer", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("From'siz: 200 kutilgandi, %d %v", resp.StatusCode, body)
	}

	// ---- Xatolar: noma'lum / noto'g'ri parametr ----
	for _, c := range []struct{ qs, msg string }{
		{"?From=2020-01-01T00:00:00Z&item=x", `noma'lum parametr "item"`},
		{"?From=kecha", "parametri"},
	} {
		resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/SalesByCustomer"+c.qs, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%q: 400 kutilgandi, olingani %d %v", c.qs, resp.StatusCode, body)
		}
	}
}

// Ustun sarlavhalari (2026-09-24): `query:` hisobotida ustun `AS` nomi bilan
// keladi va maydon sinonimini meros olmaydi — `column_synonyms:` beradi.
func TestSQLite_QueryReport_ColumnSynonyms(t *testing.T) {
	ts := testServerSQLiteDemo(t, fixedNow)
	_, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/SalesByCustomer?From=2020-01-01T00:00:00Z", nil)
	cols, _ := body["columns"].([]any)
	if len(cols) != 3 {
		t.Fatalf("ustunlar: %v", body["columns"])
	}
	first := cols[0].(map[string]any)
	syn, _ := first["synonyms"].(map[string]any)
	if first["name"] != "customer" || syn == nil || syn["ru"] != "Покупатель" || syn["uz-Latn"] != "Xaridor" {
		t.Errorf("customer ustuni sarlavhasi: %v", first)
	}
	// /metadata'da ham (UI hisobot ro'yxatini shundan quradi).
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	for _, r := range meta["reports"].([]any) {
		if m := r.(map[string]any); m["name"] == "SalesByCustomer" && m["query"] != true {
			t.Errorf("query bayrog'i: %v", m)
		}
	}
}
