package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestSQLite_BulutV3_Features(t *testing.T) {
	// configs/bulut_v3 repozitoriyda yöq (mahalliy nusxa) - papka bölmasa o'tkaziladi.
	if _, err := os.Stat(filepath.Join("..", "configs", "bulut_v3")); err != nil {
		t.Skip("configs/bulut_v3 yöq")
	}
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "bulut_v3"))
	if err != nil {
		t.Fatalf("bulut_v3 sxema: %v", err)
	}
	if clashes := reg.SubsystemNameClashes(); len(clashes) != 0 {
		t.Fatalf("nom to'qnashuvi: %v", clashes)
	}
	if reg.Subsystems["Settings"] == nil {
		t.Fatalf("Settings bo'limi topilmadi")
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "bulut_v3.db"))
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

	resp, s1 := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Servers", map[string]any{
		"title": "Curie1", "ip_address": "80.93.187.126", "monthly_cost": "700000.00", "is_active": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("s1: %d %v", resp.StatusCode, s1)
	}
	resp, s2 := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Servers", map[string]any{
		"title": "Sakharov", "ip_address": "80.93.187.127", "monthly_cost": "700000.00", "is_active": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("s2: %d %v", resp.StatusCode, s2)
	}

	resp, alloc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/ServerAllocation", map[string]any{
		"date":   "2026-12-06T12:00:00Z",
		"header": map[string]any{"total_amount": "1000000.00"},
		"sections": map[string]any{
			"rows": []map[string]any{
				{"server": s1["id"], "weight": "1"},
				{"server": s2["id"], "weight": "2"},
			},
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("ServerAllocation create: %d %v", resp.StatusCode, alloc)
	}
	resp, postGot := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/ServerAllocation/"+alloc["id"].(string)+"/post", map[string]any{"period": "2026-12-06T12:00:00Z"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ServerAllocation post: %d %v", resp.StatusCode, postGot)
	}
	for _, rep := range []string{
		"ManagementPnLReport",
		"KpiCashInMonth",
		"KpiExpensesMonth",
		"KpiCashBalance",
		"KpiActiveMRR",
		"SalesByMonthChart",
		"ExpensesByCategoryChart",
	} {
		resp, pnl := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/"+rep, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", rep, resp.StatusCode, pnl)
		}
	}

	// Pul qoldig'i nazorati: bo'sh kassadan operativ chiqim rad etilishi kerak.
	_, comp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Companies", map[string]any{"title": "Test Org"})
	_, acc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/CashAccounts", map[string]any{"title": "Kassa", "company": comp["id"], "kind": "cash"})
	_, ei := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/ExpenseItems", map[string]any{"title": "Ofis", "category": "office"})
	_, mo := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/MoneyOut", map[string]any{
		"header": map[string]any{
			"company": comp["id"], "cash_account": acc["id"],
			"expense_item": ei["id"], "amount": "100000.00",
		},
	})
	resp, rej := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/MoneyOut/"+mo["id"].(string)+"/post", map[string]any{"operative": true})
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("bo'sh kassadan chiqim o'tmasligi kerak edi: %v", rej)
	}
}

func TestSQLite_BulutV4_Features(t *testing.T) {
	// configs/bulut_v4 repozitoriyda yöq (mahalliy nusxa) - papka bölmasa o'tkaziladi.
	if _, err := os.Stat(filepath.Join("..", "configs", "bulut_v4")); err != nil {
		t.Skip("configs/bulut_v4 yöq")
	}
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "bulut_v4"))
	if err != nil {
		t.Fatalf("bulut_v4 sxema: %v", err)
	}
	if reg.App.UI.Theme != "1c-taxi" || reg.App.UI.FormActions != "top" {
		t.Fatalf("ui sozlamalari kutilmagan: %+v", reg.App.UI)
	}
	if reg.Journals["BankJournal"] == nil {
		t.Fatalf("BankJournal topilmadi")
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "bulut_v4.db"))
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

	resp, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metadata: %d %v", resp.StatusCode, meta)
	}
	uiCfg, _ := meta["ui"].(map[string]any)
	if uiCfg["theme"] != "1c-taxi" || uiCfg["form_actions"] != "top" {
		t.Fatalf("metadata ui: %v", uiCfg)
	}
	var bj map[string]any
	for _, x := range meta["journals"].([]any) {
		if m := x.(map[string]any); m["name"] == "BankJournal" {
			bj = m
		}
	}
	if bj == nil || bj["period"] != "month" {
		t.Fatalf("BankJournal metadata: %v", bj)
	}
}

