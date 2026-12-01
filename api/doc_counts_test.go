package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// B38 (2026-12-01): GET /documents/{name}/counts - ro'yxat sanagichlari.

func TestSQLite_DocCounts(t *testing.T)      { runDocCounts(t, testServerSQLiteSavdo(t)) }
func TestIntegration_DocCounts(t *testing.T) { runDocCounts(t, testServerPostgresSavdo(t)) }

func runDocCounts(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)
	a := e.doc("Purchase", "1", "10.00")
	b := e.doc("Purchase", "2", "10.00")
	c := e.doc("Purchase", "3", "10.00")
	_ = b
	e.mustPost("Purchase", a, "2026-01-05T09:00:00Z")
	if resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase/"+c+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		t.Fatalf("deletion-mark: %d %v", resp.StatusCode, got)
	}

	counts := func(qs string) map[string]float64 {
		t.Helper()
		resp, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Purchase/counts"+qs, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("counts%s: %d %v", qs, resp.StatusCode, got)
		}
		out := map[string]float64{}
		for k, v := range got {
			out[k] = v.(float64)
		}
		return out
	}
	want := func(qs string, total, posted, draft, deleted float64) {
		t.Helper()
		got := counts(qs)
		if got["total"] != total || got["posted"] != posted || got["draft"] != draft || got["deleted"] != deleted {
			t.Errorf("counts%s = %v, kutilgan total=%v posted=%v draft=%v deleted=%v", qs, got, total, posted, draft, deleted)
		}
	}
	want("", 2, 1, 1, 1)
	// posted, sahifalash va tartib parametrlari e'tiborga olinmaydi.
	want("?posted=true&limit=1&offset=5&order=desc&include_deleted=true", 2, 1, 1, 1)
	// q (hujjat raqami bo'yicha qidiruv) sanagichlarni toraytiradi: 2-hujjat (qoralama).
	want("?q=000002", 1, 0, 1, 0)
	want("?q=000001", 1, 1, 0, 0)
	want("?q=000003", 0, 0, 0, 1)
	want("?q=yoq-bunaqa", 0, 0, 0, 0)
	// havola filtri ro'yxat bilan bir xil ishlaydi.
	want("?supplier="+e.partner, 2, 1, 1, 1)
	// only_deleted - ro'yxatda faqat o'chirishga belgilanganlar ("Belgilangan" kartochkasi).
	for _, qs := range []string{"only_deleted=true", "only_deleted=true&include_deleted=true"} {
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Purchase?"+qs, nil)
		if resp.StatusCode != http.StatusOK || len(rows) != 1 || rows[0]["id"] != c {
			t.Errorf("%s: %d %v", qs, resp.StatusCode, rows)
		}
	}
	// noto'g'ri filtr - ro'yxatdagi kabi 400.
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Purchase/counts?supplier__from=x", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri filtr: %d", resp.StatusCode)
	}
	// noma'lum hujjat.
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/NoSuchDoc/counts", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum hujjat: %d", resp.StatusCode)
	}
}
