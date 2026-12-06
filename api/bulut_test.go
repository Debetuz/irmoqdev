package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

func TestSQLite_Bulut_SubscriptionsAndMonitoring(t *testing.T) {
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "bulut"))
	if err != nil {
		t.Fatalf("bulut sxema: %v", err)
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "bulut.db"))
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

	srvID := mkCat("Servers", map[string]any{
		"title": "Curie1", "ip_address": "80.93.187.126", "provider": "UzCloud",
		"monthly_cost": "700000.00", "cpu_cores": "16", "ram_gb": "64", "disk_gb": "1000",
		"is_active": true,
	})
	clID := mkCat("Clients", map[string]any{
		"title": "TERMO PROF MChJ", "phone": "+998901234567", "anydesk": "123456789",
	})
	cloudID := mkCat("Clouds", map[string]any{
		"owner": clID, "title": "TERMO PROF (1 + 1)", "baza_nomi": "termo_prof",
		"server": srvID, "main_sessions": "1", "extra_sessions": "1",
	})

	// 12 oylik obuna: 3 345 600 so'm -> oylik MRR 278 800 so'm.
	mkAndPostDoc("Subscription", map[string]any{
		"date": "2026-12-01T10:00:00Z",
		"header": map[string]any{
			"client":     clID,
			"cloud":      cloudID,
			"amount":     "3345600.00",
			"start_date": "2026-01-01T00:00:00Z",
			"end_date":   "2027-01-01T00:00:00Z",
			"months":     "12",
			"note":       "12 oylik obuna",
		},
	})
	mkAndPostDoc("ServerExpense", map[string]any{
		"date": "2026-12-01T10:00:00Z",
		"header": map[string]any{
			"server":       srvID,
			"period_month": "2026-12",
			"amount":       "700000.00",
		},
	})
	mkAndPostDoc("ServerCheck", map[string]any{
		"date":   "2026-12-06T12:00:00Z",
		"header": map[string]any{"note": "Rejali tekshiruv"},
		"sections": map[string]any{
			"rows": []map[string]any{{
				"server": srvID, "status": "online",
				"cpu_pct": "42.5", "ram_pct": "68.0", "disk_pct": "55.0",
				"active_sessions": "19", "response_ms": "18",
			}},
		},
	})

	for _, rep := range []string{
		"SubscriptionsList?Now=2026-12-10T00:00:00Z",
		"ExpiringSubscriptions?Now=2026-12-10T00:00:00Z",
		"ServerProfitability?Now=2026-12-10T00:00:00Z",
		"ServerHealth?Now=2026-12-10T00:00:00Z",
	} {
		resp, got := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/"+rep, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("report %s: %d %v", rep, resp.StatusCode, got)
		}
		rows, _ := got["rows"].([]any)
		if len(rows) != 1 {
			t.Fatalf("report %s: kutilgan 1 qator, keldi %d (%v)", rep, len(rows), got)
		}
		_ = decimal.Zero
	}
}

func TestSQLite_BulutV2_Features(t *testing.T) {
	// configs/bulut_v2 hali repozitoriyda yo'q (ikkinchi agent ishlamoqda, 2026-12-06) - papka bo'lmasa o'tkaziladi.
	if _, err := os.Stat(filepath.Join("..", "configs", "bulut_v2")); err != nil {
		t.Skip("configs/bulut_v2 yo'q")
	}
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "bulut_v2"))
	if err != nil {
		t.Fatalf("bulut_v2 sxema: %v", err)
	}
	if clashes := reg.SubsystemNameClashes(); len(clashes) != 0 {
		t.Fatalf("kutilmagan nom to'qnashuvi: %v", clashes)
	}
	if !reg.Subsystems["Operations"].IsImportant("InformationRegister", "Subscriptions") {
		t.Fatalf("Subscriptions important bo'lishi kerak")
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "bulut_v2.db"))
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

	resp, srvGot := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Servers", map[string]any{
		"title": "Curie1", "ip_address": "80.93.187.126", "monthly_cost": "700000.00", "is_active": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Servers: %d %v", resp.StatusCode, srvGot)
	}
	resp, clGot := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Clients", map[string]any{
		"title": "TERMO PROF",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Clients: %d %v", resp.StatusCode, clGot)
	}
	resp, cloudGot := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Clouds", map[string]any{
		"owner": clGot["id"], "title": "TERMO PROF (1 + 1)", "server": srvGot["id"],
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Clouds: %d %v", resp.StatusCode, cloudGot)
	}

	resp, subGot := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Subscription", map[string]any{
		"date": "2026-12-06T10:00:00Z",
		"header": map[string]any{
			"client":     clGot["id"],
			"cloud":      cloudGot["id"],
			"amount":     "3345600.00",
			"start_date": "2026-01-01T00:00:00Z",
			"end_date":   "2027-01-01T00:00:00Z",
			"months":     "12",
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Subscription create: %d %v", resp.StatusCode, subGot)
	}
	subID := subGot["id"].(string)
	resp, postGot := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Subscription/"+subID+"/post", map[string]any{"period": "2026-12-06T10:00:00Z"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Subscription post: %d %v", resp.StatusCode, postGot)
	}
	resp, stGot := doJSON(t, http.MethodGet, ts.URL+"/api/v1/documents/Subscription/stages", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Subscription stages: %d %v", resp.StatusCode, stGot)
	}

	// Upravlenchiskiy uchet: 2 ta korxona, kassa, xarajat moddasi, MoneyIn, MoneyOut, MonthlyRevenue.
	resp, compGot := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Companies", map[string]any{"title": "FINSOFT-1", "tin": "123456789"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("Companies: %d %v", resp.StatusCode, compGot)
	}
	resp, cashGot := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/CashAccounts", map[string]any{"title": "Asosiy bank", "company": compGot["id"], "kind": "bank"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("CashAccounts: %d %v", resp.StatusCode, cashGot)
	}
	resp, eiGot := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/ExpenseItems", map[string]any{"title": "Server arendasi", "category": "server"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("ExpenseItems: %d %v", resp.StatusCode, eiGot)
	}

	postDoc := func(doc string, body map[string]any) {
		t.Helper()
		r, g := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, body)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("%s create: %d %v", doc, r.StatusCode, g)
		}
		r, g = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+g["id"].(string)+"/post", map[string]any{"period": body["date"]})
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", doc, r.StatusCode, g)
		}
	}
	postDoc("MoneyIn", map[string]any{
		"date": "2026-12-06T10:00:00Z",
		"header": map[string]any{
			"company": compGot["id"], "cash_account": cashGot["id"],
			"client": clGot["id"], "cloud": cloudGot["id"], "amount": "3345600.00",
		},
	})
	postDoc("MoneyOut", map[string]any{
		"date": "2026-12-06T11:00:00Z",
		"header": map[string]any{
			"company": compGot["id"], "cash_account": cashGot["id"],
			"expense_item": eiGot["id"], "period_month": "2026-12", "amount": "700000.00",
		},
	})
	postDoc("MonthlyRevenue", map[string]any{
		"date":   "2026-12-06T12:00:00Z",
		"header": map[string]any{"period_month": "2026-12"},
		"sections": map[string]any{
			"rows": []map[string]any{{"cloud": cloudGot["id"], "amount": "278800.00"}},
		},
	})

	for _, rep := range []string{
		"CashFlow",
		"ManagementPnLReport",
		"ClientAdvancesReport",
	} {
		r, g := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/"+rep, nil)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("report %s: %d %v", rep, r.StatusCode, g)
		}
	}
}