func TestSQLite_BulutV5_OneCAndFeatures(t *testing.T) {
	// configs/bulut_v5 repozitoriyda yöq (mahalliy nusxa) - papka bölmasa o'tkaziladi.
	if _, err := os.Stat(filepath.Join("..", "configs", "bulut_v5")); err != nil {
		t.Skip("configs/bulut_v5 yöq")
	}
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "bulut_v5"))
	if err != nil {
		t.Fatalf("bulut_v5 sxema: %v", err)
	}
	if len(reg.OneCSources()) != 2 {
		t.Fatalf("2 ta onec_sources kutilgan edi, keldi %d", len(reg.OneCSources()))
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "bulut_v5.db"))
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

	resp, srcs := doJSON(t, http.MethodGet, ts.URL+"/api/v1/onec/sources", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("onec sources: %d %v", resp.StatusCode, srcs)
	}
	resp, put := doJSON(t, http.MethodPut, ts.URL+"/api/v1/onec/sources/buh", map[string]any{
		"url": "http://localhost/buh/odata/standard.odata", "user": "odata", "password": "secret",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("onec put: %d %v", resp.StatusCode, put)
	}
	resp, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metadata: %d %v", resp.StatusCode, meta)
	}
}

func TestSQLite_BulutV6_BulkOneCSync(t *testing.T) {
	// configs/bulut_v6 repozitoriyda yöq (mahalliy nusxa) - papka bölmasa o'tkaziladi.
	if _, err := os.Stat(filepath.Join("..", "configs", "bulut_v6")); err != nil {
		t.Skip("configs/bulut_v6 yöq")
	}
	odata := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/Catalog_Организации"):
			_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{
				{"Ref_Key": "11111111-1111-1111-1111-111111111111", "Description": "FINSOFT GROUP", "ИНН": "311085878"},
			}})
		case strings.HasSuffix(r.URL.Path, "/Catalog_Контрагенты"):
			_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{
				{"Ref_Key": "22222222-2222-2222-2222-222222222222", "Description": "TERMO PROF", "ИНН": "301112233"},
			}})
		case strings.HasSuffix(r.URL.Path, "/Document_ПоступлениеНаРасчетныйСчет"):
			_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{
				{
					"Ref_Key": "44444444-4444-4444-4444-444444444444", "Number": "0001",
					"Date": "2026-12-01T10:00:00", "Организация_Key": "11111111-1111-1111-1111-111111111111",
					"Контрагент_Key": "22222222-2222-2222-2222-222222222222", "СуммаДокумента": 3345600, "НазначениеПлатежа": "Bulut 1C",
				},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(odata.Close)

	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "bulut_v6"))
	if err != nil {
		t.Fatalf("bulut_v6 sxema: %v", err)
	}
	if mn := reg.MissingNames("ru"); len(mn) != 0 {
		t.Fatalf("MissingNames(ru): %v", mn)
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "bulut_v6.db"))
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

	resp, put := doJSON(t, http.MethodPut, ts.URL+"/api/v1/onec/sources/buh", map[string]any{
		"url": odata.URL, "user": "u", "password": "p",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("onec put: %d %v", resp.StatusCode, put)
	}
	_, comp := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Companies", map[string]any{"title": "FINSOFT GROUP"})
	_, acc := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/CashAccounts", map[string]any{"title": "Bank", "company": comp["id"], "kind": "bank"})

	// 0.19.0: dry_run va haqiqiy ommaviy sinxronizatsiya.
	resp, dry := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/MoneyIn/onec-sync", map[string]any{
		"onec": "buh", "object": "Document_ПоступлениеНаРасчетныйСчет",
		"from": "2026-12-01", "to": "2026-12-31", "dry_run": true,
		"defaults": map[string]any{"cash_account": acc["id"]},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dry_run: %d %v", resp.StatusCode, dry)
	}
	resp, syncRes := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/MoneyIn/onec-sync", map[string]any{
		"onec": "buh", "object": "Document_ПоступлениеНаРасчетныйСчет",
		"from": "2026-12-01", "to": "2026-12-31", "dry_run": false, "post": true,
		"defaults": map[string]any{"cash_account": acc["id"]},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("onec-sync: %d %v", resp.StatusCode, syncRes)
	}
}

