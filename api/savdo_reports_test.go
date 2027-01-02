package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// "Savdo" 5-bosqich (2026-12-01): hisobotlar, o'rnatilgan sana parametrlari, summa tekshiruvi.

func TestBuiltinDateParam(t *testing.T) {
	now := time.Date(2026, 8, 17, 14, 5, 9, 0, time.Local)
	cases := map[string]string{
		"Now":            "2026-08-17T14:05:09Z",
		"Today":          "2026-08-17T00:00:00Z",
		"MonthStart":     "2026-08-01T00:00:00Z",
		"NextMonthStart": "2026-09-01T00:00:00Z",
		"QuarterStart":   "2026-07-01T00:00:00Z",
		"YearStart":      "2026-01-01T00:00:00Z",
		"From":           "2026-08-01T00:00:00Z", // davr boshi (2026-12-01)
		"To":             "2026-09-01T00:00:00Z",
		"Other":          "",
	}
	for name, want := range cases {
		if got := builtinDateParam(name, now); got != want {
			t.Errorf("%s = %q, kutilgan %q", name, got, want)
		}
	}
	// Dekabr -> keyingi oy yangi yilda.
	if got := builtinDateParam("NextMonthStart", time.Date(2026, 12, 31, 23, 0, 0, 0, time.Local)); got != "2027-01-01T00:00:00Z" {
		t.Errorf("dekabr NextMonthStart = %s", got)
	}
}

