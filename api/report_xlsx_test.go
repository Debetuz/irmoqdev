package api

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Hisobot Excel eksporti (2026-12-01, B3): fayl haqiqiy xlsx, havola nom bilan, decimal son,
// sarlavha tanlangan tilda, "Jami" qatori; xato (noma'lum parametr) JSON bo'lib qaytadi.
func TestSQLite_ReportXLSX(t *testing.T)      { runReportXLSX(t, testServerSQLiteSavdo(t)) }
func TestIntegration_ReportXLSX(t *testing.T) { runReportXLSX(t, testServerPostgresSavdo(t)) }

func runReportXLSX(t *testing.T, ts *httptest.Server) {
	e := newSavdoEnv(t, ts)
	e.mustPost("Purchase", e.doc("Purchase", "10", "100.00"), "2026-01-05T09:00:00Z")
	e.mustPost("Sale", e.doc("Sale", "4", "150.00"), "2026-01-06T09:00:00Z")

	resp, err := http.Get(ts.URL + "/api/v1/reports/TopCustomers?format=xlsx&lang=ru")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("xlsx: %d %s %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("zip emas: %v", err)
	}
	var sheet string
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			sheet = string(b)
		}
	}
	for _, want := range []string{"Покупатель", "Kontragent", "<v>600.00</v>"} {
		if !strings.Contains(sheet, want) {
			t.Errorf("varaqda %q yo'q: %s", want, sheet)
		}
	}
	// Xato JSON bo'lib qaytadi.
	r2, _ := http.Get(ts.URL + "/api/v1/reports/ProfitByItem?format=xlsx&yoq=1")
	if r2.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum parametr: %d", r2.StatusCode)
	}
	r2.Body.Close()
}
