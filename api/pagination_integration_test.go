package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
)

// TestIntegration_CatalogList_Pagination — GET /catalogs/{name}?limit=&offset=
// (2026-09-14): sahifalar "id" (UUIDv7) tartibida, bir-biri bilan kesishmaydi,
// birgalikda sahifasiz ro'yxat bilan AYNAN bir xil, oxirgi sahifadan
// keyingi offset — bo'sh massiv (404 emas).
func TestIntegration_CatalogList_Pagination(t *testing.T) {
	ts, _ := testServer(t)
	runCatalogListPagination(t, ts)
}

func runCatalogListPagination(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1/catalogs/Items"

	var created []string
	for i := 0; i < 5; i++ {
		resp, body := doJSON(t, http.MethodPost, base, map[string]any{"title": fmt.Sprintf("Mahsulot-%d", i)})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create[%d]: status=%d body=%v", i, resp.StatusCode, body)
		}
		id, _ := body["id"].(string)
		created = append(created, id)
	}
	sort.Strings(created)

	resp, all := doJSONArray(t, http.MethodGet, base, nil)
	if resp.StatusCode != http.StatusOK || len(all) != 5 {
		t.Fatalf("sahifasiz ro'yxat: status=%d len=%d", resp.StatusCode, len(all))
	}
	for i, rec := range all {
		if rec["id"] != created[i] {
			t.Fatalf("sahifasiz ro'yxat id tartibida emas: [%d]=%v, kutilgan %s", i, rec["id"], created[i])
		}
	}

	var paged []string
	wantSizes := []int{2, 2, 1}
	for page, offset := 0, 0; page < len(wantSizes); page, offset = page+1, offset+2 {
		resp, items := doJSONArray(t, http.MethodGet, fmt.Sprintf("%s?limit=2&offset=%d", base, offset), nil)
		if resp.StatusCode != http.StatusOK || len(items) != wantSizes[page] {
			t.Fatalf("offset=%d: status=%d len=%d, kutilgan len=%d", offset, resp.StatusCode, len(items), wantSizes[page])
		}
		for _, rec := range items {
			id, _ := rec["id"].(string)
			paged = append(paged, id)
		}
	}
	if fmt.Sprint(paged) != fmt.Sprint(created) {
		t.Fatalf("sahifalar birlashmasi to'liq ro'yxatga teng emas:\n got=%v\nwant=%v", paged, created)
	}

	resp, beyond := doJSONArray(t, http.MethodGet, base+"?limit=2&offset=10", nil)
	if resp.StatusCode != http.StatusOK || len(beyond) != 0 {
		t.Fatalf("oxiridan keyingi offset: status=%d body=%v (200 + bo'sh massiv kutilgandi)", resp.StatusCode, beyond)
	}
}

// TestIntegration_RegisterAndLedgerFind_Pagination — registr/ledger
// ro'yxatlarida "period, id" tie-breaker'ini tekshiradi: ikkala hujjat BIR
// XIL period'da o'tkaziladi (3 ta registr harakati, 2 ta provodka — hammasi
// bir xil period), shuning uchun faqat "period" bo'yicha tartiblashda sahifa
// chegarasi beqaror bo'lardi. Sahifalar kesishmasligi va birlashmasi
// sahifasiz ro'yxat bilan AYNAN bir xil bo'lishi kerak.
func TestIntegration_RegisterAndLedgerFind_Pagination(t *testing.T) {
	ts, _ := testServer(t)
	runRegisterAndLedgerFindPagination(t, ts)
}

func runRegisterAndLedgerFindPagination(t *testing.T, ts *httptest.Server) {

	var items []string
	for i := 0; i < 2; i++ {
		_, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": fmt.Sprintf("T-%d", i)})
		id, _ := body["id"].(string)
		if id == "" {
			t.Fatalf("item yaratilmadi: %v", body)
		}
		items = append(items, id)
	}

	period := "2026-09-14T00:00:00Z"
	docs := []map[string]any{
		{
			"header":   map[string]any{"number": "P-1", "warehouse": "W", "amount": "10.00"},
			"sections": map[string]any{"rows": []map[string]any{{"item": items[0], "qty": "1.000"}, {"item": items[1], "qty": "2.000"}}},
		},
		{
			"header":   map[string]any{"number": "P-2", "warehouse": "W", "amount": "20.00"},
			"sections": map[string]any{"rows": []map[string]any{{"item": items[0], "qty": "3.000"}}},
		},
	}
	for i, d := range docs {
		resp, created := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", d)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("doc[%d] create: status=%d body=%v", i, resp.StatusCode, created)
		}
		docID, _ := created["id"].(string)
		resp, posted := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+docID+"/post", map[string]any{"period": period})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("doc[%d] post: status=%d body=%v", i, resp.StatusCode, posted)
		}
	}

	checkPages := func(base string, total, limit int) {
		t.Helper()
		resp, all := doJSONArray(t, http.MethodGet, base, nil)
		if resp.StatusCode != http.StatusOK || len(all) != total {
			t.Fatalf("%s sahifasiz: status=%d len=%d, kutilgan %d", base, resp.StatusCode, len(all), total)
		}
		var want, got []string
		for _, rec := range all {
			id, _ := rec["id"].(string)
			want = append(want, id)
		}
		for offset := 0; offset < total; offset += limit {
			_, page := doJSONArray(t, http.MethodGet, fmt.Sprintf("%s?limit=%d&offset=%d", base, limit, offset), nil)
			for _, rec := range page {
				id, _ := rec["id"].(string)
				got = append(got, id)
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s: sahifalar birlashmasi sahifasiz ro'yxatga teng emas:\n got=%v\nwant=%v", base, got, want)
		}
		seen := map[string]bool{}
		for _, id := range got {
			if seen[id] {
				t.Fatalf("%s: id sahifalarda takrorlandi: %s", base, id)
			}
			seen[id] = true
		}
	}
	checkPages(ts.URL+"/api/v1/registers/Stock", 3, 2)
	checkPages(ts.URL+"/api/v1/ledgers/JournalEntry", 2, 1)
}

func TestIntegration_CatalogList_NegativeOffset_400(t *testing.T) {
	ts, _ := testServer(t)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items?offset=-1", nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d body=%v", resp.StatusCode, body)
	}
}
