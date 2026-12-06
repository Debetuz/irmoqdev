package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

func TestSQLite_Hosting_AccountingAndMonitoring(t *testing.T) {
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "hosting"))
	if err != nil {
		t.Fatalf("hosting sxema: %v", err)
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "hosting.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := eng.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(reg, eng)
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)

	mkCat := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	mkAndPostDoc := func(doc string, body map[string]any) {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s create: %d %v", doc, resp.StatusCode, got)
		}
		id := got["id"].(string)
		resp, got = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/post", map[string]any{"period": body["date"]})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", doc, resp.StatusCode, got)
		}
	}

	compID := mkCat("Companies", map[string]any{"title": "FINSOFT-1", "tin": "123456789"})
	cashID := mkCat("CashAccounts", map[string]any{"title": "Asosiy bank", "company": compID, "kind": "bank"})
	srvID := mkCat("Servers", map[string]any{
		"title": "SRV-01", "ip_address": "10.0.0.1", "provider": "UzCloud",
		"cpu_cores": "16", "ram_gb": "64", "disk_gb": "1000",
		"monthly_cost": "700000.00", "max_databases": "20", "is_working": true,
	})
	clID := mkCat("Clients", map[string]any{"title": "Mijoz MChJ", "tin": "987654321"})
	dbID := mkCat("Databases", map[string]any{
		"title": "Buxgalteriya-Mijoz", "client": clID, "server": srvID,
		"monthly_fee": "150000.00", "paid_until": "2027-12-01T00:00:00Z", "is_working": true,
	})

	// 12 oylik avans to'lov: 1 800 000 so'm
	mkAndPostDoc("ClientPayment", map[string]any{
		"date": "2026-12-01T10:00:00Z",
		"header": map[string]any{
			"company": compID, "cash_account": cashID, "client": clID,
			"database": dbID, "months": "12", "amount": "1800000.00",
		},
	})
	// 1 oylik xizmat tan olish: 150 000 so'm -> avans qoldig'i 1 650 000 so'm
	mkAndPostDoc("MonthlyAccrual", map[string]any{
		"date":   "2026-12-31T18:00:00Z",
		"header": map[string]any{"comment": "Dekabr 2026"},
		"sections": map[string]any{
			"rows": []map[string]any{{"database": dbID, "amount": "150000.00"}},
		},
	})
	// Server arendasi: 700 000 so'm
	mkAndPostDoc("ServerExpense", map[string]any{
		"date":   "2026-12-31T19:00:00Z",
		"header": map[string]any{"company": compID, "cash_account": cashID},
		"sections": map[string]any{
			"rows": []map[string]any{{"server": srvID, "amount": "700000.00"}},
		},
	})

	// Avans qoldig'ini tekshirish: 1 800 000 - 150 000 = 1 650 000
	resp, advRows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/ClientAdvances/balances?hide_zero=true", nil)
	if resp.StatusCode != http.StatusOK || len(advRows) != 1 {
		t.Fatalf("ClientAdvances: %d %v", resp.StatusCode, advRows)
	}
	bal := advRows[0]["resources"].(map[string]any)["amount"].(string)
	if !decimal.RequireFromString(bal).Equal(decimal.RequireFromString("1650000")) {
		t.Fatalf("Avans qoldig'i = %q, kutilgan 1650000", bal)
	}

	// Monitoring HTTP-servis: POST /hs/Monitor/heartbeat
	resp, hb := doJSON(t, http.MethodPost, ts.URL+"/hs/Monitor/heartbeat", map[string]any{
		"server_title": "SRV-01", "cpu_pct": "42.5", "ram_pct": "68.0",
		"disk_pct": "55.0", "active_sessions": 18, "response_ms": 12,
	})
	if resp.StatusCode != http.StatusOK || hb["status"] != "online" {
		t.Fatalf("Monitor heartbeat: %d %v", resp.StatusCode, hb)
	}

	// Hisobotlarni tekshirish
	for _, rep := range []string{
		"ServerProfitability?BeginOfPeriod=2026-12-01T00:00:00Z&EndOfPeriod=2026-12-31T23:59:59Z",
		"ExpiringDatabases",
		"ClientAdvancesReport?Now=2027-01-01T00:00:00Z",
		"ServerHealth?Now=2027-01-01T00:00:00Z",
	} {
		r, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/"+rep, nil)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("report %s: %d %v", rep, r.StatusCode, b)
		}
	}
}
