package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// So'rov tilidagi INSERT / UPDATE / DELETE (2026-12-07) - demo sxema ustida, ikkala backend.

func TestSQLite_QueryDML(t *testing.T)      { runQueryDML(t, testServerSQLiteDemo(t, fixedNow)) }
func TestIntegration_QueryDML(t *testing.T) { runQueryDML(t, testServerPostgresDemo(t, fixedNow)) }

func runQueryDML(t *testing.T, ts *httptest.Server) {
	exec := func(q string, params map[string]any, dry bool) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/query/exec", map[string]any{"query": q, "params": params, "dry_run": dry})
		return resp.StatusCode, b
	}
	resp, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unit: %d %v", resp.StatusCode, unit)
	}
	item := func(title, price string) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": title, "unit": unit["id"], "price": price})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("item: %d %v", resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	a, b, c := item("A", "100.00"), item("B", "200.00"), item("C", "300.00")
	price := func(id string) string {
		t.Helper()
		_, it := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Items/"+id, nil)
		return trimDec(it["price"].(string))
	}

	// dry_run - hech narsa yozilmaydi.
	upd := `UPDATE Catalog.Items AS i SET price = ROUND(i.price * 1.1, 2) WHERE i.price >= &Min`
	code, res := exec(upd, map[string]any{"Min": "200"}, true)
	if code != http.StatusOK || res["affected"].(float64) != 2 || res["kind"] != "UPDATE" || len(res["sample"].([]any)) != 2 {
		t.Fatalf("dry_run: %d %v", code, res)
	}
	if price(b) != "200" {
		t.Fatalf("dry_run yozib qo'ydi: %s", price(b))
	}
	code, res = exec(upd, map[string]any{"Min": "200"}, false)
	if code != http.StatusOK || res["affected"].(float64) != 2 {
		t.Fatalf("update: %d %v", code, res)
	}
	if price(a) != "100" || price(b) != "220" || price(c) != "330" {
		t.Fatalf("narxlar: %s %s %s", price(a), price(b), price(c))
	}
	// Shkaladan ortiq natija jim yaxlitlanmaydi.
	if code, res := exec(`UPDATE Catalog.Items AS i SET price = i.price / 3`, nil, false); code != http.StatusBadRequest {
		t.Errorf("shkaladan ortiq: 400 kutilgandi, %d %v", code, res)
	}
	if price(a) != "100" {
		t.Fatalf("xatoli DML qisman yozdi: %s", price(a))
	}

	// Röyxat parametri (O100): faqat berilgan qatorlar özgaradi; INSERT qiymati röyxat bölolmaydi.
	if code, res := exec(`UPDATE Catalog.Items AS i SET price = i.price + 1 WHERE i.id IN (&Ids)`, map[string]any{"Ids": []any{a, c}}, false); code != http.StatusOK || res["affected"].(float64) != 2 {
		t.Fatalf("röyxat bilan update: %d %v", code, res)
	}
	if price(a) != "101" || price(b) != "220" || price(c) != "331" {
		t.Fatalf("röyxat bilan update narxlari: %s %s %s", price(a), price(b), price(c))
	}
	if code, res := exec(`INSERT INTO Catalog.Units (title) VALUES (&T)`, map[string]any{"T": []any{"x"}}, false); code != http.StatusBadRequest {
		t.Errorf("INSERT qiymati röyxat: 400 kutilgandi, %d %v", code, res)
	}

	// Jadval parametri (O101): har tovarga öz narxi bitta sörovda, röyxatda yöq tovarga tegilmaydi.
	const rows = `&Rows(item Catalog.Items, price decimal(18,2)) AS r`
	list := []any{map[string]any{"item": a, "price": "100"}, map[string]any{"item": c, "price": "330"}}
	if code, res := exec(`UPDATE Catalog.Items AS i SET price = (SELECT MAX(r.price) FROM `+rows+` WHERE r.item = i.id) WHERE i.id IN (SELECT r.item FROM `+rows+`)`,
		map[string]any{"Rows": list}, false); code != http.StatusOK || res["affected"].(float64) != 2 {
		t.Fatalf("jadval bilan update: %d %v", code, res)
	}
	if price(a) != "100" || price(b) != "220" || price(c) != "330" {
		t.Fatalf("jadval bilan update narxlari: %s %s %s", price(a), price(b), price(c))
	}

	// INSERT VALUES va INSERT ... SELECT.
	if code, res := exec(`INSERT INTO Catalog.Units (title) VALUES ('kg'), (&T)`, map[string]any{"T": "litr"}, false); code != http.StatusOK || res["affected"].(float64) != 2 {
		t.Fatalf("insert values: %d %v", code, res)
	}
	if code, res := exec(`INSERT INTO Catalog.Units (title) SELECT i.title FROM Catalog.Items AS i WHERE i.price > 300`, nil, false); code != http.StatusOK || res["affected"].(float64) != 1 {
		t.Fatalf("insert select: %d %v", code, res)
	}
	_, units := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units", nil)
	if len(units) != 4 {
		t.Fatalf("birliklar = %d, kutilgan 4", len(units))
	}

	// DELETE - o'chirish belgisi.
	if code, res := exec(`DELETE FROM Catalog.Units AS u WHERE u.title = 'litr'`, nil, false); code != http.StatusOK || res["affected"].(float64) != 1 {
		t.Fatalf("delete: %d %v", code, res)
	}
	_, units = doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units", nil)
	_, all := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/catalogs/Units?include_deleted=true", nil)
	if len(units) != 3 || len(all) != 4 {
		t.Fatalf("belgi: %d / %d", len(units), len(all))
	}

	// Hujjat: o'tkazilgan - rad (409), qoralama - o'zgaradi.
	cp1, cp2 := demoCounterparty(t, ts, "Birinçi"), demoCounterparty(t, ts, "Ikkinçi")
	resp, rc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{"header": map[string]any{"supplier": cp1},
		"sections": map[string]any{"rows": []map[string]any{{"item": a, "quantity": "1", "price": "1.00"}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("receipt: %d %v", resp.StatusCode, rc)
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/"+rc["id"].(string)+"/post", map[string]any{"period": "2026-09-01T09:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("post: %d %v", resp.StatusCode, b)
	}
	if code, res := exec(`UPDATE Document.Receipt SET supplier = &C`, map[string]any{"C": cp2}, false); code != http.StatusConflict {
		t.Errorf("o'tkazilgan hujjat: 409 kutilgandi, %d %v", code, res)
	}
	if code, res := exec(`UPDATE Document.Receipt AS r SET supplier = &C WHERE r.posted = FALSE`, map[string]any{"C": cp2}, false); code != http.StatusOK || res["affected"].(float64) != 0 {
		t.Errorf("WHERE NOT posted: %d %v", code, res)
	}
	resp, sale := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale", map[string]any{"header": map[string]any{"customer": cp1},
		"sections": map[string]any{"rows": []map[string]any{{"item": a, "quantity": "1", "price": "5.00"}}}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("sale: %d %v", resp.StatusCode, sale)
	}
	if code, res := exec(`UPDATE Document.Sale SET customer = &C`, map[string]any{"C": cp2}, false); code != http.StatusOK || res["affected"].(float64) != 1 {
		t.Fatalf("sale update: %d %v", code, res)
	}
	_, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Sale/"+sale["id"].(string), nil)
	if h, _ := got["header"].(map[string]any); h["customer"] != cp2 {
		t.Errorf("sale customer = %v", got["header"])
	}

	// Rad etiladiganlar.
	for q, want := range map[string]int{
		`UPDATE Register.Stock SET quantity = 1`:              http.StatusBadRequest,
		`UPDATE Catalog.Items SET id = 'x'`:                   http.StatusBadRequest,
		`UPDATE Catalog.Items SET nope = 1`:                   http.StatusBadRequest,
		`UPDATE Catalog.Items SET price = 'abc'`:              http.StatusBadRequest,
		`INSERT INTO Document.Sale (customer) VALUES ('x')`:   http.StatusBadRequest,
		`INSERT INTO Catalog.Units (title) VALUES (1 + 1)`:    http.StatusBadRequest,
		`INSERT INTO Catalog.Units (title) VALUES ('a', 'b')`: http.StatusBadRequest,
	} {
		if code, res := exec(q, nil, false); code != want {
			t.Errorf("%s: %d kutilgandi, %d %v", q, want, code, res)
		}
	}
	// /query DML'ni bajarmaydi.
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/query", map[string]any{"query": upd, "params": map[string]any{"Min": "0"}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("/query DML: 400 kutilgandi, %d", resp.StatusCode)
	}
}

// DML ruxsatlari: konsol ruxsati (system: query) VA nishon obyektga yozish kerak.
func TestSQLite_QueryDML_Rights(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	base := testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }).URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	for name, role := range map[string]string{"acc": "Accountant", "store": "Storekeeper"} {
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": name, "password": pw, "roles": []string{role}}); code != http.StatusCreated {
			t.Fatalf("user %s: %d %v", name, code, b)
		}
	}
	q := map[string]any{"query": `INSERT INTO Catalog.Units (title) VALUES ('kg')`}
	if code, b := rbacCall(t, "POST", base+"/api/v1/query/exec", rbacLogin(t, base, "acc", pw), q); code != http.StatusForbidden {
		t.Errorf("faqat o'qiydigan buxgalter: 403 kutilgandi, %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", base+"/api/v1/query/exec", rbacLogin(t, base, "store", pw), q); code != http.StatusForbidden {
		t.Errorf("konsol ruxsatisiz: 403 kutilgandi, %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", base+"/api/v1/query/exec", admin, q); code != http.StatusOK {
		t.Errorf("admin: %d %v", code, b)
	}
}
