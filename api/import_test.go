package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
)

// Excel/CSV import (2026-12-01, Savdo P4).

func TestSQLite_Import(t *testing.T)      { runImport(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Import(t *testing.T) { runImport(t, testServerPostgresSavdo(t)) }

func importParse(t *testing.T, ts *httptest.Server, body []byte) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(ts.URL+"/api/v1/import/parse", "application/octet-stream", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func runImport(t *testing.T, ts *httptest.Server) {
	// 1) Fayl tahlili: xlsx va CSV.
	var buf bytes.Buffer
	if err := xlsx.Write(&buf, "T", []string{"Nomi", "SKU", "Birlik"}, [][]xlsx.Cell{
		{{Text: "Daftar"}, {Text: "D-1"}, {Text: "dona"}},
		{{Text: "Ruchka"}, {Text: "R-1"}, {Text: "DONA"}},
	}); err != nil {
		t.Fatal(err)
	}
	code, parsed := importParse(t, ts, buf.Bytes())
	if code != http.StatusOK || len(parsed["rows"].([]any)) != 3 {
		t.Fatalf("parse xlsx: %d %v", code, parsed)
	}
	if code, parsed = importParse(t, ts, []byte("a;b\n1;2\n")); code != http.StatusOK || len(parsed["rows"].([]any)) != 2 {
		t.Fatalf("parse csv: %d %v", code, parsed)
	}

	// 2) Ma'lumotnoma: o'lchov birligi nom bo'yicha topiladi (katta-kichik harfga sezgir emas).
	resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatal("unit")
	}
	rows := []map[string]string{
		{"title": "Daftar", "sku": "D-1", "unit": "dona"},
		{"title": "Ruchka", "sku": "R-1", "unit": "DONA"},
	}
	resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items/import", map[string]any{"rows": rows, "dry_run": true})
	if resp.StatusCode != http.StatusOK || b["created"] != float64(2) {
		t.Fatalf("dry run: %d %v", resp.StatusCode, b)
	}
	if _, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items", nil); len(list) != 0 {
		t.Fatalf("dry run yozdi: %v", list)
	}
	// Xato qatori bo'lsa — hech narsa yozilmaydi.
	bad := append(rows, map[string]string{"title": "X", "sku": "X-1", "unit": "kg"})
	resp, b = doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items/import", map[string]any{"rows": bad})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("xatoli import: %d %v", resp.StatusCode, b)
	}
	if errs, _ := b["errors"].([]any); len(errs) != 1 || errs[0].(map[string]any)["row"] != float64(3) || errs[0].(map[string]any)["field"] != "unit" {
		t.Errorf("errors = %v", b["errors"])
	}
	if _, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items", nil); len(list) != 0 {
		t.Fatalf("xatoli import yozdi: %v", list)
	}
	resp, b = doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items/import", map[string]any{"rows": rows, "key": "sku"})
	if resp.StatusCode != http.StatusOK || b["created"] != float64(2) {
		t.Fatalf("import: %d %v", resp.StatusCode, b)
	}
	// Qayta import key bilan — mavjudlari o'tkazib yuboriladi.
	more := append(rows, map[string]string{"title": "Qalam", "sku": "Q-1", "unit": "dona"})
	resp, b = doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items/import", map[string]any{"rows": more, "key": "sku"})
	if resp.StatusCode != http.StatusOK || b["created"] != float64(1) || b["skipped"] != float64(2) {
		t.Fatalf("qayta import: %d %v", resp.StatusCode, b)
	}

	// 3) Hujjat qatorlari: tovar SKU bo'yicha, son "1 234,50" ko'rinishida.
	resp, b = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase/import-rows", map[string]any{
		"section": "rows",
		"rows":    []map[string]string{{"item": "d-1", "quantity": "1 234,5", "price": "10", "amount": "12345.00"}, {"item": "Ruchka", "quantity": "2", "price": "0,5"}},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import-rows: %d %v", resp.StatusCode, b)
	}
	got := b["rows"].([]any)
	r0 := got[0].(map[string]any)
	if r0["quantity"] != "1234.5" || r0["item"] == nil || got[1].(map[string]any)["price"] != "0.5" {
		t.Errorf("rows = %v", got)
	}
	resp, b = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase/import-rows", map[string]any{
		"section": "rows", "rows": []map[string]string{{"item": "yo'q", "quantity": "abc"}},
	})
	if resp.StatusCode != http.StatusBadRequest || len(b["errors"].([]any)) != 2 {
		t.Errorf("xato qatorlar: %d %v", resp.StatusCode, b)
	}

	// 4) Ma'lumot registri (valyuta kurslari): sana DD.MM.YYYY, kurs vergul bilan.
	for _, code := range []string{"USD", "EUR", "RUB"} {
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Currencies", map[string]any{"code": code, "title": code}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("valyuta: %d %v", resp.StatusCode, b)
		}
	}
	rates := []map[string]string{
		{"currency": "USD", "period": "01.02.2026", "rate": "1 500,00"},
		{"currency": "EUR", "period": "2026-02-01", "rate": "250"},
	}
	resp, b = doJSON(t, http.MethodPost, ts.URL+"/api/v1/info-registers/ExchangeRates/import", map[string]any{"rows": rates})
	if resp.StatusCode != http.StatusOK || b["created"] != float64(2) {
		t.Fatalf("ExchangeRates import: %d %v", resp.StatusCode, b)
	}
	_, pl := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/info-registers/ExchangeRates", nil)
	if len(pl) != 2 {
		t.Fatalf("ExchangeRates = %v", pl)
	}
	// Takroriy (bir xil valyuta va sana) — butun import rad etiladi, hech narsa qo'shilmaydi.
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/info-registers/ExchangeRates/import", map[string]any{"rows": []map[string]string{
		{"currency": "RUB", "period": "2026-03-01", "rate": "10"}, {"currency": "USD", "period": "01.02.2026", "rate": "1"},
	}})
	if resp.StatusCode < 400 {
		t.Errorf("takroriy kurs qabul qilindi: %d", resp.StatusCode)
	}
	if _, pl = doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/info-registers/ExchangeRates", nil); len(pl) != 2 {
		t.Errorf("xatoli import yozdi: %v", pl)
	}
}
