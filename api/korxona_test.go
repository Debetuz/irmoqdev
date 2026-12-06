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

// Korxona konfiguratsiyasi (configs/korxona): F1-F5 bosqichlarining SQLite E2E testi.

func testServerSQLiteKorxona(t *testing.T) *httptest.Server {
	t.Helper()
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "korxona"))
	if err != nil {
		t.Fatalf("korxona sxema: %v", err)
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "korxona.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	ctx := context.Background()
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatalf("ApplyDDL: %v", err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg); err != nil {
		t.Fatalf("SeedAllChartsOfAccounts: %v", err)
	}
	if err := eng.ConfigureTotals(reg); err != nil {
		t.Fatalf("ConfigureTotals: %v", err)
	}
	srv := NewServer(reg, eng)
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts
}

func TestSQLite_Korxona_F1_To_F5(t *testing.T) {
	ts := testServerSQLiteKorxona(t)

	mkCat := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	mkAndPostDoc := func(doc string, body map[string]any) string {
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
		return id
	}

	// Asosiy ma'lumotnomalar
	unitID := mkCat("Units", map[string]any{"title": "dona"})
	whID := mkCat("Warehouses", map[string]any{"title": "Asosiy ombor"})
	matID := mkCat("Items", map[string]any{"title": "Un", "sku": "M-1", "unit": unitID})
	prodID := mkCat("Items", map[string]any{"title": "Non", "sku": "P-1", "unit": unitID})
	cpID := mkCat("Counterparties", map[string]any{"title": "Hamkor MChJ", "tin": "123456789"})
	empID := mkCat("Employees", map[string]any{"title": "Aliyev Vali", "position": "Bosh oshpaz", "is_working": true})
	deptID := mkCat("Departments", map[string]any{"title": "Ishlab chiqarish sexi"})
	cashID := mkCat("CashAccounts", map[string]any{"title": "Asosiy hisob", "kind": "bank"})
	flowOutID := mkCat("CashFlowItems", map[string]any{"title": "To'lov", "kind": "settlements"})
	assetID := mkCat("FixedAssets", map[string]any{
		"title": "Pech", "inventory_number": "AV-001", "asset_kind": "fixed_asset",
		"useful_life_months": "60", "liquidation_value": "0.00",
	})

	// F1: StockSurplus — material kirim qilish (10 dona x 1000 = 10000)
	mkAndPostDoc("StockSurplus", map[string]any{
		"date":   "2026-12-01T09:00:00Z",
		"header": map[string]any{"warehouse": whID},
		"sections": map[string]any{
			"rows": []map[string]any{
				{"item": matID, "quantity": "10.000", "price": "1000.00"},
			},
		},
	})

	// F1: ServiceAct — xizmat akti (5000 so'm, QQS 12% ichida)
	mkAndPostDoc("ServiceAct", map[string]any{
		"date":   "2026-12-01T10:00:00Z",
		"header": map[string]any{"customer": cpID, "vat_included": true},
		"sections": map[string]any{
			"rows": []map[string]any{
				{"item": prodID, "quantity": "1.000", "price": "5000.00"},
			},
		},
	})

	// F2: PaymentOrder — to'lov rejasi (executed: false -> PaymentCalendar)
	mkAndPostDoc("PaymentOrder", map[string]any{
		"date": "2026-12-01T11:00:00Z",
		"header": map[string]any{
			"cash_account": cashID, "counterparty": cpID, "flow_item": flowOutID,
			"amount": "2500.00", "purpose": "Xomashyo uchun", "executed": false,
		},
	})

	// F3: FixedAssetReceipt & Depreciation (60000 / 60 oy = 1000/oy)
	mkAndPostDoc("FixedAssetReceipt", map[string]any{
		"date":   "2026-12-01T12:00:00Z",
		"header": map[string]any{"asset": assetID, "initial_cost": "60000.00"},
	})
	mkAndPostDoc("Depreciation", map[string]any{
		"date":   "2026-12-31T18:00:00Z",
		"header": map[string]any{"comment": "Dekabr oyi amortizatsiyasi"},
		"sections": map[string]any{
			"rows": []map[string]any{{"asset": assetID}},
		},
	})

	// F4: HROrder + PayrollAccrual (O'zbekiston: 12% JShDS, 0.1% INPS)
	mkAndPostDoc("HROrder", map[string]any{
		"date": "2026-12-01T08:00:00Z",
		"header": map[string]any{
			"employee": empID, "operation": "hire", "department": deptID,
			"position": "Bosh oshpaz", "base_salary": "1000000.00",
		},
	})
	mkAndPostDoc("PayrollAccrual", map[string]any{
		"date":   "2026-12-31T17:00:00Z",
		"header": map[string]any{"month_days": "22.0"},
		"sections": map[string]any{
			"rows": []map[string]any{
				{"employee": empID, "base_salary": "1000000.00", "worked_days": "22.0"},
			},
		},
	})

	// F5: ProductionOrder + Production (4 dona Un -> 20 dona Non, FIFO tannarx = 4000)
	mkAndPostDoc("ProductionOrder", map[string]any{
		"date":   "2026-12-02T08:00:00Z",
		"header": map[string]any{"department": deptID},
		"sections": map[string]any{
			"rows": []map[string]any{{"item": prodID, "quantity": "20.000"}},
		},
	})
	mkAndPostDoc("Production", map[string]any{
		"date":   "2026-12-02T15:00:00Z",
		"header": map[string]any{"material_warehouse": whID, "product_warehouse": whID},
		"sections": map[string]any{
			"products":  []map[string]any{{"item": prodID, "quantity": "20.000"}},
			"materials": []map[string]any{{"item": matID, "quantity": "4.000"}},
		},
	})

	// Qoldiqlarni tekshirish: Un = 6 dona, Non = 20 dona
	resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/balances?hide_zero=true", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Stock balances: %d %v", resp.StatusCode, rows)
	}
	gotStock := map[string]string{}
	for _, r := range rows {
		key := r["key"].(map[string]any)
		res := r["resources"].(map[string]any)
		gotStock[key["item"].(string)] = res["quantity"].(string)
	}
	if !decimal.RequireFromString(gotStock[matID]).Equal(decimal.RequireFromString("6")) {
		t.Fatalf("Un qoldig'i: olindi %q, kutilgan 6", gotStock[matID])
	}
	if !decimal.RequireFromString(gotStock[prodID]).Equal(decimal.RequireFromString("20")) {
		t.Fatalf("Non qoldig'i: olindi %q, kutilgan 20", gotStock[prodID])
	}

	// Ish haqi qoldig'ini tekshirish: 1000000 - 12% = 880000
	resp, payRows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/PayrollBalance/balances?hide_zero=true", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PayrollBalance: %d %v", resp.StatusCode, payRows)
	}
	if len(payRows) != 1 {
		t.Fatalf("PayrollBalance qatorlar soni: %d", len(payRows))
	}
	netPay := payRows[0]["resources"].(map[string]any)["net_payable"].(string)
	if !decimal.RequireFromString(netPay).Equal(decimal.RequireFromString("880000")) {
		t.Fatalf("Ish haqi qoldig'i: olindi %q, kutilgan 880000", netPay)
	}
}

