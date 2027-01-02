package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// Qator darajasidagi ruxsat (RLS, 2026-10-02): demo RegionalSeller roli — Sale faqat o'z xaridori bilan.

func TestSQLite_RLS(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLS(t, testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func TestIntegration_RLS(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLS(t, testServerPostgresDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func runRLS(t *testing.T, ts *httptest.Server) {
	base := ts.URL
	const pw = "correct-horse-1"

	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	cpA := mkCounterparty(t, base, admin, "A")
	cpB := mkCounterparty(t, base, admin, "B")

	for _, u := range []struct {
		name  string
		attrs map[string]string
	}{{"sellerA", map[string]string{"customer": cpA}}, {"nobody", nil}} {
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": u.name, "password": pw, "roles": []string{"RegionalSeller"}, "attrs": u.attrs}); code != http.StatusCreated {
			t.Fatalf("user %s: %d %v", u.name, code, b)
		}
	}

	sale := func(token, cp string) (int, map[string]any) {
		return rbacCall(t, "POST", base+"/api/v1/documents/Sale", token, map[string]any{"header": map[string]any{"customer": cp}, "sections": map[string]any{}})
	}
	_, saleA := sale(admin, cpA)
	_, saleB := sale(admin, cpB)
	idA, idB := saleA["id"].(string), saleB["id"].(string)

	seller := rbacLogin(t, base, "sellerA", pw)
	list := func(token string) []any {
		t.Helper()
		req, _ := http.NewRequest("GET", base+"/api/v1/documents/Sale", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out []any
		if err := jsonDecode(resp, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := list(seller); len(got) != 1 || got[0].(map[string]any)["id"] != idA {
		t.Fatalf("seller ro'yxati faqat A bo'lishi kerak: %v", got)
	}
	if got := list(admin); len(got) != 2 {
		t.Fatalf("admin hammasini ko'radi: %v", got)
	}
	if got := list(rbacLogin(t, base, "nobody", pw)); len(got) != 0 {
		t.Fatalf("atributsiz foydalanuvchi hech narsa ko'rmaydi (fail-closed): %v", got)
	}

	if code, _ := rbacCall(t, "GET", base+"/api/v1/documents/Sale/"+idA, seller, nil); code != http.StatusOK {
		t.Errorf("o'z hujjatini o'qish: %d", code)
	}
	if code, b := rbacCall(t, "GET", base+"/api/v1/documents/Sale/"+idB, seller, nil); code != http.StatusNotFound {
		t.Errorf("begona hujjat 404 bo'lishi kerak: %d %v", code, b)
	}
	if code, _ := rbacCall(t, "POST", base+"/api/v1/documents/Sale/"+idB+"/deletion-mark", seller, map[string]any{"deleted": true}); code != http.StatusNotFound {
		t.Errorf("begona hujjatni belgilash: %d", code)
	}
	if code, _ := sale(seller, cpB); code != http.StatusForbidden {
		t.Errorf("begona xaridor bilan yaratish 403 bo'lishi kerak: %d", code)
	}
	if code, b := sale(seller, cpA); code != http.StatusCreated {
		t.Errorf("o'z xaridori bilan yaratish: %d %v", code, b)
	}
	// Doiradan chiqarib yuboradigan o'zgartirish.
	if code, _ := rbacCall(t, "PUT", base+"/api/v1/documents/Sale/"+idA, seller, map[string]any{"header": map[string]any{"customer": cpB}}); code != http.StatusForbidden {
		t.Errorf("xaridorni boshqasiga o'zgartirish 403 bo'lishi kerak: %d", code)
	}
	// Admin cheklanmagan.
	if code, _ := rbacCall(t, "GET", base+"/api/v1/documents/Sale/"+idB, admin, nil); code != http.StatusOK {
		t.Errorf("admin: %d", code)
	}
}

func mkCounterparty(t *testing.T, base, token, title string) string {
	t.Helper()
	code, b := rbacCall(t, "POST", base+"/api/v1/catalogs/Counterparties", token, map[string]any{"title": title, "tin": "123456789"})
	if code != http.StatusCreated {
		t.Fatalf("kontragent: %d %v", code, b)
	}
	return b["id"].(string)
}

func jsonDecode(resp *http.Response, v any) error { return json.NewDecoder(resp.Body).Decode(v) }

// Registr va hisobotlarda RLS (2026-10-02): Stock o'lchovi `item` bo'yicha.
func TestSQLite_RLS_RegistersAndReports(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLSRegisters(t, testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func TestIntegration_RLS_RegistersAndReports(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLSRegisters(t, testServerPostgresDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func runRLSRegisters(t *testing.T, ts *httptest.Server) {
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)

	_, unit := rbacCall(t, "POST", base+"/api/v1/catalogs/Units", admin, map[string]any{"title": "dona"})
	mkItem := func(title string) string {
		code, b := rbacCall(t, "POST", base+"/api/v1/catalogs/Items", admin, map[string]any{"title": title, "unit": unit["id"], "price": "10.00"})
		if code != http.StatusCreated {
			t.Fatalf("item: %d %v", code, b)
		}
		return b["id"].(string)
	}
	itemA, itemB := mkItem("A"), mkItem("B")
	cp := mkCounterparty(t, base, admin, "K")
	_, rc := rbacCall(t, "POST", base+"/api/v1/documents/Receipt", admin, map[string]any{
		"header": map[string]any{"supplier": cp},
		"sections": map[string]any{"rows": []map[string]any{
			{"item": itemA, "quantity": "5", "price": "1.00"}, {"item": itemB, "quantity": "7", "price": "1.00"}}},
	})
	if code, b := rbacCall(t, "POST", base+"/api/v1/documents/Receipt/"+rc["id"].(string)+"/post", admin, map[string]any{"period": "2026-01-05T09:00:00Z"}); code != http.StatusOK {
		t.Fatalf("post: %d %v", code, b)
	}
	for name, attrs := range map[string]map[string]string{"sellerA": {"item": itemA}, "nobody": nil} {
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": name, "password": pw, "roles": []string{"RegionalSeller"}, "attrs": attrs}); code != http.StatusCreated {
			t.Fatalf("user: %d %v", code, b)
		}
	}
	seller := rbacLogin(t, base, "sellerA", pw)
	nobody := rbacLogin(t, base, "nobody", pw)

	getArr := func(token, path string) (int, []any) {
		t.Helper()
		req, _ := http.NewRequest("GET", base+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out []any
		_ = jsonDecode(resp, &out)
		return resp.StatusCode, out
	}
	for _, path := range []string{"/api/v1/registers/Stock", "/api/v1/registers/Stock/balances", "/api/v1/registers/Stock/turnover", "/api/v1/registers/Stock/period-turnover?period=month&by=item"} {
		if code, rows := getArr(admin, path); code != http.StatusOK || len(rows) != 2 {
			t.Fatalf("admin %s: %d %d qator (2 kutilgan)", path, code, len(rows))
		}
		if code, rows := getArr(seller, path); code != http.StatusOK || len(rows) != 1 {
			t.Errorf("seller %s: %d %d qator (1 kutilgan)", path, code, len(rows))
		}
		if code, rows := getArr(nobody, path); code != http.StatusOK || len(rows) != 0 {
			t.Errorf("atributsiz %s: %d %d qator (0 kutilgan)", path, code, len(rows))
		}
		// Mijoz cheklangan maydonni boshqa qiymatga filtrlasa — bo'sh.
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		if code, rows := getArr(seller, path+sep+"item="+itemB); code != http.StatusOK || len(rows) != 0 {
			t.Errorf("seller %s begona item: %d %d qator", path, code, len(rows))
		}
	}
	// Kalitlar bilan balans so'rovi: begona kalit — 403.
	if code, _ := rbacCall(t, "POST", base+"/api/v1/registers/Stock/balances", seller, map[string]any{"resources": []string{"quantity"}, "keys": []map[string]any{{"item": itemB}}}); code != http.StatusForbidden {
		t.Errorf("begona kalit: %d", code)
	}
	if code, _ := rbacCall(t, "POST", base+"/api/v1/registers/Stock/balances", seller, map[string]any{"resources": []string{"quantity"}, "keys": []map[string]any{{"item": itemA}}}); code != http.StatusOK {
		t.Errorf("o'z kaliti: %d", code)
	}

	// Hisobotlar: faqat o'z tovari.
	report := func(token, name string) map[string]any {
		t.Helper()
		code, b := rbacCall(t, "GET", base+"/api/v1/reports/"+name, token, nil)
		if code != http.StatusOK {
			t.Fatalf("report %s: %d %v", name, code, b)
		}
		return b
	}
	for _, name := range []string{"StockByItem", "StockTurnoverByMonth"} {
		if rows := report(admin, name)["rows"].([]any); name == "StockByItem" && len(rows) != 2 {
			t.Errorf("admin %s: %d qator", name, len(rows))
		}
	}
	if rows := report(seller, "StockByItem")["rows"].([]any); len(rows) != 1 {
		t.Errorf("seller StockByItem: %d qator", len(rows))
	}
	if rows := report(nobody, "StockByItem")["rows"].([]any); len(rows) != 0 {
		t.Errorf("atributsiz StockByItem: %d qator", len(rows))
	}
	// Seller oylik hisobotda faqat o'z kirimini ko'radi: 5 (admin 12).
	sellerTotals := report(seller, "StockTurnoverByMonth")["totals"].(map[string]any)
	if sellerTotals["quantity_receipt"] != "5.000" {
		t.Errorf("seller oylik kirim jami = %v (5.000 kutilgan)", sellerTotals["quantity_receipt"])
	}

	// So'rov tili cheklangan foydalanuvchiga ochilmaydi.
	if code, _ := rbacCall(t, "POST", base+"/api/v1/query", seller, map[string]any{"query": "SELECT 1"}); code != http.StatusForbidden {
		t.Errorf("so'rov konsoli: %d", code)
	}
}

// Buxgalteriya registri RLS (2026-10-02): ExpenseAccountant — faqat 9400 guruhi (+ atributdagi qo'shimcha hisoblar).
func TestSQLite_RLS_Ledger(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLSLedger(t, testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func TestIntegration_RLS_Ledger(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLSLedger(t, testServerPostgresDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func runRLSLedger(t *testing.T, ts *httptest.Server) {
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)

	_, unit := rbacCall(t, "POST", base+"/api/v1/catalogs/Units", admin, map[string]any{"title": "dona"})
	_, item := rbacCall(t, "POST", base+"/api/v1/catalogs/Items", admin, map[string]any{"title": "A", "unit": unit["id"], "price": "10.00"})
	cp := mkCounterparty(t, base, admin, "K")
	_, accs := func() (int, []any) {
		req, _ := http.NewRequest("GET", base+"/api/v1/charts/Main", nil)
		req.Header.Set("Authorization", "Bearer "+admin)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out []any
		_ = jsonDecode(resp, &out)
		return resp.StatusCode, out
	}()
	ids := map[string]string{}
	for _, a := range accs {
		m := a.(map[string]any)
		ids[m["code"].(string)], _ = m["id"].(string)
	}
	post := func(doc string, body map[string]any) {
		t.Helper()
		code, b := rbacCall(t, "POST", base+"/api/v1/documents/"+doc, admin, body)
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", doc, code, b)
		}
		if code, b := rbacCall(t, "POST", base+"/api/v1/documents/"+doc+"/"+b["id"].(string)+"/post", admin, map[string]any{"period": "2026-01-05T09:00:00Z"}); code != http.StatusOK {
			t.Fatalf("%s post: %d %v", doc, code, b)
		}
	}
	// Dt 2910 / Kt 6010 — 94xx'ga tegmaydi; Dt 9410 / Kt 6010 va Dt 9420 / Kt 6010 — tegadi.
	post("Receipt", map[string]any{"header": map[string]any{"supplier": cp}, "sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": "2", "price": "100.00"}}}})
	post("Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": ids["9410"], "amount": "30.00", "note": "n"}, "sections": map[string]any{}})
	post("Expense", map[string]any{"header": map[string]any{"supplier": cp, "account": ids["9420"], "amount": "20.00", "note": "n"}, "sections": map[string]any{}})

	for name, attrs := range map[string]map[string]string{"acc1": nil, "acc2": {"extra_accounts": "2910"}} {
		if code, b := rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": name, "password": pw, "roles": []string{"ExpenseAccountant"}, "attrs": attrs}); code != http.StatusCreated {
			t.Fatalf("user: %d %v", code, b)
		}
	}
	list := func(token, path string) []any {
		t.Helper()
		req, _ := http.NewRequest("GET", base+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out []any
		_ = jsonDecode(resp, &out)
		return out
	}
	acc1, acc2 := rbacLogin(t, base, "acc1", pw), rbacLogin(t, base, "acc2", pw)
	if n := len(list(admin, "/api/v1/ledgers/Journal")); n != 3 {
		t.Fatalf("admin: %d provodka (3 kutilgan)", n)
	}
	if n := len(list(acc1, "/api/v1/ledgers/Journal")); n != 2 {
		t.Errorf("acc1: %d provodka (2 kutilgan: faqat 94xx)", n)
	}
	if n := len(list(acc2, "/api/v1/ledgers/Journal")); n != 3 {
		t.Errorf("acc2 (+2910 atributi): %d provodka (3 kutilgan)", n)
	}

	bal := func(token string, accounts []string, rollup bool) int {
		code, _ := rbacCall(t, "POST", base+"/api/v1/ledgers/Journal/balances", token, map[string]any{"resources": []string{"amount"}, "accounts": accounts, "rollup": rollup})
		return code
	}
	if c := bal(acc1, []string{"9410"}, false); c != http.StatusOK {
		t.Errorf("ruxsat etilgan hisob balansi: %d", c)
	}
	if c := bal(acc1, []string{"9400"}, true); c != http.StatusOK {
		t.Errorf("guruh (rollup) balansi: %d", c)
	}
	if c := bal(acc1, []string{"6010"}, false); c != http.StatusForbidden {
		t.Errorf("ruxsatsiz hisob balansi 403 bo'lishi kerak: %d", c)
	}
	// Aylanma-saldo: hisoblar ko'rsatilmasa — faqat ruxsat etilganlar.
	turn := func(token string) int {
		req, _ := http.NewRequest("POST", base+"/api/v1/ledgers/Journal/turnover", strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out []any
		_ = jsonDecode(resp, &out)
		return len(out)
	}
	if n := turn(admin); n < 4 {
		t.Fatalf("admin aylanma: %d qator", n)
	}
	if n := turn(acc1); n != 2 {
		t.Errorf("acc1 aylanma: %d qator (2 kutilgan: 9410, 9420)", n)
	}
	// Hisobot (manba AccountingRegister): faqat ko'rinadigan provodkalardan.
	code, rep := rbacCall(t, "GET", base+"/api/v1/reports/JournalByDebit", acc1, nil)
	if code != http.StatusOK || len(rep["rows"].([]any)) != 2 {
		t.Errorf("acc1 hisobot: %d %v", code, rep)
	}
}

// Maydonni yashirish (2026-10-02): ItemsClerk Items.price'ni ko'rmaydi va yoza olmaydi.
func TestSQLite_HiddenFields(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	_, unit := rbacCall(t, "POST", base+"/api/v1/catalogs/Units", admin, map[string]any{"title": "dona"})
	_, item := rbacCall(t, "POST", base+"/api/v1/catalogs/Items", admin, map[string]any{"title": "A", "unit": unit["id"], "price": "10.00"})
	rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "clerk", "password": pw, "roles": []string{"ItemsClerk"}})
	clerk := rbacLogin(t, base, "clerk", pw)

	if code, b := rbacCall(t, "GET", base+"/api/v1/catalogs/Items/"+item["id"].(string), clerk, nil); code != http.StatusOK || b["price"] != nil || b["title"] != "A" {
		t.Errorf("clerk get: %d %v (price yashirin bo'lishi kerak)", code, b)
	}
	if _, b := rbacCall(t, "GET", base+"/api/v1/catalogs/Items/"+item["id"].(string), admin, nil); b["price"] != "10.00" {
		t.Errorf("admin price: %v", b["price"])
	}
	if code, _ := rbacCall(t, "GET", base+"/api/v1/catalogs/Items/count?price=10.00", clerk, nil); code != http.StatusForbidden {
		t.Errorf("yaşirin narx böyiça sanaş: %d, kutilgan 403", code)
	}
	req, _ := http.NewRequest("GET", base+"/api/v1/catalogs/Items", nil)
	req.Header.Set("Authorization", "Bearer "+clerk)
	resp, _ := http.DefaultClient.Do(req)
	var list []map[string]any
	_ = jsonDecode(resp, &list)
	resp.Body.Close()
	if len(list) != 1 || list[0]["price"] != nil {
		t.Errorf("clerk ro'yxat: %v", list)
	}
	// Yozish: yashirin maydon — 403; boshqa maydon — o'tadi.
	if code, _ := rbacCall(t, "PUT", base+"/api/v1/catalogs/Items/"+item["id"].(string), clerk, map[string]any{"version": 1, "price": "1.00"}); code != http.StatusForbidden {
		t.Errorf("yashirin maydonni yozish: %d", code)
	}
	if code, b := rbacCall(t, "PUT", base+"/api/v1/catalogs/Items/"+item["id"].(string), clerk, map[string]any{"version": 1, "title": "B"}); code != http.StatusNoContent && code != http.StatusOK {
		t.Errorf("ochiq maydonni yozish: %d %v", code, b)
	}
	// /metadata: price yo'q.
	_, meta := rbacCall(t, "GET", base+"/api/v1/metadata", clerk, nil)
	for _, c := range meta["catalogs"].([]any) {
		m := c.(map[string]any)
		if m["name"] != "Items" {
			continue
		}
		for _, f := range m["fields"].([]any) {
			if f.(map[string]any)["name"] == "price" {
				t.Error("metadata'da price ko'rinmasligi kerak")
			}
		}
	}
	// So'rov konsoli berilmaydi.
	if code, _ := rbacCall(t, "POST", base+"/api/v1/query", clerk, map[string]any{"query": "SELECT 1"}); code != http.StatusForbidden {
		t.Errorf("konsol: %d", code)
	}
}

// Buxgalteriya registri RLS, subkonto bo'yicha (2026-10-02): CounterpartyAccountant faqat o'z kontragenti provodkalarini ko'radi.
func TestSQLite_RLS_LedgerSubconto(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLSLedgerSubconto(t, testServerSQLiteDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func TestIntegration_RLS_LedgerSubconto(t *testing.T) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	runRLSLedgerSubconto(t, testServerPostgresDemoWith(t, nil, func(s *Server) { s.AuthPath = authPath }))
}

func runRLSLedgerSubconto(t *testing.T, ts *httptest.Server) {
	base := ts.URL
	const pw = "correct-horse-1"
	rbacCall(t, "POST", base+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw})
	admin := rbacLogin(t, base, "boss", pw)
	cpA, cpB := mkCounterparty(t, base, admin, "A"), mkCounterparty(t, base, admin, "B")
	_, accs := rbacCallArr(t, base+"/api/v1/charts/Main", admin)
	var acc9410 string
	for _, a := range accs {
		if m := a.(map[string]any); m["code"] == "9410" {
			acc9410 = m["id"].(string)
		}
	}
	for _, cp := range []string{cpA, cpB, cpB} {
		code, d := rbacCall(t, "POST", base+"/api/v1/documents/Expense", admin, map[string]any{"header": map[string]any{"supplier": cp, "account": acc9410, "amount": "10.00", "note": "n"}, "sections": map[string]any{}})
		if code != http.StatusCreated {
			t.Fatalf("expense: %d %v", code, d)
		}
		if code, b := rbacCall(t, "POST", base+"/api/v1/documents/Expense/"+d["id"].(string)+"/post", admin, map[string]any{"period": "2026-01-05T09:00:00Z"}); code != http.StatusOK {
			t.Fatalf("post: %d %v", code, b)
		}
	}
	rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "accA", "password": pw, "roles": []string{"CounterpartyAccountant"}, "attrs": map[string]string{"customer": cpA}})
	rbacCall(t, "POST", base+"/api/v1/users", admin, map[string]any{"name": "nobody", "password": pw, "roles": []string{"CounterpartyAccountant"}})
	a, n := rbacLogin(t, base, "accA", pw), rbacLogin(t, base, "nobody", pw)

	count := func(token string) int {
		_, rows := rbacCallArr(t, base+"/api/v1/ledgers/Journal", token)
		return len(rows)
	}
	if got := count(admin); got != 3 {
		t.Fatalf("admin: %d", got)
	}
	if got := count(a); got != 1 {
		t.Errorf("accA: %d provodka (1 kutilgan)", got)
	}
	if got := count(n); got != 0 {
		t.Errorf("atributsiz: %d (0 kutilgan)", got)
	}
	// Hisob balansi — 403; aylanma subkonto filtri bilan.
	if code, _ := rbacCall(t, "POST", base+"/api/v1/ledgers/Journal/balances", a, map[string]any{"resources": []string{"amount"}, "accounts": []string{"9410"}}); code != http.StatusForbidden {
		t.Errorf("balans: %d", code)
	}
	turn := func(token string, body map[string]any) int {
		code, rows := rbacCallArrPost(t, base+"/api/v1/ledgers/Journal/turnover", token, body)
		if code != http.StatusOK {
			t.Fatalf("turnover: %d", code)
		}
		return len(rows)
	}
	if got := turn(a, map[string]any{"by": []string{"Counterparties"}}); got != 1 { // faqat 6010 yarmi (kredit subkonto = A); 9410 subkontosiz
		t.Errorf("accA aylanma: %d qator (1 kutilgan)", got)
	}
	if got := turn(a, map[string]any{"by": []string{"Counterparties"}, "subconto": map[string]string{"Counterparties": cpB}}); got != 0 {
		t.Errorf("begona subkonto filtri: %d (0 kutilgan)", got)
	}
	if got := turn(admin, map[string]any{"by": []string{"Counterparties"}}); got != 3 { // 6010/A, 6010/B, 9410
		t.Errorf("admin aylanma: %d", got)
	}
	// Hisobot (manba Journal): faqat ko'rinadigan provodka.
	code, rep := rbacCall(t, "GET", base+"/api/v1/reports/JournalByDebit", a, nil)
	if code != http.StatusOK || len(rep["rows"].([]any)) != 1 {
		t.Errorf("hisobot: %d %v", code, rep)
	}
}

func rbacCallArr(t *testing.T, url, token string) (int, []any) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out []any
	_ = jsonDecode(resp, &out)
	return resp.StatusCode, out
}

func rbacCallArrPost(t *testing.T, url, token string, body map[string]any) (int, []any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out []any
	_ = jsonDecode(resp, &out)
	return resp.StatusCode, out
}
