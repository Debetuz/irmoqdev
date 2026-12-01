package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Obyekt tarixi (2026-12-01).

func TestSQLite_History(t *testing.T)      { runHistory(t, testServerSQLiteSavdo(t)) }
func TestIntegration_History(t *testing.T) { runHistory(t, testServerPostgresSavdo(t)) }

func historyActions(t *testing.T, ts *httptest.Server, kind, name, id string) string {
	t.Helper()
	resp, evs := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/history/"+kind+"/"+name+"/"+id, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("history: %d %v", resp.StatusCode, evs)
	}
	var acts []string
	for _, e := range evs {
		a := e["action"].(string)
		if d, _ := e["detail"].(string); d != "" {
			a += "(" + d + ")"
		}
		acts = append(acts, a)
	}
	return strings.Join(acts, ",")
}

func runHistory(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)
	// Ma'lumotnoma: yaratish (newSavdoEnv) -> tahrirlash -> belgilash -> belgini olish.
	_, it := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items/"+e.item, nil)
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/catalogs/Items/"+e.item, map[string]any{"title": "Daftar 2", "sku": "D-1", "unit": it["unit"], "version": it["version"]}); resp.StatusCode >= 300 {
		t.Fatalf("update: %d %v", resp.StatusCode, b)
	}
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items/"+e.item+"/deletion-mark", map[string]any{"deleted": true})
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items/"+e.item+"/deletion-mark", map[string]any{"deleted": false})
	if got := historyActions(t, ts, "catalog", "Items", e.item); got != "unmark,mark,update,create" {
		t.Errorf("Items tarixi = %s", got)
	}
	// Hujjat: yaratish -> o'tkazish -> bekor qilish; xato bilan tugagan amal yozilmaydi.
	p := e.doc("Purchase", "2", "100.00")
	e.mustPost("Purchase", p, "2026-01-05T09:00:00Z")
	if code, _ := e.post("Purchase", p, "2026-01-05T09:00:00Z"); code == http.StatusOK {
		t.Fatal("qayta o'tkazish o'tdi")
	}
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase/"+p+"/unpost", nil)
	if got := historyActions(t, ts, "document", "Purchase", p); got != "unpost,post(2026-01-05T09:00:00Z),create" {
		t.Errorf("Purchase tarixi = %s", got)
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/history/register/Stock/x", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri tur: %d", resp.StatusCode)
	}
}