func TestSQLite_Korxona_Stage2(t *testing.T) {
	ts := testServerSQLiteKorxona(t)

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

	orgID := mkCat("Organizations", map[string]any{"title": "Asosiy tashkilot"})
	unitID := mkCat("Units", map[string]any{"title": "dona"})
	whID := mkCat("Warehouses", map[string]any{"title": "Ombor-1"})
	itemID := mkCat("Items", map[string]any{"title": "Kabel", "sku": "K-1", "unit": unitID})
	srvItemID := mkCat("Items", map[string]any{"title": "Montaj", "sku": "S-1", "unit": unitID})
	cpID := mkCat("Counterparties", map[string]any{"title": "Buyurtmachi", "tin": "987654321"})
	empID := mkCat("Employees", map[string]any{"title": "Karimov Olim", "is_working": true})
	deptID := mkCat("Departments", map[string]any{"title": "Montaj bo'limi"})
	ptID := mkCat("PriceTypes", map[string]any{"title": "Ulgurji", "vat_included": true})

	// F1.3: PriceSetup
	mkAndPostDoc("PriceSetup", map[string]any{
		"date":   "2026-12-02T09:00:00Z",
		"header": map[string]any{"price_type": ptID},
		"sections": map[string]any{
			"rows": []map[string]any{{"item": itemID, "price": "1500.00"}},
		},
	})

	// F1: StockSurplus + AdditionalExpenses (allocate P11)
	mkAndPostDoc("StockSurplus", map[string]any{
		"date":   "2026-12-02T09:30:00Z",
		"header": map[string]any{"warehouse": whID},
		"sections": map[string]any{
			"rows": []map[string]any{{"item": itemID, "quantity": "10.000", "price": "1000.00"}},
		},
	})
	mkAndPostDoc("AdditionalExpenses", map[string]any{
		"date": "2026-12-02T10:00:00Z",
		"header": map[string]any{
			"counterparty": cpID, "warehouse": whID,
			"expense_amount": "1000.00", "distribution": "by_amount",
		},
		"sections": map[string]any{
			"rows": []map[string]any{{"item": itemID, "quantity": "10.000", "base_amount": "10000.00"}},
		},
	})

	// F4.2: Timesheet + F5.5: PieceworkOrder (10 * 500 = 5000, net = 4400)
	mkAndPostDoc("Timesheet", map[string]any{
		"date":   "2026-12-02T11:00:00Z",
		"header": map[string]any{"department": deptID, "month_days": "22.0"},
		"sections": map[string]any{
			"rows": []map[string]any{{"employee": empID, "worked_days": "22.0", "worked_hours": "176.00"}},
		},
	})
	mkAndPostDoc("PieceworkOrder", map[string]any{
		"date":   "2026-12-02T12:00:00Z",
		"header": map[string]any{"department": deptID},
		"sections": map[string]any{
			"rows": []map[string]any{{"employee": empID, "item": itemID, "quantity": "10.000", "rate": "500.00"}},
		},
	})

	// F8: WorkOrder (2 dona Kabel + 1 Montaj)
	mkAndPostDoc("WorkOrder", map[string]any{
		"date":   "2026-12-02T13:00:00Z",
		"header": map[string]any{"customer": cpID, "warehouse": whID, "executor": empID},
		"sections": map[string]any{
			"services":  []map[string]any{{"item": srvItemID, "quantity": "1.000", "price": "3000.00"}},
			"materials": []map[string]any{{"item": itemID, "quantity": "2.000", "price": "1500.00"}},
		},
	})

	// F3.5: TaxAccrual (9430 hisob UUID'sini olish) + F3.6: MonthClose
	resp, chartRows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/charts/Accounting", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("charts/Accounting: %d %v", resp.StatusCode, chartRows)
	}
	var acc9430ID string
	for _, r := range chartRows {
		if r["code"] == "9430" {
			acc9430ID, _ = r["id"].(string)
			break
		}
	}
	if acc9430ID == "" {
		t.Fatalf("9430 hisobi topilmadi")
	}
	mkAndPostDoc("TaxAccrual", map[string]any{
		"date":   "2026-12-31T17:00:00Z",
		"header": map[string]any{"org": orgID},
		"sections": map[string]any{
			"rows": []map[string]any{
				{"tax_kind": "turnover_tax", "expense_account": acc9430ID, "amount": "500.00"},
			},
		},
	})
	mkAndPostDoc("MonthClose", map[string]any{
		"date":   "2026-12-31T23:59:00Z",
		"header": map[string]any{"org": orgID, "comment": "Dekabr oy yopilishi"},
	})

	// TaxBalancesReport tekshirish
	resp, repBody := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/TaxBalancesReport?Now=2027-01-01T00:00:00Z", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("TaxBalancesReport: %d %v", resp.StatusCode, repBody)
	}
	repRows, _ := repBody["rows"].([]any)
	if len(repRows) != 1 {
		t.Fatalf("TaxBalancesReport: 1 qator kutilgan edi, olindi %d (%v)", len(repRows), repBody)
	}
}

