package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// GET /api/v1/documents/{name} — hujjatlar ro'yxati (2026-09-14, veb-interfeys
// uchun): ikkala backend ustida.

func TestAPI_DocumentList(t *testing.T) {
	ts, _ := testServer(t)
	runDocumentList(t, ts)
}

func TestSQLite_DocumentList(t *testing.T) { runDocumentList(t, testServerSQLite(t)) }

func runDocumentList(t *testing.T, ts *httptest.Server) {
	_, itemResp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Stol"})
	itemID, _ := itemResp["id"].(string)
	if itemID == "" {
		t.Fatalf("item yaratilmadi: %v", itemResp)
	}

	var ids []string
	for _, num := range []string{"L-1", "L-2"} {
		resp, created := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{
			"header":   map[string]any{"number": num, "warehouse": "Markaziy", "amount": "10.00"},
			"sections": map[string]any{"rows": []map[string]any{{"item": itemID, "qty": "1.000"}}},
		})
		id, _ := created["id"].(string)
		if resp.StatusCode != http.StatusCreated || id == "" {
			t.Fatalf("create %s: status=%d body=%v", num, resp.StatusCode, created)
		}
		ids = append(ids, id)
	}

	// Veb-interfeys kabi: faqat period, prefetch'siz.
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+ids[0]+"/post", map[string]any{"period": "2026-09-14T10:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("post: status=%d body=%v", resp.StatusCode, body)
	}

	resp, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale", nil)
	if resp.StatusCode != http.StatusOK || len(list) != 2 {
		t.Fatalf("list: status=%d body=%v", resp.StatusCode, list)
	}
	if list[0]["id"] != ids[0] || list[0]["number"] != "L-1" || list[0]["posted"] != true ||
		list[1]["id"] != ids[1] || list[1]["posted"] != false {
		t.Fatalf("list tartibi (yaratilish bo'yicha) yoki posted noto'g'ri: %v", list)
	}
	if list[0]["amount"] != "10.00" {
		t.Fatalf("decimal matn sifatida kelishi kerak: %#v", list[0]["amount"])
	}
	if _, ok := list[0]["sections"]; ok {
		t.Fatalf("ro'yxatda tabel qismlari bo'lmasligi kerak: %v", list[0])
	}

	for query, want := range map[string]string{
		"?posted=true":      ids[0],
		"?posted=false":     ids[1],
		"?number=L-2":       ids[1],
		"?limit=1&offset=1": ids[1],
	} {
		resp, got := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale"+query, nil)
		if resp.StatusCode != http.StatusOK || len(got) != 1 || got[0]["id"] != want {
			t.Fatalf("GET %s: status=%d body=%v, kutilgan faqat %s", query, resp.StatusCode, got, want)
		}
	}

	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale?qty=1", nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("tabel qismi maydoni bo'yicha filtr: status=%d, kutilgan 400", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Yoq", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("noma'lum hujjat: status=%d, kutilgan 404", resp.StatusCode)
	}
}