func TestSQLite_BulutV7_Features(t *testing.T) {
	// configs/bulut_v7 repozitoriyda yöq (mahalliy nusxa) - papka bölmasa o'tkaziladi.
	if _, err := os.Stat(filepath.Join("..", "configs", "bulut_v7")); err != nil {
		t.Skip("configs/bulut_v7 yöq")
	}
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "bulut_v7"))
	if err != nil {
		t.Fatalf("bulut_v7 sxema: %v", err)
	}
	if reg.App.UI.NavStyle != "popover" {
		t.Fatalf("nav_style = %q, kutilgan 'popover'", reg.App.UI.NavStyle)
	}
	if mn := reg.MissingNames("ru"); len(mn) != 0 {
		t.Fatalf("MissingNames(ru): %v", mn)
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "bulut_v7.db"))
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

	resp, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metadata: %d %v", resp.StatusCode, meta)
	}
	if ui, _ := meta["ui"].(map[string]any); ui["nav_style"] != "popover" {
		t.Fatalf("metadata ui.nav_style = %v", ui)
	}
	resp, plan := doJSON(t, http.MethodGet, ts.URL+"/api/v1/onec/sources/buh/sync-plan", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sync-plan: %d %v", resp.StatusCode, plan)
	}
}

func TestSQLite_FinUchet(t *testing.T) {
	// configs/finuchet repozitoriyda yöq (mahalliy nusxa) - papka bölmasa o'tkaziladi.
	if _, err := os.Stat(filepath.Join("..", "configs", "finuchet")); err != nil {
		t.Skip("configs/finuchet yöq")
	}
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "finuchet"))
	if err != nil {
		t.Fatalf("finuchet sxema: %v", err)
	}
	for _, lang := range []string{"ru", "uz-Cyrl", "uz-Latn", "en"} {
		if mn := reg.MissingNames(lang); len(mn) != 0 {
			t.Fatalf("MissingNames(%s): %v", lang, mn)
		}
	}
	if clashes := reg.SubsystemNameClashes(); len(clashes) != 0 {
		t.Fatalf("nom to'qnashuvi: %v", clashes)
	}
	if reg.App.UI.Theme != "1c-taxi" || reg.App.UI.FormActions != "top" || reg.App.UI.NavStyle != "popover" {
		t.Fatalf("UI sozlamalari kutilmagan: %+v", reg.App.UI)
	}

	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "finuchet.db"))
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

	createCat := func(name string, body map[string]any) map[string]any {
		t.Helper()
		r, g := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+name, body)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("catalog %s: %d %v", name, r.StatusCode, g)
		}
		return g
	}
	comp := createCat("Companies", map[string]any{"title": "OOO BulutFin"})
	cashAcc := createCat("CashAccounts", map[string]any{"title": "Asosiy Bank", "company": comp["id"], "kind": "bank"})
	expItem := createCat("ExpenseItems", map[string]any{"title": "Server ijarasi", "category": "server"})
	client := createCat("Clients", map[string]any{"title": "Aloqa Savdo", "tin": "301234567"})
	server := createCat("Servers", map[string]any{"title": "Node-EU-1", "ip_address": "80.93.187.10", "monthly_cost": "700000.00", "is_active": true})
	cloud := createCat("Clouds", map[string]any{"owner": client["id"], "title": "1C Buxgalteriya", "server": server["id"], "monthly_fee": "450000.00"})

	postDoc := func(name string, body map[string]any) map[string]any {
		t.Helper()
		r, g := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+name, body)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: %d %v", name, r.StatusCode, g)
		}
		id := g["id"].(string)
		r, p := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+name+"/"+id+"/post", map[string]any{})
		if r.StatusCode != http.StatusOK {
			t.Fatalf("post %s: %d %v", name, r.StatusCode, p)
		}
		return g
	}

	postDoc("MoneyIn", map[string]any{
		"date": "2026-12-01T10:00:00Z",
		"header": map[string]any{
			"company": comp["id"], "cash_account": cashAcc["id"],
			"client": client["id"], "amount": "1500000.00", "note": "Oylik to'lov",
		},
	})
	postDoc("MoneyOut", map[string]any{
		"date": "2026-12-02T11:00:00Z",
		"header": map[string]any{
			"company": comp["id"], "cash_account": cashAcc["id"],
			"expense_item": expItem["id"], "amount": "700000.00", "note": "Server to'lovi",
		},
	})
	postDoc("Subscription", map[string]any{
		"date": "2026-12-01T09:00:00Z",
		"header": map[string]any{
			"client": client["id"], "cloud": cloud["id"], "amount": "1350000.00",
			"start_date": "2026-12-01T00:00:00Z", "end_date": "2027-03-01T00:00:00Z",
			"months": "3", "note": "3 oylik obuna",
		},
	})
	postDoc("MonthlyClose", map[string]any{
		"date":   "2026-12-06T12:00:00Z",
		"header": map[string]any{"note": "Dekabr 2026"},
		"sections": map[string]any{
			"rows": []map[string]any{{"cloud": cloud["id"], "amount": "450000.00"}},
		},
	})

	// Operativ kassa nazorati: qoldiqdan ko'p chiqim rad etilishi kerak (bugungi sana bilan).
	rOver, gOver := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/MoneyOut", map[string]any{
		"date": time.Now().UTC().Format(time.RFC3339),
		"header": map[string]any{
			"company": comp["id"], "cash_account": cashAcc["id"],
			"expense_item": expItem["id"], "amount": "99999999.00",
		},
	})
	if rOver.StatusCode != http.StatusCreated {
		t.Fatalf("create over: %d %v", rOver.StatusCode, gOver)
	}
	rPostOver, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/MoneyOut/"+gOver["id"].(string)+"/post", map[string]any{})
	if rPostOver.StatusCode == http.StatusOK {
		t.Fatalf("qoldiqdan ortiq chiqim o'tmasligi kerak edi")
	}

	rM, gM := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if rM.StatusCode != http.StatusOK {
		t.Fatalf("metadata: %d %v", rM.StatusCode, gM)
	}
	foundJournal := false
	for _, j := range gM["journals"].([]any) {
		if m, _ := j.(map[string]any); m["name"] == "BankJournal" {
			foundJournal = true
		}
	}
	if !foundJournal {
		t.Fatalf("BankJournal metadata da topilmadi")
	}

	for _, rep := range []string{
		"KpiRevenueMonth", "KpiExpensesMonth", "KpiProfitMonth", "KpiCashBalance",
		"PnLByMonthChart", "ExpensesByCategoryChart",
		"PnLReport", "CashFlowReport", "ClientBalancesReport",
		"ExpiringSubscriptions", "ServerProfitability",
	} {
		r, g := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/"+rep, nil)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("report %s: %d %v", rep, r.StatusCode, g)
		}
	}

	foundDash := false
	for _, d := range gM["dashboards"].([]any) {
		if m, _ := d.(map[string]any); m["name"] == "Home" {
			foundDash = true
		}
	}
	if !foundDash {
		t.Fatalf("Dashboard Home metadata da topilmadi")
	}
	rP, gP := doJSON(t, http.MethodGet, ts.URL+"/api/v1/onec/sources/buh/sync-plan", nil)
	if rP.StatusCode != http.StatusOK {
		t.Fatalf("sync-plan: %d %v", rP.StatusCode, gP)
	}
}