func TestSQLite_Korxona_Stage3(t *testing.T) {
	ts := testServerSQLiteKorxona(t)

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

	org1 := mkCat("Organizations", map[string]any{"title": "Tashkilot-1"})
	org2 := mkCat("Organizations", map[string]any{"title": "Tashkilot-2"})
	unitID := mkCat("Units", map[string]any{"title": "dona"})
	wh1 := mkCat("Warehouses", map[string]any{"title": "Do'kon ombori"})
	wh2 := mkCat("Warehouses", map[string]any{"title": "Filial ombori"})
	itemID := mkCat("Items", map[string]any{"title": "Telefon", "sku": "T-1", "unit": unitID})
	cpID := mkCat("Counterparties", map[string]any{"title": "Ichki hamkor"})
	contractID := mkCat("Contracts", map[string]any{"owner": cpID, "title": "Ichki shartnoma"})
	cashID := mkCat("CashAccounts", map[string]any{"title": "Asosiy kassa", "kind": "cash"})
	flowID := mkCat("CashFlowItems", map[string]any{"title": "Inkassatsiya", "kind": "income"})
	posID := mkCat("PosTerminals", map[string]any{"title": "Kassa-1", "warehouse": wh1, "cash_account": cashID})
	cardID := mkCat("LoyaltyCards", map[string]any{"title": "CARD-001"})

	// Omborga 5 dona kirim
	mkAndPostDoc("StockSurplus", map[string]any{
		"date":   "2026-12-02T09:00:00Z",
		"header": map[string]any{"warehouse": wh1},
		"sections": map[string]any{
			"rows": []map[string]any{{"item": itemID, "quantity": "5.000", "price": "1000.00"}},
		},
	})

	// F6: PosReceipt (2 dona x 1500 = 3000, bonus = 30) + ShiftReport (3000 inkassatsiya)
	mkAndPostDoc("PosReceipt", map[string]any{
		"date": "2026-12-02T10:00:00Z",
		"header": map[string]any{
			"org": org1, "pos_terminal": posID, "loyalty_card": cardID, "payment_kind": "cash",
		},
		"sections": map[string]any{
			"rows": []map[string]any{{"item": itemID, "quantity": "2.000", "price": "1500.00"}},
		},
	})
	mkAndPostDoc("ShiftReport", map[string]any{
		"date": "2026-12-02T18:00:00Z",
		"header": map[string]any{
			"org": org1, "pos_terminal": posID, "flow_item": flowID, "amount": "3000.00",
		},
	})

	// F8.1: CrmInteraction
	mkAndPostDoc("CrmInteraction", map[string]any{
		"date": "2026-12-02T19:00:00Z",
		"header": map[string]any{
			"customer": cpID, "channel": "telegram", "stage": "proposal", "summary": "Tijorat taklifi yuborildi",
		},
	})

	// F9.1: IntercompanyTransfer (1 dona wh1 -> wh2, org1 -> org2, P10 Document.* bilan)
	mkAndPostDoc("IntercompanyTransfer", map[string]any{
		"date": "2026-12-02T20:00:00Z",
		"header": map[string]any{
			"from_org": org1, "to_org": org2, "from_warehouse": wh1, "to_warehouse": wh2, "counterparty": cpID, "contract": contractID,
		},
		"sections": map[string]any{
			"rows": []map[string]any{{"item": itemID, "quantity": "1.000", "price": "1200.00"}},
		},
	})
}

