package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Hisoblanadigan ko'rsatkichlar (2026-12-01): Savdo ProfitByCustomer — marja va rentabellik %.

func TestSQLite_ReportCalculated(t *testing.T) { runReportCalculated(t, testServerSQLiteSavdo(t)) }
func TestIntegration_ReportCalculated(t *testing.T) {
	runReportCalculated(t, testServerPostgresSavdo(t))
}

func runReportCalculated(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)
	e.mustPost("Purchase", e.doc("Purchase", "5", "100.00"), "2026-01-05T09:00:00Z")
	e.mustPost("Sale", e.doc("Sale", "3", "150.00"), "2026-01-10T09:00:00Z")

	resp, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/ProfitByCustomer", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %v", resp.StatusCode, b)
	}
	rows := reportRows(t, b)
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	c := rows[0]["cells"].(map[string]any)
	if c["margin"] != "150.00" || c["margin_pct"] != "33.3" {
		t.Errorf("qator = %v", c)
	}
	tot := b["totals"].(map[string]any)
	if tot["margin"] != "150.00" || tot["margin_pct"] != "33.3" {
		t.Errorf("jami = %v", tot)
	}
	cols := map[string]bool{}
	for _, col := range b["columns"].([]any) {
		cols[col.(map[string]any)["name"].(string)] = true
	}
	if !cols["margin"] || !cols["margin_pct"] {
		t.Errorf("ustunlar = %v", b["columns"])
	}
	// Variant: faqat miqdor yig'ilsa — ko'rsatkichlar (revenue/cost kerak) tushib qoladi, xato emas.
	resp, b = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/ProfitByCustomer?_group=customer&_totals=quantity", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("variant: %d %v", resp.StatusCode, b)
	}
	if c := reportRows(t, b)[0]["cells"].(map[string]any); c["margin"] != nil {
		t.Errorf("variantda margin qolmasligi kerak: %v", c)
	}
}
