package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Ishlov hujjat yaratadi (2026-12-07): demo OpeningStock - ta'minotchi, tovar va kirim (o'tkaziladi) bitta
// tranzaksiyada, ixtiyoriy sotuv; qoldiq yetmasa sotuv qoralama bo'lib qoladi va javobda sababi bilan.

func TestSQLite_ProcessorDocuments(t *testing.T) {
	runProcessorDocuments(t, testServerSQLiteDemo(t, nil))
	runProcessorDocumentsRollback(t, testServerSQLiteDemoWith(t, nil, brokenOpeningStock))
}

func TestIntegration_ProcessorDocuments(t *testing.T) {
	runProcessorDocuments(t, testServerPostgresDemo(t, nil))
	runProcessorDocumentsRollback(t, testServerPostgresDemoWith(t, nil, brokenOpeningStock))
}

// brokenOpeningStock - skript element yaratadi, so'ng mavjud bo'lmagan kontragentga havola qiluvchi kirim:
// hujjat yozuvi (FK) yiqiladi - butun tranzaksiya bekor, element ham yozilmasligi kerak.
func brokenOpeningStock(s *Server) {
	p, _ := s.reg().Processor("OpeningStock")
	p.TengoScript = `item := catalogs.Items.add({title: params.item, unit: params.unit, price: decimal(params.price)})
documents.Receipt.add({header: {supplier: "00000000-0000-7000-8000-000000000000"},
    sections: {rows: [{item: item, quantity: decimal(params.quantity), price: decimal(params.price)}]}, post: true})`
}

func runProcessorDocumentsRollback(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/processors/OpeningStock/run", map[string]any{"params": map[string]any{
		"unit": unit["id"], "supplier": "X", "item": "Qalam", "quantity": "1", "price": "1.00", "sell": "0"}})
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("yo'q kontragentli kirim rad etilishi kerak: %v", out)
	}
	if _, items := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items", nil); len(items) != 0 {
		t.Errorf("hujjat yozilmasa element ham yozilmasligi kerak: %v", items)
	}
	if _, docs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Receipt", nil); len(docs) != 0 {
		t.Errorf("kirim yozilmasligi kerak: %v", docs)
	}
}

func runProcessorDocuments(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	url := ts.URL + "/api/v1/processors/OpeningStock/run"
	params := func(item, qty, sell string) map[string]any {
		return map[string]any{"params": map[string]any{"unit": unit["id"], "supplier": "Taminotchi " + item, "item": item, "quantity": qty, "price": "10.00", "sell": sell}}
	}

	// 1) Kirim o'tkaziladi, sotuv (2 < 5) ham.
	resp, out := doJSON(t, http.MethodPost, url, params("Daftar", "5", "2"))
	if resp.StatusCode != http.StatusOK || out["posted"] != float64(2) || out["not_posted"] != float64(0) {
		t.Fatalf("run: %d %v", resp.StatusCode, out)
	}
	items, _ := out["items"].([]any)
	var receiptID, itemID string
	docs := 0
	for _, x := range items {
		m := x.(map[string]any)
		if m["catalog"] == "Items" {
			itemID, _ = m["id"].(string)
		}
		if m["document"] != nil {
			docs++
			if m["posted"] != true {
				t.Errorf("hujjat o'tkazilmagan: %v", m)
			}
			if m["document"] == "Receipt" {
				receiptID, _ = m["id"].(string)
			}
		}
	}
	if docs != 2 || receiptID == "" || itemID == "" {
		t.Fatalf("items: %v", items)
	}
	// Skript qaytargan id (log) bazadagi hujjat id'si bilan bir xil.
	if log, _ := out["log"].([]any); len(log) != 1 || log[0] != "kirim: "+receiptID {
		t.Errorf("log: %v (kirim %s)", out["log"], receiptID)
	}
	_, rec := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Receipt/"+receiptID, nil)
	if h, _ := rec["header"].(map[string]any); h == nil || h["posted"] != true || h["number"] == nil {
		t.Errorf("kirim: %v", rec)
	}
	_, bal := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/balances?item="+itemID, nil)
	if len(bal) != 1 {
		t.Errorf("qoldiq: %v", bal)
	} else if res, _ := bal[0]["resources"].(map[string]any); res == nil || !decEq(res["quantity"], "3") {
		t.Errorf("qoldiq 5-2=3 bo'lishi kerak: %v", bal)
	}

	// 2) Sotuv qoldiqdan ko'p: elementlar va ikkala hujjat yoziladi, kirim o'tadi, sotuv qoralama.
	resp, out = doJSON(t, http.MethodPost, url, params("Ruchka", "1", "4"))
	if resp.StatusCode != http.StatusOK || out["posted"] != float64(1) || out["not_posted"] != float64(1) {
		t.Fatalf("run 2: %d %v", resp.StatusCode, out)
	}
	var saleID string
	for _, x := range out["items"].([]any) {
		m := x.(map[string]any)
		if m["document"] == "Sale" {
			saleID, _ = m["id"].(string)
			if e, _ := m["post_error"].(string); m["posted"] != false || e == "" {
				t.Errorf("sotuv: %v", m)
			}
		}
	}
	_, sale := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/"+saleID, nil)
	if h, _ := sale["header"].(map[string]any); h == nil || h["posted"] != false {
		t.Errorf("sotuv qoralama bo'lishi kerak: %v", sale)
	}
}
