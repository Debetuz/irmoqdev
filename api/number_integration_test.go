package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Hujjat raqami (2026-09-17) — API orqali: yaratilgan hujjat raqamli bo'ladi,
// raqam ro'yxatda qaytadi va u bo'yicha filtrlash ishlaydi, /metadata esa
// "numbered" bayrog'ini beradi (UI shunga qarab ustun ko'rsatadi).
// Demo sxema ustida (Sale/Receipt'da `numbering:` e'lon qilingan).

func TestSQLite_DocumentNumbering(t *testing.T) {
	runDocumentNumbering(t, testServerSQLiteDemo(t, nil))
}

func TestIntegration_DocumentNumbering(t *testing.T) {
	runDocumentNumbering(t, testServerPostgresDemo(t, nil))
}

func runDocumentNumbering(t *testing.T, ts *httptest.Server) {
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

	year := time.Now().Year()
	create := func(doc string, header map[string]any) (string, string) {
		t.Helper()
		row := map[string]any{"item": itemID, "quantity": "1", "price": "5000.00"}
		if doc == "Sale" {
			row["price"] = "6000.00"
		}
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, map[string]any{
			"header": header, "sections": map[string]any{"rows": []map[string]any{row}},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, resp.StatusCode, body)
		}
		id := body["id"].(string)
		_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/"+doc+"/"+id, nil)
		hdr, _ := got["header"].(map[string]any)
		number, _ := hdr["number"].(string)
		return id, number
	}

	// Ketma-ket raqamlar, har hujjat turi uchun mustaqil hisoblagich.
	for i := 1; i <= 2; i++ {
		_, number := create("Sale", map[string]any{"customer": cp})
		if want := fmt.Sprintf("SAL-%04d-%06d", year, i); number != want {
			t.Errorf("Sale raqami = %q, %q kutilgandi", number, want)
		}
	}
	rcpID, rcpNumber := create("Receipt", map[string]any{"supplier": cp})
	if want := fmt.Sprintf("KIR-%04d-%06d", year, 1); rcpNumber != want {
		t.Errorf("Receipt raqami = %q, %q kutilgandi", rcpNumber, want)
	}

	// Ro'yxatda raqam bor va u bo'yicha filtrlash ishlaydi.
	resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Receipt?number="+rcpNumber, nil)
	if resp.StatusCode != http.StatusOK || len(rows) != 1 {
		t.Fatalf("raqam bo'yicha filtr: %d %v", resp.StatusCode, rows)
	}
	if rows[0]["id"] != rcpID || rows[0]["number"] != rcpNumber {
		t.Errorf("ro'yxat qatori: %v", rows[0])
	}
	resp, rows = doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Receipt?number=KIR-yo-q", nil)
	if resp.StatusCode != http.StatusOK || len(rows) != 0 {
		t.Errorf("mavjud bo'lmagan raqam: %d %v", resp.StatusCode, rows)
	}

	// /metadata — UI shu bayroqqa qarab "Raqam" ustunini ko'rsatadi.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	docs, _ := meta["documents"].([]any)
	seen := 0
	for _, d := range docs {
		m, _ := d.(map[string]any)
		if m["numbered"] != true {
			t.Errorf("%v: numbered=true kutilgandi", m["name"])
		}
		// Raqam sarlavha maydonlari ichida BO'LMASLIGI kerak (foydalanuvchi
		// kiritmaydi — engine to'ldiradi).
		hdr, _ := m["header"].([]any)
		for _, f := range hdr {
			fm, _ := f.(map[string]any)
			if fm["name"] == "number" {
				t.Errorf("%v: `number` sarlavha maydoni sifatida ko'rinmasligi kerak", m["name"])
			}
		}
		seen++
	}
	if seen != 5 {
		t.Errorf("demo sxemada 5 ta hujjat kutilgandi: %d", seen)
	}

	// Raqamni qo'lda berishga urinish — rad etiladi (noma'lum maydon).
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{
		"header": map[string]any{"supplier": cp, "number": "KIR-XXX"},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("qo'lda raqam: 400 kutilgandi, olingani %d %v", resp.StatusCode, body)
	}
	if msg, _ := body["error"].(string); !strings.Contains(msg, "number") {
		t.Errorf("xato matni: %v", body)
	}
}
