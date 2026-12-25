package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Taqiqlash sanasi (2026-12-01, B2): yopilgan davrga o'tkazish, bekor qilish, o'chirishga
// belgilash va davriy ma'lumot registriga yozish — 409 period_locked.
func TestSQLite_LockDate(t *testing.T)      { runLockDate(t, testServerSQLiteSavdo(t)) }
func TestIntegration_LockDate(t *testing.T) { runLockDate(t, testServerPostgresSavdo(t)) }

func runLockDate(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)
	p1 := e.doc("Purchase", "5", "100.00")
	e.mustPost("Purchase", p1, "2026-01-05T09:00:00Z")

	resp, st := doJSON(t, http.MethodGet, ts.URL+"/api/v1/settings/lock-date", nil)
	if resp.StatusCode != http.StatusOK || st["date"] != "" || st["supported"] != true {
		t.Fatalf("GET: %d %v", resp.StatusCode, st)
	}
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/settings/lock-date", map[string]any{"date": "31.01.2026"}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri sana: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/settings/lock-date", map[string]any{"date": "2026-01-31"}); resp.StatusCode != http.StatusOK || b["date"] != "2026-01-31" {
		t.Fatalf("PUT: %d %v", resp.StatusCode, b)
	}
	// Yopilgan davrga (31-yanvar ham) o'tkazish — rad; fevral — o'tadi.
	p2 := e.doc("Purchase", "1", "100.00")
	code, b := e.post("Purchase", p2, "2026-01-31T23:00:00Z")
	if code != http.StatusConflict || b["code"] != "period_locked" || !strings.Contains(b["error"].(string), "31.01.2026") {
		t.Errorf("yopilgan davr: %d %v", code, b)
	}
	e.mustPost("Purchase", p2, "2026-02-01T09:00:00Z")
	// Yanvar hujjatini bekor qilish va o'chirishga belgilash — rad.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase/"+p1+"/unpost", nil); resp.StatusCode != http.StatusConflict || b["code"] != "period_locked" {
		t.Errorf("unpost: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase/"+p1+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode != http.StatusConflict {
		t.Errorf("deletion-mark: %d %v", resp.StatusCode, b)
	}
	// Davriy ma'lumot registri: yanvar kursi — rad, fevral — o'tadi.
	_, usd := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Currencies", map[string]any{"code": "USD", "title": "Dollar"})
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/info-registers/ExchangeRates", map[string]any{"currency": usd["id"], "rate": "1.00", "period": "2026-01-10T00:00:00Z"}); resp.StatusCode != http.StatusConflict {
		t.Errorf("ExchangeRates yanvar: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/info-registers/ExchangeRates", map[string]any{"currency": usd["id"], "rate": "1.00", "period": "2026-02-10T00:00:00Z"}); resp.StatusCode != http.StatusCreated {
		t.Errorf("ExchangeRates fevral: %d %v", resp.StatusCode, b)
	}
	// Taqiqni olish — endi bekor qilish mumkin (avval keyingi hujjat, keyin yanvar hujjati).
	doJSON(t, http.MethodPut, ts.URL+"/api/v1/settings/lock-date", map[string]any{"date": ""})
	for _, id := range []string{p2, p1} {
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase/"+id+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
			t.Errorf("taqiqsiz unpost: %d %v", resp.StatusCode, b)
		}
	}
}