func TestSQLite_Savdo_Reports(t *testing.T)      { runSavdoReports(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Savdo_Reports(t *testing.T) { runSavdoReports(t, testServerPostgresSavdo(t)) }

func runSavdoReports(t *testing.T, ts *httptest.Server) {
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	unit := mk("Units", map[string]any{"title": "dona"})
	item := mk("Items", map[string]any{"title": "Daftar", "sku": "D", "unit": unit})
	wh := mk("Warehouses", map[string]any{"title": "Ombor"})
	sup := mk("Counterparties", map[string]any{"title": "Ta'minotchi", "tin": "100000001"})
	cus := mk("Counterparties", map[string]any{"title": "Xaridor", "tin": "100000002"})
	kassa := mk("CashAccounts", map[string]any{"title": "Kassa", "kind": "cash"})
	fromCus := mk("CashFlowItems", map[string]any{"title": "Tushum", "kind": "settlements"})

	doc := func(name string, header map[string]any, qty, price, amount string) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+name, map[string]any{"header": header,
			"sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty, "price": price, "amount": amount}}}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", name, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	post := func(name, id, period string) (int, map[string]any) {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+name+"/"+id+"/post", map[string]any{"period": period})
		return resp.StatusCode, got
	}
	now := time.Now()
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 1, 0, time.UTC).Format(time.RFC3339) // "hozir"dan oldin bo'lishi shart (Balance(&Now))
	lastYear := time.Date(now.Year()-1, 3, 5, 10, 0, 0, 0, time.UTC).Format(time.RFC3339)

	if code, b := post("Purchase", doc("Purchase", map[string]any{"supplier": sup, "warehouse": wh}, "10", "100.00", "1000.00"), lastYear); code != http.StatusOK {
		t.Fatalf("Purchase: %d %v", code, b)
	}
	// O'tgan yilgi sotuv (oy KPI'siga kirmaydi) va shu oydagi sotuv.
	if code, b := post("Sale", doc("Sale", map[string]any{"customer": cus, "warehouse": wh}, "2", "150.00", "300.00"), lastYear); code != http.StatusOK {
		t.Fatalf("Sale 1: %d %v", code, b)
	}
	if code, b := post("Sale", doc("Sale", map[string]any{"customer": cus, "warehouse": wh}, "4", "125.00", "500.00"), thisMonth); code != http.StatusOK {
		t.Fatalf("Sale 2: %d %v", code, b)
	}
	// Summa miqdor x narxga teng emas — rad.
	bad := doc("Sale", map[string]any{"customer": cus, "warehouse": wh}, "1", "125.00", "130.00")
	if code, b := post("Sale", bad, thisMonth); code != http.StatusUnprocessableEntity || !strings.Contains(b["error"].(string), "Сумма в строке") {
		t.Errorf("noto'g'ri summa: 422 kutilgandi, %d %v", code, b)
	}
	cin := mustCreate(t, ts, "CashIn", map[string]any{"cash_account": kassa, "counterparty": cus, "flow_item": fromCus, "amount": "300.00"})
	if code, b := post("CashIn", cin, thisMonth); code != http.StatusOK {
		t.Fatalf("CashIn: %d %v", code, b)
	}

	report := func(name, qs string) map[string]any {
		t.Helper()
		resp, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/"+name+qs, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", name, resp.StatusCode, got)
		}
		return got
	}
	cell := func(rep map[string]any, row int, col string) string {
		rows := rep["rows"].([]any)
		if row >= len(rows) {
			return "<qator yo'q>"
		}
		v := rows[row].(map[string]any)["cells"].(map[string]any)[col]
		s, _ := v.(string)
		return trimDec(s)
	}
	// Shu oy: tushum 500, tannarx 4 x 100 = 400, foyda 100, rentabellik 20%.
	if v := cell(report("KpiRevenueMonth", ""), 0, "total"); v != "500" {
		t.Errorf("oy tushumi = %s", v)
	}
	if v := cell(report("KpiProfitMonth", ""), 0, "total"); v != "100" {
		t.Errorf("oy foydasi = %s", v)
	}
	if v := cell(report("KpiMarginMonth", ""), 0, "total"); v != "20" {
		t.Errorf("rentabellik = %s", v)
	}
	// Butun davr: tushum 800.
	if v := cell(report("KpiRevenue", ""), 0, "total"); v != "800" {
		t.Errorf("jami tushum = %s", v)
	}
	// Tovarlar bo'yicha foyda — davr parametrlari bilan (o'tgan yil sotuvi kirmaydi).
	from := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	to := time.Date(now.Year()+1, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	pbi := report("ProfitByItem", "?From="+from+"&To="+to)
	if cell(pbi, 0, "quantity") != "4" || cell(pbi, 0, "profit") != "100" {
		t.Errorf("ProfitByItem = %v", pbi["rows"])
	}
	// Qarzlar: xaridor 800 - 300 = 500 bizga, ta'minotchiga 1000 biz.
	debts := report("Debts", "")
	got := map[string]string{}
	for i := range debts["rows"].([]any) {
		got[cell(debts, i, "receivable")+"/"+cell(debts, i, "payable")] = "+"
	}
	if got["500/0"] == "" || got["0/1000"] == "" {
		t.Errorf("Debts = %v", debts["rows"])
	}
	cf := report("CashFlowByItem", "?From="+from+"&To="+to)
	if cell(cf, 0, "amount_in") != "300" {
		t.Errorf("CashFlowByItem = %v", cf["rows"])
	}
	if rows := report("SalesByMonth", "")["rows"].([]any); len(rows) != 2 {
		t.Errorf("SalesByMonth: %d qator, kutilgan 2", len(rows))
	}
	top := report("TopCustomers", "")
	if v := cell(top, 0, "revenue"); v != "800" {
		t.Errorf("TopCustomers = %s", v)
	}
	// So'rov hisobotidagi havola ustuni ref bo'lib keladi (UI nomini ko'rsatadi).
	if c := top["columns"].([]any)[0].(map[string]any); c["type"] != "ref" || c["ref_name"] != "Counterparties" {
		t.Errorf("TopCustomers customer ustuni = %v", c)
	}

	// /metadata: sana parametrlari standart qiymat bilan, bosma shaklda totals.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	found := false
	for _, r := range meta["reports"].([]any) {
		rm := r.(map[string]any)
		if rm["name"] != "ProfitByItem" {
			continue
		}
		for _, f := range rm["filters"].([]any) {
			if fm := f.(map[string]any); fm["name"] == "From" {
				// From — 2026-12-01 dan o'rnatilgan: standart — joriy oy boshi, nomi tarjima qilingan.
				syn, _ := fm["synonyms"].(map[string]any)
				found = fm["default"] != nil && syn["ru"] == "Период с"
			}
		}
	}
	if !found {
		t.Errorf("ProfitByItem filtrlari: %v", meta["reports"])
	}
}

func mustCreate(t *testing.T, ts *httptest.Server, doc string, header map[string]any) string {
	t.Helper()
	resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, map[string]any{"header": header})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("%s: %d %v", doc, resp.StatusCode, got)
	}
	return got["id"].(string)
}
