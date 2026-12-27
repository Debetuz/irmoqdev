package api

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Juda katta darajali son (2026-12-27 sinovi): "1e30000000" - 10 belgi, lekin hisoblaşda 30 million raqam. Avval
// bitta şunday sörov serverni bir neça soniya band qilar, SQLite'da boşqa yozuvçilar "baza band" xatosini olardi.
// Endi qiymat tahlil qilinmasdan oldin rad etiladi - darhol va tuşunarli xabar bilan.
func TestSQLite_HugeDecimalExponentRejected(t *testing.T) {
	ts := testServerSQLiteDemoWith(t, nil, nil)
	_, u := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	unit, _ := u["id"].(string)
	for _, price := range []string{"1e30000000", "1E-30000000", strings.Repeat("9", 200)} {
		start := time.Now()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "x", "unit": unit, "price": price})
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("price %.20s: %d %v, kutilgan 400", price, resp.StatusCode, body)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("price %.20s: javob %s da keldi - qiymat hisoblanmasdan rad etilişi kerak", price, d)
		}
	}
	// Oddiy daraja yozuvi avvalgidek qabul qilinadi.
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "y", "unit": unit, "price": "1e2"}); resp.StatusCode != http.StatusCreated {
		t.Errorf("price 1e2: %d %v", resp.StatusCode, body)
	}
}
