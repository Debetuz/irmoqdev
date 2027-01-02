package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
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

// TestBulutV10: konfiguratsiyaning öz testlari (configs/bulut_v10/tests) qamramaydigan joylar - operativ kassa nazorati, hamma hisobot
// parametrsiz oçilişi, 1C hujjatlarini haqiqiy `based_on` bilan yuklaş. Ilgari bular repozitoriyda yöq bulut_v2..v7 va finuchet
// nusxalarida edi va doim ötkazib yuborilardi (O157).
func TestSQLite_BulutV10(t *testing.T) {
	reg, err := metadata.LoadDir(filepath.Join("..", "configs", "bulut_v10"))
	if err != nil {
		t.Fatal(err)
	}
	if clashes := reg.SubsystemNameClashes(); len(clashes) != 0 {
		t.Errorf("bölim nomlari töqnaşdi: %v", clashes)
	}
	for _, lang := range []string{"ru", "uz-Cyrl", "uz-Latn", "en"} {
		if mn := reg.MissingNames(lang); len(mn) != 0 {
			t.Errorf("nomi yöq (%s): %v", lang, mn)
		}
	}
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "bulut_v10.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.ApplyDDL(context.Background(), eng.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(context.Background(), eng.DB(), reg); err != nil {
		t.Fatal(err)
	}
	if err := eng.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(NewServer(reg, eng).Routes())
	t.Cleanup(ts.Close)
	call := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		code, got := rbacCall(t, method, ts.URL+"/api/v1/"+path, "", body)
		if code != want {
			t.Fatalf("%s %s: %d, kutilgani %d: %v", method, path, code, want, got)
		}
		return got
	}

	comp := call("POST", "catalogs/Companies", map[string]any{"title": "FINSOFT GROUP", "tin": "300000001"}, http.StatusCreated)["id"]
	bank := call("POST", "catalogs/CashAccounts", map[string]any{"title": "Bank", "company": comp, "kind": "bank"}, http.StatusCreated)["id"]
	item := call("POST", "catalogs/ExpenseItems", map[string]any{"title": "Ofis", "category": "office"}, http.StatusCreated)["id"]

	// Boş kassadan operativ çiqim rad etiladi, kirimdan keyin ötadi.
	out := call("POST", "documents/MoneyOut", map[string]any{"header": map[string]any{
		"company": comp, "cash_account": bank, "kind": "expense", "expense_item": item, "amount": "100000"}}, http.StatusCreated)["id"]
	outPost := "documents/MoneyOut/" + out.(string) + "/post"
	if b := call("POST", outPost, map[string]any{"operative": true}, http.StatusUnprocessableEntity); !strings.Contains(fmt.Sprint(b["error"]), "Недостаточно средств") {
		t.Fatalf("rad etiş sababi: %v", b)
	}

	// 1C: bank kirimi hujjati taşkilot va mijozi bilan keladi, ikkinçi yuklaş takrorlamaydi.
	data := &fake1CData{rows: map[string][]map[string]any{}}
	call("PUT", "onec/sources/buh", map[string]any{"url": fake1CSync(t, data).URL + "/Buh"}, http.StatusOK)
	data.set("Catalog_Организации", el1C(1, "FINSOFT GROUP", map[string]any{"ИНН": "300000001"}))
	data.set("Catalog_Контрагенты", el1C(20, "TERMO PROF", map[string]any{"IsFolder": false, "ИНН": "301112233"}))
	data.set("Document_ПоступлениеНаРасчетныйСчет", map[string]any{"Ref_Key": g(300), "Number": "0001", "Date": "2026-12-01T10:00:00",
		"Posted": true, "DeletionMark": false, "Организация_Key": g(1), "Контрагент": g(20), "Контрагент_Type": "StandardODATA.Catalog_Контрагенты",
		"СуммаДокумента": num("3345600"), "НазначениеПлатежа": "Bulut 1C"})
	if plan := call("GET", "onec/sources/buh/sync-plan", nil, http.StatusOK); !strings.Contains(fmt.Sprint(plan), "MoneyIn") {
		t.Fatalf("sync-plan: %v", plan)
	}
	sync := map[string]any{"onec": "buh", "object": "Document_ПоступлениеНаРасчетныйСчет", "from": "2026-12-01", "to": "2026-12-31",
		"post": true, "defaults": map[string]any{"cash_account": bank}}
	for i, want := range []string{"1 1 0", "0 0 1"} {
		if b := call("POST", "documents/MoneyIn/onec-sync", sync, http.StatusOK); fmt.Sprint(b["created"], b["posted"], b["existing"]) != want {
			t.Fatalf("%d-yuklaş: %v, kutilgani yaratildi/ötkazildi/bor = %s", i+1, b, want)
		}
	}
	call("POST", outPost, map[string]any{"operative": true}, http.StatusOK)

	for name := range reg.Reports {
		call("GET", "reports/"+name, nil, http.StatusOK)
	}
}