func TestSQLite_Korxona_Stage4(t *testing.T) {
	ts := testServerSQLiteKorxona(t)

	mkCat := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}

	orgID := mkCat("Organizations", map[string]any{"title": "Tashkilot"})
	unitID := mkCat("Units", map[string]any{"title": "dona"})
	itemID := mkCat("Items", map[string]any{"title": "Dori", "sku": "D-1", "unit": unitID})
	cpID := mkCat("Counterparties", map[string]any{"title": "Ta'minotchi"})
	cashID := mkCat("CashAccounts", map[string]any{"title": "Hisob", "kind": "bank"})
	_ = mkCat("MarkingCodes", map[string]any{"title": "010460000000000121ABC", "item": itemID, "status": "in_stock"})

	// F2.6: PaymentRequest + ApprovalTask
	resp, pr := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/PaymentRequest", map[string]any{
		"date": "2026-12-02T10:00:00Z",
		"header": map[string]any{
			"org": orgID, "cash_account": cashID, "counterparty": cpID,
			"amount": "7500.00", "due_date": "2026-12-05T00:00:00Z",
			"approval_status": "approved", "purpose": "Ijara to'lovi",
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("PaymentRequest create: %d %v", resp.StatusCode, pr)
	}
	prID := pr["id"].(string)
	resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/PaymentRequest/"+prID+"/post", map[string]any{"period": "2026-12-02T10:00:00Z"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PaymentRequest post: %d %v", resp.StatusCode, got)
	}

	resp, tsk := doJSON(t, http.MethodPost, ts.URL+"/api/v1/tasks/ApprovalTask", map[string]any{
		"assignee_role": "Manager", "title": "Ijara to'lovini tasdiqlash",
		"payment_request": prID, "due_date": "2026-12-03T18:00:00Z", "priority": "high",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("ApprovalTask create: %d %v", resp.StatusCode, tsk)
	}

	// F3.7: Hisobotlar
	for _, rep := range []string{"TrialBalance", "CashFlowStatement?BeginOfPeriod=2026-12-01T00:00:00Z&EndOfPeriod=2026-12-31T23:59:59Z", "PosCashReport?Now=2026-12-31T23:59:59Z"} {
		r, b := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/"+rep, nil)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("report %s: %d %v", rep, r.StatusCode, b)
		}
	}
}
