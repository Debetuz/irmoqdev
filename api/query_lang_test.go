package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// POST /api/v1/query — so'rov tili API orqali (ikkala backend, demo sxema).

func TestSQLite_QueryEndpoint(t *testing.T) { runQueryEndpoint(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_QueryEndpoint(t *testing.T) {
	runQueryEndpoint(t, testServerPostgresDemo(t, fixedNow))
}

func runQueryEndpoint(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	for _, it := range []struct{ title, price string }{{"Ручка", "10.50"}, {"Тетрадь", "0.10"}, {"Альбом", "99.99"}} {
		if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": it.title, "unit": unit["id"], "price": it.price}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("item: %d %v", resp.StatusCode, body)
		}
	}
	run := func(body map[string]any) (int, map[string]any) {
		t.Helper()
		resp, out := doJSON(t, http.MethodPost, ts.URL+"/api/v1/query", body)
		return resp.StatusCode, out
	}

	// Decimal parametr matn bilan; natija aniq matn; turlar ustunlarda.
	code, out := run(map[string]any{
		"query":  "SELECT i.title, i.price, i.price * 2 AS twice FROM Catalog.Items AS i WHERE i.price >= &Min ORDER BY i.price DESC",
		"params": map[string]any{"Min": "10.5"},
	})
	if code != http.StatusOK {
		t.Fatalf("query: %d %v", code, out)
	}
	rows := out["rows"].([]any)
	if len(rows) != 2 || rows[0].([]any)[0] != "Альбом" || rows[0].([]any)[1] != "99.99" || rows[0].([]any)[2] != "199.98" || rows[1].([]any)[1] != "10.50" {
		t.Errorf("qatorlar: %v", rows)
	}
	cols := out["columns"].([]any)
	if cols[1].(map[string]any)["type"] != "decimal(18,2)" || cols[2].(map[string]any)["type"] != "decimal(37,2)" {
		t.Errorf("ustun turlari: %v", cols)
	}

	// Röyxat parametri (O100): JSON massiv; butun sonlar ham.
	code, out = run(map[string]any{"query": "SELECT i.title FROM Catalog.Items AS i WHERE i.title IN (&T) AND LENGTH(i.title) IN (&N) ORDER BY i.title",
		"params": map[string]any{"T": []any{"Ручка", "Альбом", "Тетрадь"}, "N": []any{5, 6}}})
	if code != http.StatusOK || fmt.Sprint(out["rows"]) != "[[Альбом] [Ручка]]" {
		t.Errorf("röyxat parametri: %d %v", code, out)
	}
	// Jadval parametri (O101): JSON obyektlar massivi.
	code, out = run(map[string]any{"query": "SELECT i.title, r.n * 2 AS n, r.qty FROM &Rows(title string, n int, qty decimal(15,3)) AS r JOIN Catalog.Items AS i ON i.title = r.title ORDER BY n",
		"params": map[string]any{"Rows": []any{map[string]any{"title": "Ручка", "n": 2, "qty": "1.5"}, map[string]any{"title": "Альбом", "n": 1, "qty": nil}, map[string]any{"title": "yöq", "n": 9, "qty": nil}}}})
	if code != http.StatusOK || fmt.Sprint(out["rows"]) != "[[Альбом 2 <nil>] [Ручка 4 1.500]]" {
		t.Errorf("jadval parametri: %d %v", code, out)
	}

	// TOTALS.
	code, out = run(map[string]any{"query": "SELECT i.title AS t, i.price AS p FROM Catalog.Items AS i ORDER BY t TOTALS SUM(p) AS total, MAX(p) AS mx BY OVERALL"})
	if code != http.StatusOK {
		t.Fatalf("totals: %d %v", code, out)
	}
	root := out["totals"].(map[string]any)["root"].(map[string]any)
	if root["level"] != "OVERALL" || root["totals"].([]any)[0] != "110.59" || root["totals"].([]any)[1] != "99.99" {
		t.Errorf("jami: %v", root)
	}

	// Bo'sh natija — bo'sh massiv (null emas).
	code, out = run(map[string]any{"query": "SELECT i.title FROM Catalog.Items AS i WHERE i.price > 1000"})
	if code != http.StatusOK || out["rows"] == nil || len(out["rows"].([]any)) != 0 {
		t.Errorf("bo'sh natija: %d %v", code, out)
	}

	// Xatolar.
	for name, c := range map[string]struct {
		body   map[string]any
		status int
		code   string
		msg    string
	}{
		"sintaksis":         {map[string]any{"query": "SELECT FROM"}, 400, "query_error", "so'rov 1:"},
		"sxema":             {map[string]any{"query": "SELECT x.a FROM Catalog.Nomalum AS x"}, 400, "query_error", "topilmadi"},
		"float pul":         {map[string]any{"query": "SELECT i.title FROM Catalog.Items AS i WHERE i.price > &P", "params": map[string]any{"P": 10.5}}, 400, "invalid_request", "matn bölib"},
		"jadval ustuni":     {map[string]any{"query": "SELECT r.n FROM &Rows(n int) AS r", "params": map[string]any{"Rows": []any{map[string]any{"m": 1}}}}, 400, "invalid_request", "1-qatorda"},
		"röyxat IN'siz":     {map[string]any{"query": "SELECT i.title FROM Catalog.Items AS i WHERE i.title = &T", "params": map[string]any{"T": []any{"a"}}}, 400, "invalid_request", "IN (&T)"},
		"parametr yo'q":     {map[string]any{"query": "SELECT i.title FROM Catalog.Items AS i WHERE i.price > &P"}, 400, "invalid_request", "&P"},
		"bo'sh so'rov":      {map[string]any{"query": ""}, 400, "invalid_request", "bo'sh"},
		"natija chegarasi":  {map[string]any{"query": "SELECT i.title FROM Catalog.Items AS i", "max_rows": 2}, 413, "result_too_large", "juda katta"},
		"yozish urinishi":   {map[string]any{"query": "DELETE FROM Catalog.Items"}, 400, "invalid_request", "query/exec"},
		"noma'lum funksiya": {map[string]any{"query": "SELECT LOAD_EXTENSION(i.title) FROM Catalog.Items AS i"}, 400, "query_error", "noma'lum funksiya"},
	} {
		st, body := run(c.body)
		if st != c.status || body["code"] != c.code || !strings.Contains(strings.ToLower(body["error"].(string)), strings.ToLower(c.msg)) {
			t.Errorf("%s: %d %v", name, st, body)
		}
	}
}

// Konsoldagi so'rovni hisobot sifatida saqlash (2026-09-24): sxema papkasi
// bo'lgan rejimda /metadata "configurator": true beradi, Konfigurator API esa
// so'rovni `kind: report` fayliga yozadi va issiq qayta yuklash uni darhol
// ko'rsatadi (UI shu ikki chaqiruvni ketma-ket qiladi).
func TestConfigurator_SaveQueryAsReport(t *testing.T) {
	ts, _ := testConfiguratorServer(t)
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if meta["configurator"] != true {
		t.Fatalf("sxema papkasi bor rejimda configurator: true bo'lishi kerak: %v", meta["configurator"])
	}
	const q = "SELECT i.title AS t, i.price AS p FROM Catalog.Items AS i ORDER BY p DESC"
	if resp, body := doJSON(t, http.MethodPut, ts.URL+"/api/v1/configurator/reports/Konsoldan",
		map[string]any{"title": "Konsoldan", "query": q}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("saqlash: %d %v", resp.StatusCode, body)
	}
	if resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/configurator/reload", nil); resp.StatusCode != http.StatusOK || body["changed"] != true {
		t.Fatalf("qayta yuklash: %d %v", resp.StatusCode, body)
	}
	_, meta = doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	found := false
	for _, r := range meta["reports"].([]any) {
		if m := r.(map[string]any); m["name"] == "Konsoldan" {
			found = m["query"] == true
		}
	}
	if !found {
		t.Errorf("yangi hisobot /metadata'da query bayrog'i bilan ko'rinishi kerak: %v", meta["reports"])
	}

	// standalone (sxema papkasi yo'q) — bayroq false, UI tugmani ko'rsatmaydi.
	ts2 := testServerSQLiteDemo(t, fixedNow)
	_, meta2 := doJSON(t, http.MethodGet, ts2.URL+"/api/v1/metadata", nil)
	if meta2["configurator"] != false {
		t.Errorf("SchemaDir'siz configurator: false kutilgandi: %v", meta2["configurator"])
	}
}

