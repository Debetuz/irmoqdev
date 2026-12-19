package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 2026-12-19: bekor qiliş şarti bir xil vaqtdagi (bir daqiqada yozilgan) boşqa hujjatni ham "keyingi" deb körişi
// kerak - avval `period >` uni körmas, kirim bekor qilinib qoldiq manfiy bölardi. Registr (Stock) va buxgalteriya
// registri (Journal, 6010 ta'minotçi subkontosi) uçun alohida, demo sxema ustida, ikkala bazada.
func TestSQLite_UnpostBlockedBySamePeriodDocument(t *testing.T) {
	runUnpostBlockedBySamePeriod(t, testServerSQLiteDemo(t, nil))
}

func TestIntegration_UnpostBlockedBySamePeriodDocument(t *testing.T) {
	runUnpostBlockedBySamePeriod(t, testServerPostgresDemo(t, nil))
}

func runUnpostBlockedBySamePeriod(t *testing.T, ts *httptest.Server) {
	api := ts.URL + "/api/v1/"
	resp, unit := doJSON(t, http.MethodPost, api+"catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unit: %d %v", resp.StatusCode, unit)
	}
	item := func(title string) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"catalogs/Items", map[string]any{"title": title, "unit": unit["id"], "price": "100.00"})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("item: %d %v", resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	supplier := demoCounterparty(t, ts, "Ta'minotçi")
	supplier2 := demoCounterparty(t, ts, "Ikkinçi ta'minotçi")
	period := time.Date(2026, 3, 10, 9, 30, 0, 0, time.UTC).Format(time.RFC3339)
	receipt := func(itemID, sup string) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"documents/Receipt", map[string]any{
			"header":   map[string]any{"supplier": sup},
			"sections": map[string]any{"rows": []map[string]any{{"item": itemID, "quantity": "10.000", "price": "100.00"}}},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("receipt: %d %v", resp.StatusCode, b)
		}
		id := b["id"].(string)
		resp, b = doJSON(t, http.MethodPost, api+"documents/Receipt/"+id+"/post", map[string]any{"period": period})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("receipt post: %d %v", resp.StatusCode, b)
		}
		return id
	}
	unpost := func(id string) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"documents/Receipt/"+id+"/unpost", nil)
		return resp.StatusCode, b
	}

	// Registr: bir xil tovar, bir xil vaqt.
	pen := item("Ruçka")
	r1 := receipt(pen, supplier)
	r2 := receipt(pen, supplier)
	if code, b := unpost(r1); code != http.StatusConflict || !strings.Contains(b["error"].(string), r2) {
		t.Fatalf("registr: bir xil vaqtdagi keyingi hujjat bekor qilişni töxtatmadi: %d %v", code, b)
	}

	// Buxgalteriya registri: tovarlar har xil (Stock kalitlari kesişmaydi), ta'minotçi (6010 subkontosi) bir xil.
	a := item("Daftar")
	b := item("Qalam")
	l1 := receipt(a, supplier2)
	l2 := receipt(b, supplier2)
	if code, body := unpost(l1); code != http.StatusConflict || !strings.Contains(body["error"].(string), l2) {
		t.Fatalf("buxgalteriya: bir xil vaqtdagi keyingi provodka bekor qilişni töxtatmadi: %d %v", code, body)
	}

	// Bir xil vaqtdagi ikki hujjat bir-birini töşmaydi: keyinroq ötkazilgani (r2, l2) birinçi bekor qilinadi,
	// keyin oldingisi ham.
	for _, id := range []string{r2, r1, l2, l1} {
		if code, body := unpost(id); code != http.StatusNoContent {
			t.Fatalf("tartib bilan bekor qiliş %s: %d %v", id, code, body)
		}
	}
}
