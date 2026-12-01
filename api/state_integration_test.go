package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Hujjat holati ziddiyatlari va skriptning business rad etishi — HTTP status
// semantikasi (2026-09-14). Ikkala backend ustida ham (Postgres —
// TestIntegration_*, SQLite — TestSQLite_*).

func createTestItem(t *testing.T, ts *httptest.Server, title string) string {
	t.Helper()
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": title})
	id, _ := body["id"].(string)
	if resp.StatusCode != http.StatusCreated || id == "" {
		t.Fatalf("item yaratilmadi: %d %v", resp.StatusCode, body)
	}
	return id
}

func createTestSale(t *testing.T, ts *httptest.Server, number, itemID string) string {
	t.Helper()
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
		"header":   map[string]any{"number": number, "warehouse": "W", "amount": "10.00"},
		"sections": map[string]any{"rows": []map[string]any{{"item": itemID, "qty": "1.000"}}},
	})
	id, _ := body["id"].(string)
	if resp.StatusCode != http.StatusCreated || id == "" {
		t.Fatalf("hujjat yaratilmadi: %d %v", resp.StatusCode, body)
	}
	return id
}

func postTestSale(t *testing.T, ts *httptest.Server, docID, period string) (*http.Response, map[string]any) {
	t.Helper()
	return doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+docID+"/post", map[string]any{"period": period})
}

func countRows(t *testing.T, ts *httptest.Server, path, recorderID string) int {
	t.Helper()
	resp, rows := doJSONArray(t, http.MethodGet, fmt.Sprintf("%s%s?recorder_id=%s", ts.URL, path, recorderID), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", path, resp.StatusCode)
	}
	return len(rows)
}

// runDocumentPostTwice — o'tkazilgan hujjatni qayta Post qilish harakatlarni
// IKKILANTIRMASLIGI kerak (ma'lumotlar yaxlitligi): 409, harakat va provodka
// soni o'zgarmaydi.
func runDocumentPostTwice(t *testing.T, ts *httptest.Server) {
	itemID := createTestItem(t, ts, "Kitob")
	docID := createTestSale(t, ts, "P-2X", itemID)

	if resp, body := postTestSale(t, ts, docID, "2026-09-14T00:00:00Z"); resp.StatusCode != http.StatusOK {
		t.Fatalf("birinchi Post: %d %v", resp.StatusCode, body)
	}
	resp, body := postTestSale(t, ts, docID, "2026-09-14T00:00:00Z")
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("qayta Post uchun 409 kutilgandi, olingan %d %v", resp.StatusCode, body)
	}
	if n := countRows(t, ts, "/api/v1/registers/Stock", docID); n != 1 {
		t.Errorf("qayta Post'dan keyin registr harakatlari soni = %d, kutilgan 1 (ikkilanmasligi kerak)", n)
	}
	if n := countRows(t, ts, "/api/v1/ledgers/JournalEntry", docID); n != 1 {
		t.Errorf("qayta Post'dan keyin provodkalar soni = %d, kutilgan 1", n)
	}
}

// runScriptReject422 — skriptning ataylab `reject(...)`i 422 (business
// qoida), skript/validatsiya xatosi esa hamon 400; hujjat o'tkazilmagan
// holatda qoladi, harakat yozilmaydi.
func runScriptReject422(t *testing.T, ts *httptest.Server) {
	itemID := createTestItem(t, ts, "Stol")
	docID := createTestSale(t, ts, "REJECT", itemID)

	resp, body := postTestSale(t, ts, docID, "2026-09-14T00:00:00Z")
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("reject() uchun 422 kutilgandi, olingan %d %v", resp.StatusCode, body)
	}
	if msg, _ := body["error"].(string); !strings.Contains(msg, "ataylab rad etdi") {
		t.Errorf("xato matnida skript xabari bo'lishi kerak: %v", body)
	}
	if n := countRows(t, ts, "/api/v1/registers/Stock", docID); n != 0 {
		t.Errorf("rad etilgan Post harakat yozmasligi kerak: %d", n)
	}
	_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/"+docID, nil)
	if h, _ := got["header"].(map[string]any); h["posted"] != false {
		t.Errorf("rad etilgan hujjat posted=false qolishi kerak: %v", h)
	}
}

func runUnpostNotPosted409(t *testing.T, ts *httptest.Server) {
	itemID := createTestItem(t, ts, "Lampa")
	docID := createTestSale(t, ts, "U-0", itemID)
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+docID+"/unpost", nil)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("o'tkazilmagan hujjatni Unpost uchun 409 kutilgandi, olingan %d %v", resp.StatusCode, body)
	}
}

// runUnpostBlockedByLaterDocument409 — keyingi davrda xuddi shu kalitga
// yozgan hujjat bor ekan, oldingisini Unpost qilib bo'lmaydi (409, xabarda
// bloklovchi hujjat id'si); tartib bilan (avval keyingisi) — ruxsat.
func runUnpostBlockedByLaterDocument409(t *testing.T, ts *httptest.Server) {
	itemID := createTestItem(t, ts, "Printer")
	earlier := createTestSale(t, ts, "B-1", itemID)
	later := createTestSale(t, ts, "B-2", itemID)
	if resp, body := postTestSale(t, ts, earlier, "2026-09-01T00:00:00Z"); resp.StatusCode != http.StatusOK {
		t.Fatalf("Post (earlier): %d %v", resp.StatusCode, body)
	}
	if resp, body := postTestSale(t, ts, later, "2026-09-02T00:00:00Z"); resp.StatusCode != http.StatusOK {
		t.Fatalf("Post (later): %d %v", resp.StatusCode, body)
	}

	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+earlier+"/unpost", nil)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("keyingi hujjat bloklagan Unpost uchun 409 kutilgandi, olingan %d %v", resp.StatusCode, body)
	}
	if msg, _ := body["error"].(string); !strings.Contains(msg, later) {
		t.Errorf("xato matnida bloklovchi hujjat id'si (%s) bo'lishi kerak: %v", later, body)
	}

	for _, id := range []string{later, earlier} {
		if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+id+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
			t.Errorf("tartib bilan Unpost (%s): %d %v", id, resp.StatusCode, body)
		}
	}
}

func TestIntegration_DocumentPostTwice_409(t *testing.T) {
	ts, _ := testServer(t)
	runDocumentPostTwice(t, ts)
}

func TestIntegration_ScriptReject_422(t *testing.T) {
	ts, _ := testServer(t)
	runScriptReject422(t, ts)
}

func TestIntegration_UnpostNotPosted_409(t *testing.T) {
	ts, _ := testServer(t)
	runUnpostNotPosted409(t, ts)
}

func TestIntegration_UnpostBlockedByLaterDocument_409(t *testing.T) {
	ts, _ := testServer(t)
	runUnpostBlockedByLaterDocument409(t, ts)
}

func TestSQLite_DocumentPostTwice_409(t *testing.T) { runDocumentPostTwice(t, testServerSQLite(t)) }

func TestSQLite_ScriptReject_422(t *testing.T) { runScriptReject422(t, testServerSQLite(t)) }

func TestSQLite_UnpostNotPosted_409(t *testing.T) { runUnpostNotPosted409(t, testServerSQLite(t)) }

func TestSQLite_UnpostBlockedByLaterDocument_409(t *testing.T) {
	runUnpostBlockedByLaterDocument409(t, testServerSQLite(t))
}