// GET /api/v1/query/schema (2026-09-24) — muharrirdagi avtoto'ldirish manbai.
func TestSQLite_QuerySchemaEndpoint(t *testing.T) {
	ts := testServerSQLiteDemo(t, fixedNow)
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/query/schema", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("query/schema: %d %v", resp.StatusCode, body)
	}
	rels, _ := body["relations"].([]any)
	if len(rels) == 0 {
		t.Fatalf("manbalar ro'yxati bo'sh: %v", body)
	}
	var stock map[string]any
	for _, r := range rels {
		if m := r.(map[string]any); m["name"] == "Register.Stock" {
			stock = m
		}
	}
	if stock == nil {
		t.Fatal("Register.Stock yo'q")
	}
	if v, _ := stock["virtual"].([]any); len(v) != 3 || v[0] != "Balance" {
		t.Errorf("virtual jadvallar: %v", stock["virtual"])
	}
	cols, _ := stock["columns"].([]any)
	found := false
	for _, c := range cols {
		if m := c.(map[string]any); m["name"] == "item" {
			found = m["ref_kind"] == "catalog" && m["ref_name"] == "Items"
		}
	}
	if !found {
		t.Errorf("item ustuni havola bilan ko'rinishi kerak: %v", cols)
	}
	if fs, _ := body["functions"].([]any); len(fs) == 0 {
		t.Error("funksiyalar ro'yxati bo'sh")
	}
	if kw, _ := body["keywords"].([]any); len(kw) == 0 {
		t.Error("kalit so'zlar ro'yxati bo'sh")
	}
}
