package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Перерасчет (2026-10-02): Salary (prorate) siqib chiqarilganda tuzatish yozuvi; idempotent; qaytarilganda teskari tuzatish; yetim tozalash.

func TestSQLite_CalcRecalculate(t *testing.T) { runCalcRecalculate(t, testServerSQLiteDemo(t, nil)) }

func TestIntegration_CalcRecalculate(t *testing.T) {
	runCalcRecalculate(t, testServerPostgresDemo(t, nil))
}

func runCalcRecalculate(t *testing.T, ts *httptest.Server) {
	_, emp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Employees", map[string]any{"title": "Ali"})
	accrue := func(typ, from, to, amount string) string {
		t.Helper()
		resp, d := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Accrual", map[string]any{
			"header": map[string]any{"employee": emp["id"], "calc_type": typ, "date_from": from, "date_to": to, "amount": amount}, "sections": map[string]any{},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("accrual: %d %v", resp.StatusCode, d)
		}
		id := d["id"].(string)
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Accrual/"+id+"/post", map[string]any{"period": "2026-11-01T09:00:00Z"}); resp.StatusCode != http.StatusOK {
			t.Fatalf("post: %d %v", resp.StatusCode, b)
		}
		return id
	}
	salary := accrue("Salary", "2026-10-01T00:00:00Z", "2026-10-31T00:00:00Z", "5000000.00")
	sick := accrue("SickLeave", "2026-10-10T00:00:00Z", "2026-10-15T00:00:00Z", "600000.00")

	base := ts.URL + "/api/v1/calc-registers/Payroll"
	recalc := func() map[string]any {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, base+"/recalculate", map[string]any{"registration_period": "2026-11-02T00:00:00Z"})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("recalculate: %d %v", resp.StatusCode, b)
		}
		return b
	}
	total := func() string {
		_, sums := doJSONArray(t, http.MethodGet, base+"/base?by=employee&resources=amount", nil)
		if len(sums) != 1 {
			return "yo'q"
		}
		return sums[0]["resources"].(map[string]any)["amount"].(string)
	}
	if got := total(); got != "5600000.00" {
		t.Fatalf("recalc'dan oldin yig'indi: %s", got)
	}

	// 25/30 kun haqiqiy: 5 000 000.00 * 25/30 = 4 166 666.67 -> tuzatish -833 333.33.
	res := recalc()
	if res["created"] != float64(1) {
		t.Fatalf("1-recalc: %v", res)
	}
	corr := res["corrections"].([]any)[0].(map[string]any)
	if corr["source_id"] == nil || corr["calculation_type"] != "Salary" || corr["delta"].(map[string]any)["amount"] != "-833333.33" {
		t.Errorf("tuzatish: %v", corr)
	}
	if got := total(); got != "4766666.67" { // oklad 4 166 666.67 + kasallik 600 000.00
		t.Errorf("recalc'dan keyin yig'indi: %s", got)
	}
	// Idempotent.
	if res := recalc(); res["created"] != float64(0) {
		t.Errorf("2-recalc: %v", res)
	}
	// Tuzatish yozuvi ro'yxatda: recorder_type=recalc, source_id bilan, manfiy.
	_, rows := doJSONArray(t, http.MethodGet, base+"?recorder_type=recalc", nil)
	if len(rows) != 1 || rows[0]["source_id"] != corr["source_id"] || rows[0]["amount"] != "-833333.33" {
		t.Errorf("tuzatish qatori: %v", rows)
	}

	// Siqib chiqaruvchi bekor qilindi -> teskari tuzatish, yig'indi to'liq oklad.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Accrual/"+sick+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost: %d %v", resp.StatusCode, b)
	}
	res = recalc()
	if res["created"] != float64(1) || res["corrections"].([]any)[0].(map[string]any)["delta"].(map[string]any)["amount"] != "833333.33" {
		t.Fatalf("teskari tuzatish: %v", res)
	}
	if got := total(); got != "5000000.00" {
		t.Errorf("yig'indi: %s (5000000.00 kutilgan)", got)
	}

	// Oklad hujjati bekor qilindi -> uning tuzatişlari şu bekor qiliş bilan birga öçadi (tekşiruv №12, 2026-12-20;
	// avval keyingi qayta hisoblaşgaça "yetim" bölib qolib, yig'indini buzardi).
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Accrual/"+salary+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost: %d %v", resp.StatusCode, b)
	}
	if _, rows = doJSONArray(t, http.MethodGet, base, nil); len(rows) != 0 {
		t.Errorf("hamma yozuv ketishi kerak: %d", len(rows))
	}
	if res = recalc(); res["orphans_removed"] != float64(0) || res["created"] != float64(0) {
		t.Errorf("yetimlar: %v", res)
	}
	// Noto'g'ri sana / noma'lum registr.
	if resp, _ := doJSON(t, http.MethodPost, base+"/recalculate", map[string]any{"from": "kecha"}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri sana: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/calc-registers/Yoq/recalculate", map[string]any{}); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum: %d", resp.StatusCode)
	}
}
