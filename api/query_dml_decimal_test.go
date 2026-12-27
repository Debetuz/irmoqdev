package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// DML'da decimal maydon (0.60 sinovi, C-F14, C-F3) va juda katta darajali son (C-F2) - ikkala backend.

func TestSQLite_QueryDMLDecimal(t *testing.T) {
	runQueryDMLDecimal(t, testServerSQLiteDemo(t, fixedNow))
}
func TestIntegration_QueryDMLDecimal(t *testing.T) {
	runQueryDMLDecimal(t, testServerPostgresDemo(t, fixedNow))
}

func runQueryDMLDecimal(t *testing.T, ts *httptest.Server) {
	call := func(path, q string, params map[string]any) (int, map[string]any) {
		t.Helper()
		start := time.Now()
		resp, b := doJSON(t, http.MethodPost, ts.URL+path, map[string]any{"query": q, "params": params})
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%s %v: %s davom etdi", q, params, d)
		}
		return resp.StatusCode, b
	}
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	resp, it := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Ruçka", "unit": unit["id"], "price": "10.50"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, it)
	}
	price := func() string {
		t.Helper()
		_, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items/"+it["id"].(string), nil)
		return trimDec(b["price"].(string))
	}

	// Butun ifoda decimal maydonga: literal, funksiya (LENGTH('Ruçka') = 5), CASE.
	for _, c := range []struct{ set, want string }{
		{"0", "0"}, {"1", "1"}, {"-3", "-3"}, {"LENGTH(i.title)", "5"}, {"CASE WHEN i.price > 1 THEN 7 ELSE 8 END", "7"}, {"10.5", "10.5"},
	} {
		if code, b := call("/api/v1/query/exec", `UPDATE Catalog.Items AS i SET price = `+c.set, nil); code != http.StatusOK || price() != c.want {
			t.Errorf("SET price = %s: %d %v, narx %s, %s kutilgandi", c.set, code, b, price(), c.want)
		}
	}
	if code, b := call("/api/v1/query/exec", `INSERT INTO Catalog.Items (title, unit, price) SELECT 'nusxa', i.unit, 4 FROM Catalog.Items AS i`, nil); code != http.StatusOK {
		t.Errorf("INSERT ... SELECT butun son: %d %v", code, b)
	}

	// Hujjat sarlavhasidagi decimal ham.
	_, accounts := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Main", nil)
	var account any
	for _, a := range accounts {
		if a["code"] == "9410" {
			account = a["id"]
		}
	}
	resp, exp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Expense", map[string]any{"header": map[string]any{
		"supplier": demoCounterparty(t, ts, "Alfa"), "account": account, "amount": "9.99", "note": "n"}, "sections": map[string]any{}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expense: %d %v", resp.StatusCode, exp)
	}
	if code, b := call("/api/v1/query/exec", `UPDATE Document.Expense SET amount = 12`, nil); code != http.StatusOK {
		t.Errorf("hujjat SET amount = 12: %d %v", code, b)
	}

	// 10.50 * 1.12345 = 11.796225 - narx şkalasiga (2) siğmaydi: ROUND maslahati bilan xato, jim 11.80 emas.
	for q, params := range map[string]map[string]any{
		`UPDATE Catalog.Items AS i SET price = i.price * &R WHERE i.title = 'Ruçka'`: {"R": "1.12345"},
		`UPDATE Catalog.Items AS i SET price = &R WHERE i.title = 'Ruçka'`:           {"R": "1.12345"},
	} {
		if code, b := call("/api/v1/query/exec", q, params); code != http.StatusBadRequest || !strings.Contains(b["error"].(string), "ROUND") || price() != "10.5" {
			t.Errorf("%s: %d %v, narx %s", q, code, b, price())
		}
	}
	// ROUND(11.796225, 2) = 11.80
	if code, b := call("/api/v1/query/exec", `UPDATE Catalog.Items AS i SET price = ROUND(i.price * &R, 2) WHERE i.title = 'Ruçka'`, map[string]any{"R": "1.12345"}); code != http.StatusOK || price() != "11.8" {
		t.Errorf("ROUND: %d %v, narx %s", code, b, price())
	}

	// Juda katta daraja - tez 400.
	huge := map[string]any{"P": "1e30000000"}
	for path, qs := range map[string][]string{
		"/api/v1/query":      {`SELECT i.title FROM Catalog.Items AS i WHERE i.price > &P`, `SELECT i.price * &P AS x FROM Catalog.Items AS i`},
		"/api/v1/query/exec": {`UPDATE Catalog.Items AS i SET price = &P`, `INSERT INTO Catalog.Items (title, unit, price) VALUES ('x', NULL, &P)`},
	} {
		for _, q := range qs {
			if code, b := call(path, q, huge); code != http.StatusBadRequest || !strings.Contains(b["error"].(string), "darajasi juda katta") {
				t.Errorf("%s: %d %v", q, code, b)
			}
		}
	}
	start := time.Now()
	if resp, _ := http.Get(ts.URL + "/api/v1/catalogs/Items?price=1e30000000"); resp == nil || resp.StatusCode != http.StatusBadRequest || time.Since(start) > 2*time.Second {
		t.Errorf("royxat filtri: %v, %s", resp, time.Since(start))
	}
	if code, b := call("/api/v1/query", `SELECT i.title FROM Catalog.Items AS i WHERE i.price < &P`, map[string]any{"P": "1e2"}); code != http.StatusOK || len(b["rows"].([]any)) != 2 {
		t.Errorf("1e2: %d %v", code, b)
	}
	// C-F18: sxema tekşiruvidagi xato, xom SQL xatosi emas.
	if code, b := call("/api/v1/query", `SELECT SUM(i.price) AS s FROM Catalog.Items AS i GROUP BY 3`, nil); code != http.StatusBadRequest || b["code"] != "query_error" {
		t.Errorf("GROUP BY 3: %d %v", code, b)
	}
}
