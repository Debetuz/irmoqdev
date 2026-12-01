package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Hisob-kitob registri (CalculationRegister, 2026-10-02): Accrual hujjati Payroll'ga yozadi; siqib chiqarish,
// bazaviy yig'indi, formula, Unpost.

func TestSQLite_CalcRegister(t *testing.T) { runCalcRegister(t, testServerSQLiteDemo(t, nil)) }

func TestIntegration_CalcRegister(t *testing.T) { runCalcRegister(t, testServerPostgresDemo(t, nil)) }

func runCalcRegister(t *testing.T, ts *httptest.Server) {
	_, emp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Employees", map[string]any{"title": "Ali"})
	_, emp2 := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Employees", map[string]any{"title": "Vali"})
	accrue := func(e map[string]any, typ, from, to, amount string) string {
		t.Helper()
		resp, d := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Accrual", map[string]any{
			"header":   map[string]any{"employee": e["id"], "calc_type": typ, "date_from": from, "date_to": to, "amount": amount},
			"sections": map[string]any{},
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
	accrue(emp, "Salary", "2026-10-01T00:00:00Z", "2026-10-31T00:00:00Z", "5000000.00")
	sick := accrue(emp, "SickLeave", "2026-10-10T00:00:00Z", "2026-10-15T00:00:00Z", "600000.00")
	accrue(emp2, "Salary", "2026-10-01T00:00:00Z", "2026-10-31T00:00:00Z", "4000000.00") // boshqa xodim — siqilmaydi

	base := ts.URL + "/api/v1/calc-registers/Payroll"
	_, rows := doJSONArray(t, http.MethodGet, base, nil)
	if len(rows) != 3 {
		t.Fatalf("yozuvlar: %d", len(rows))
	}

	// Siqib chiqarish: Ali oklad'i [1..10] va [15..31]; kasallik to'liq; Vali oklad'i butun.
	_, eff := doJSONArray(t, http.MethodGet, base+"/effective", nil)
	if len(eff) != 3 {
		t.Fatalf("effective: %d", len(eff))
	}
	segments := map[string]int{}
	for _, r := range eff {
		key := r["calculation_type"].(string) + "/" + r["employee"].(string)
		segments[key] = len(r["actual"].([]any))
	}
	if segments["Salary/"+emp["id"].(string)] != 2 || segments["SickLeave/"+emp["id"].(string)] != 1 || segments["Salary/"+emp2["id"].(string)] != 1 {
		t.Errorf("segmentlar: %v", segments)
	}
	for _, r := range eff {
		if r["calculation_type"] == "Salary" && r["employee"] == emp["id"] {
			a := r["actual"].([]any)
			first, last := a[0].(map[string]any), a[1].(map[string]any)
			if first["end"] != "2026-10-10T00:00:00Z" || last["start"] != "2026-10-15T00:00:00Z" {
				t.Errorf("Ali oklad'i bo'laklari: %v", a)
			}
		}
	}
	// Davr filtri: faqat 16-oktabrdan keyingi — kasallik chiqmaydi.
	_, eff = doJSONArray(t, http.MethodGet, base+"/effective?from=2026-10-20T00:00:00Z", nil)
	for _, r := range eff {
		if r["calculation_type"] == "SickLeave" {
			t.Errorf("from filtri kasallikni chiqarmasligi kerak")
		}
	}
	// Perерасчет ko'rinishi: kasallik 1-noyabrda kiritilgan; undan oldingi vaqtda siqib chiqarish yo'q.
	_, eff = doJSONArray(t, http.MethodGet, base+"/effective?registered_before=2026-10-31T00:00:00Z", nil)
	if len(eff) != 0 {
		t.Errorf("registered_before 31-oktabr: %d yozuv (hammasi 1-noyabrda ro'yxatga olingan)", len(eff))
	}

	// Bazaviy yig'indi xodim bo'yicha: Ali = oklad 5000000.00 + kasallik 600000.00 (ikkalasi ham to'liq siqilmagan).
	_, sums := doJSONArray(t, http.MethodGet, base+"/base?by=employee&resources=amount", nil)
	got := map[string]string{}
	for _, g := range sums {
		got[g["key"].(map[string]any)["employee"].(string)] = g["resources"].(map[string]any)["amount"].(string)
	}
	if got[emp["id"].(string)] != "5600000.00" || got[emp2["id"].(string)] != "4000000.00" {
		t.Errorf("base yig'indilar: %v", got)
	}
	_, sums = doJSONArray(t, http.MethodGet, base+"/base?by=employee&calculation_types=SickLeave&resources=amount", nil)
	if len(sums) != 1 || sums[0]["resources"].(map[string]any)["amount"] != "600000.00" {
		t.Errorf("tur filtri: %v", sums)
	}

	// Formula (Overtime): 10 * 20000.00 * 1.5 = 300000.000 -> resurs shkalasiga mos.
	resp, ev := doJSON(t, http.MethodPost, base+"/evaluate", map[string]any{"calculation_type": "Overtime", "input": map[string]any{"hours": "10", "rate": "20000.00"}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("evaluate: %d %v", resp.StatusCode, ev)
	}
	if r := ev["result"].(map[string]any); r["amount"] != "300000" && r["amount"] != "300000.00" {
		t.Errorf("formula natijasi: %v", ev["result"])
	}
	if resp, _ := doJSON(t, http.MethodPost, base+"/evaluate", map[string]any{"calculation_type": "Salary", "input": map[string]any{}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("formulasiz tur: %d", resp.StatusCode)
	}

	// Unpost kasallikni o'chiradi — oklad to'liq qaytadi.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Accrual/"+sick+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost: %d %v", resp.StatusCode, b)
	}
	_, eff = doJSONArray(t, http.MethodGet, base+"/effective", nil)
	if len(eff) != 2 {
		t.Fatalf("unpost'dan keyin: %d", len(eff))
	}
	for _, r := range eff {
		if len(r["actual"].([]any)) != 1 {
			t.Errorf("siqish qolmasligi kerak: %v", r["actual"])
		}
	}
	// Noto'g'ri so'rovlar.
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/calc-registers/Yoq", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodGet, base+"/effective?from=kecha", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri sana: %d", resp.StatusCode)
	}
	_ = time.Now
}
