package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Aylanma-saldo subconto kesimida (2026-09-19) — demo sxema, ikkala backend.

func TestSQLite_LedgerTurnover(t *testing.T) { runLedgerTurnover(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_LedgerTurnover(t *testing.T) {
	runLedgerTurnover(t, testServerPostgresDemo(t, fixedNow))
}

func runLedgerTurnover(t *testing.T, ts *httptest.Server) {
	resp, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("unit: %d %v", resp.StatusCode, unit)
	}
	resp, item := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": "Daftar", "unit": unit["id"], "price": "1000.00"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("item: %d %v", resp.StatusCode, item)
	}
	s1 := demoCounterparty(t, ts, "Yetkazuvchi 1")
	s2 := demoCounterparty(t, ts, "Yetkazuvchi 2")

	receipt := func(supplier, qty, period string) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{
			"header": map[string]any{"supplier": supplier},
			"sections": map[string]any{"rows": []map[string]any{
				{"item": item["id"], "quantity": qty, "price": "1000.00"},
			}},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("Receipt: %d %v", resp.StatusCode, body)
		}
		resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/"+body["id"].(string)+"/post", map[string]any{"period": period})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("post: %d %v", resp.StatusCode, body)
		}
	}
	receipt(s1, "10", "2026-09-01T09:00:00Z") // 10 000
	receipt(s2, "5", "2026-10-05T09:00:00Z")  // 5 000
	receipt(s1, "2", "2026-10-10T09:00:00Z")  // 2 000

	turnover := func(body map[string]any) (int, []map[string]any) {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/Journal/turnover", body)
		return resp.StatusCode, rows
	}
	val := func(row map[string]any, group string) string {
		m, _ := row[group].(map[string]any)
		s, _ := m["amount"].(string)
		return trimDec(s)
	}

	// 6010 (ta'minotchilar bilan hisob-kitob) — kontragent kesimida, oktyabr uchun.
	code, rows := turnover(map[string]any{
		"accounts": []string{"6010"}, "by": []string{"Counterparties"},
		"from": "2026-10-01T00:00:00Z", "to": "2026-10-31T23:59:59Z",
	})
	if code != http.StatusOK || len(rows) != 2 {
		t.Fatalf("kontragent kesimi: %d %v", code, rows)
	}
	bySupplier := map[string]map[string]any{}
	for _, r := range rows {
		sub, _ := r["subconto"].(map[string]any)
		bySupplier[sub["Counterparties"].(string)] = r
	}
	for _, c := range []struct {
		id                          string
		opening, debit, credit, end string
	}{
		{s1, "-10000", "0", "2000", "-12000"},
		{s2, "0", "0", "5000", "-5000"},
	} {
		r := bySupplier[c.id]
		if r == nil {
			t.Fatalf("%s qatori yo'q: %v", c.id, rows)
		}
		if got := [4]string{val(r, "opening"), val(r, "debit"), val(r, "credit"), val(r, "closing")}; got != [4]string{c.opening, c.debit, c.credit, c.end} {
			t.Errorf("%s: opening/debit/credit/closing = %v, kutilgan %v", c.id, got, [4]string{c.opening, c.debit, c.credit, c.end})
		}
	}

	// Subconto filtri: faqat 1-ta'minotchi, davr cheklovisiz.
	code, rows = turnover(map[string]any{"accounts": []string{"6010"}, "by": []string{"Counterparties"}, "subconto": map[string]string{"Counterparties": s1}})
	if code != http.StatusOK || len(rows) != 1 || val(rows[0], "closing") != "-12000" {
		t.Errorf("filtr: %d %v", code, rows)
	}

	// Sahifalash: limit=1 -> 1 qator; offset=1 -> ikkinchisi; farqli kontragentlar.
	_, p1 := turnover(map[string]any{"accounts": []string{"6010"}, "by": []string{"Counterparties"}, "limit": 1})
	_, p2 := turnover(map[string]any{"accounts": []string{"6010"}, "by": []string{"Counterparties"}, "limit": 1, "offset": 1})
	if len(p1) != 1 || len(p2) != 1 || p1[0]["subconto"].(map[string]any)["Counterparties"] == p2[0]["subconto"].(map[string]any)["Counterparties"] {
		t.Errorf("sahifalash: %v | %v", p1, p2)
	}

	// Tovar kesimida 2910 (Items subconto): bitta qator, debet 17 000.
	code, rows = turnover(map[string]any{"accounts": []string{"2910"}, "by": []string{"Items"}})
	if code != http.StatusOK || len(rows) != 1 || val(rows[0], "debit") != "17000" || val(rows[0], "closing") != "17000" {
		t.Errorf("tovar kesimi: %d %v", code, rows)
	}

	// Xatolar: noma'lum subconto turi, noma'lum hisob, noto'g'ri sana.
	for name, body := range map[string]map[string]any{
		"noma'lum subconto": {"by": []string{"Nope"}},
		"noma'lum hisob":    {"accounts": []string{"0000"}},
		"noto'g'ri sana":    {"from": "kecha"},
		"manfiy limit":      {"limit": -1},
	} {
		if code, _ := turnover(body); code != http.StatusBadRequest {
			t.Errorf("%s: status=%d, kutilgan 400", name, code)
		}
	}
}
