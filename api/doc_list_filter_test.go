package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// Hujjatlar ro'yxati filtri (2026-12-01): posted, created_at oralig'i, havola maydoni.

func TestSQLite_DocListFilter(t *testing.T)      { runDocListFilter(t, testServerSQLiteSavdo(t)) }
func TestIntegration_DocListFilter(t *testing.T) { runDocListFilter(t, testServerPostgresSavdo(t)) }

func runDocListFilter(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)
	p1 := e.doc("Purchase", "1", "10.00")
	e.mustPost("Purchase", p1, "2026-01-05T09:00:00Z")
	e.doc("Purchase", "2", "10.00")
	count := func(qs string) int {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/documents/Purchase?"+qs, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", qs, resp.StatusCode, rows)
		}
		return len(rows)
	}
	if n := count("posted=true"); n != 1 {
		t.Errorf("posted=true: %d", n)
	}
	if n := count("posted=false"); n != 1 {
		t.Errorf("posted=false: %d", n)
	}
	hour := url.QueryEscape(time.Now().Add(-time.Hour).UTC().Format(time.RFC3339))
	later := url.QueryEscape(time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	if n := count("created_at__from=" + hour + "&created_at__to=" + later); n != 2 {
		t.Errorf("bugungi oraliq: %d", n)
	}
	if n := count("created_at__from=" + later); n != 0 {
		t.Errorf("kelajak oraliq: %d", n)
	}
	if n := count("supplier=" + e.partner + "&posted=true"); n != 1 {
		t.Errorf("ta'minotchi + o'tkazilgan: %d", n)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Purchase?supplier__from=x", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("havola oralig'i rad etilishi kerak: %d", resp.StatusCode)
	}
}
