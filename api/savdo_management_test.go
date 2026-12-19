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
	"github.com/Debetuz/irmoqdev/storage/postgres"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// B40 (2026-12-01): Savdo "Boshqaruv hisobi" nashri - configs/savdo ustida configs/savdo-boshqaruv qatlami
// (document_extension): hujjatlar o'tkazilganda BHMS 21 provodkalari asos registr harakatlaridan olinadi.

// savdoProDir - pullik naşr qatlami (yopiq repozitoriy, ochiq repoga kirmaydi): yo'q bo'lsa test o'tkazib yuboriladi.
func savdoProDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "configs", "savdo-boshqaruv")
	if _, err := os.Stat(filepath.Join(dir, "app_edition.yaml")); err != nil {
		t.Skip("pullik naşr qatlami (configs/savdo-boshqaruv) yo'q - yopiq repozitoriy")
	}
	return dir
}

func savdoMgmtSchema(t *testing.T) *metadata.SchemaRegistry {
	t.Helper()
	reg, err := metadata.LoadDirs(filepath.Join("..", "configs", "savdo"), savdoProDir(t))
	if err != nil {
		t.Fatalf("savdo-boshqaruv sxema: %v", err)
	}
	return reg
}

func TestSQLite_SavdoManagement(t *testing.T) {
	reg := savdoMgmtSchema(t)
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "mgmt.db"))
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
	if err := sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg); err != nil {
		t.Fatal(err)
	}
	if err := eng.ConfigureTotals(reg); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(NewServer(reg, eng).Routes())
	t.Cleanup(ts.Close)
	runSavdoManagement(t, ts)
}

func TestIntegration_SavdoManagement(t *testing.T) {
	db := testDB(t)
	reg := savdoMgmtSchema(t)
	freshSchema(t, db, reg)
	eng := postgres.NewEngine(db)
	eng.ConfigureTotals(reg)
	ts := httptest.NewServer(NewServer(reg, eng).Routes())
	t.Cleanup(ts.Close)
	runSavdoManagement(t, ts)
}

func runSavdoManagement(t *testing.T, ts *httptest.Server) {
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
	wh := mk("Warehouses", map[string]any{"title": "Asosiy"})
	wh2 := mk("Warehouses", map[string]any{"title": "Filial"})
	sup := mk("Counterparties", map[string]any{"title": "Taminotchi", "tin": "100000001"})
	cust := mk("Counterparties", map[string]any{"title": "Xaridor", "tin": "100000002"})
	cash := mk("CashAccounts", map[string]any{"title": "Kassa", "kind": "cash"})
	bank := mk("CashAccounts", map[string]any{"title": "Bank", "kind": "bank"})
	settle := mk("CashFlowItems", map[string]any{"title": "Hisob-kitob", "kind": "settlements"})
	expense := mk("CashFlowItems", map[string]any{"title": "Ijara", "kind": "expense"})

	doc := func(name string, header map[string]any, rows []map[string]any) string {
		t.Helper()
		body := map[string]any{"header": header}
		if rows != nil {
			body["sections"] = map[string]any{"rows": rows}
		}
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+name, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", name, resp.StatusCode, got)
		}
		id := got["id"].(string)
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+name+"/"+id+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", name, resp.StatusCode, b)
		}
		return id
	}
	row := func(q, p string) []map[string]any {
		return []map[string]any{{"item": item, "quantity": q, "price": p, "amount": savdoAmount(q, p)}}
	}
	// Kirim 10 x 100 = 1000; sotuv 4 x 150 = 600 (tannarx 400); ko'chirish 2 (200) filialga;
	// hisobdan chiqarish 1 (100); xaridor 500 to'laydi bankka; ta'minotchiga 300 kassadan;
	// ijara 50 kassadan; bankdan kassaga 100.
	doc("Purchase", map[string]any{"supplier": sup, "warehouse": wh}, row("10", "100.00"))
	sale := doc("Sale", map[string]any{"customer": cust, "warehouse": wh}, row("4", "150.00"))
	// Sotuvdan keyin ötkazilgan hujjatlar (nomi, id) - oxirida teskari tartibda bekor qilinadi.
	var later [][2]string
	add := func(name string, header map[string]any, rows []map[string]any) {
		later = append(later, [2]string{name, doc(name, header, rows)})
	}
	add("Transfer", map[string]any{"from_warehouse": wh, "to_warehouse": wh2}, []map[string]any{{"item": item, "quantity": "2"}})
	add("WriteOff", map[string]any{"warehouse": wh, "reason": "damage"}, []map[string]any{{"item": item, "quantity": "1"}})
	add("CashIn", map[string]any{"cash_account": bank, "counterparty": cust, "flow_item": settle, "amount": "500.00"}, nil)
	add("CashIn", map[string]any{"cash_account": cash, "counterparty": sup, "flow_item": settle, "amount": "400.00"}, nil)
	add("CashOut", map[string]any{"cash_account": cash, "counterparty": sup, "flow_item": settle, "amount": "300.00"}, nil)
	add("CashOut", map[string]any{"cash_account": cash, "counterparty": sup, "flow_item": expense, "amount": "50.00"}, nil)
	add("CashTransfer", map[string]any{"from_account": bank, "to_account": cash, "amount": "100.00"}, nil)

	bal := func() map[string]decimal.Decimal {
		t.Helper()
		resp, got := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/Management/balances", map[string]any{
			"resources": []string{"amount"},
			"accounts":  []string{"2910", "4010", "5010", "5110", "6010", "9020", "9120", "9390", "9430"},
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("balances: %d %v", resp.StatusCode, got)
		}
		out := map[string]decimal.Decimal{}
		for _, m := range got {
			if m["found"] != true {
				continue
			}
			net := m["net"].(map[string]any)["amount"].(string)
			out[m["account"].(string)] = decimal.RequireFromString(net)
		}
		return out
	}
	// Kutilgan qoldiqlar (debet - kredit). Pul kirimi kontragent hisob-kitobida 4010 ga yoziladi
	// (ta'minotchidan qaytgan 400 ham), pul chiqimi - 6010 ga.
	want := map[string]string{
		"2910": "500",  // 1000 kirim - 400 sotuv tannarxi - 100 hisobdan chiqarish (ko'chirish ichki)
		"4010": "-300", // 600 sotuv - 500 - 400 to'lovlar
		"5110": "400",  // 500 - 100 kassaga
		"5010": "150",  // 400 + 100 - 300 - 50
		"6010": "-700", // -1000 kirim + 300 to'lov
		"9020": "-600", // tushum
		"9120": "400",  // tannarx
		"9430": "150",  // 100 hisobdan chiqarish + 50 ijara
	}
	got := bal()
	for acc, w := range want {
		g, ok := got[acc]
		if !ok || !g.Equal(decimal.RequireFromString(w)) {
			t.Errorf("hisob %s qoldig'i = %v (topildi=%v), kutilgan %s", acc, g, ok, w)
		}
	}
	// Ikki tomonlama yozuv: barcha qoldiqlar yig'indisi nol.
	sum := decimal.Zero
	for _, v := range got {
		sum = sum.Add(v)
	}
	if !sum.IsZero() {
		t.Errorf("qoldiqlar yig'indisi nol emas: %s (%v)", sum, got)
	}
	// 2910 qoldig'i = Batches registri (partiyalar) summasi.
	resp, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Batches/balances", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Batches: %d", resp.StatusCode)
	}
	stock := decimal.Zero
	for _, r := range list {
		stock = stock.Add(decimal.RequireFromString(r["resources"].(map[string]any)["amount"].(string)))
	}
	if !stock.Equal(got["2910"]) {
		t.Errorf("2910 = %s, Batches summasi = %s", got["2910"], stock)
	}
	// Sotuvni bekor qilish provodkalarini ham o'chiradi. Undan keyin (bir xil vaqtda) ötkazilgan hujjatlar
	// (köçiriş, hisobdan çiqariş, xaridor tölovi ...) bekor qilişni töşadi (2026-12-19) - avval ular teskari
	// tartibda bekor qilinadi.
	for i := len(later) - 1; i >= 0; i-- {
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+later[i][0]+"/"+later[i][1]+"/unpost", nil); resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
			t.Fatalf("unpost %s: %d %v", later[i][0], resp.StatusCode, b)
		}
	}
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+sale+"/unpost", nil); resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		t.Fatalf("unpost: %d %v", resp.StatusCode, b)
	}
	if g := bal(); !g["9020"].IsZero() || !g["9120"].IsZero() {
		t.Errorf("unpost'dan keyin 9020/9120 = %v / %v", g["9020"], g["9120"])
	}
}

// B42: umumiy rejimda QQS provodkalari - 4410 (kiruvchi QQS), 6410 (hisoblangan QQS).
func TestSQLite_SavdoManagementVat(t *testing.T) {
	reg := savdoMgmtSchema(t)
	eng, err := sqlite.Open(filepath.Join(testutil.TempDir(t), "mgmtvat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ddl, _ := sqlite.GenerateDDL(reg)
	ctx := context.Background()
	if err := sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg); err != nil {
		t.Fatal(err)
	}
	_ = eng.ConfigureTotals(reg)
	ts := httptest.NewServer(NewServer(reg, eng).Routes())
	t.Cleanup(ts.Close)

	mk := func(cat string, body map[string]any) string {
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	unit := mk("Units", map[string]any{"title": "dona"})
	item := mk("Items", map[string]any{"title": "Daftar", "sku": "D", "unit": unit})
	wh := mk("Warehouses", map[string]any{"title": "Asosiy"})
	sup := mk("Counterparties", map[string]any{"title": "T", "tin": "100000001"})
	cust := mk("Counterparties", map[string]any{"title": "X", "tin": "100000002"})
	_, c := doJSON(t, http.MethodGet, ts.URL+"/api/v1/constants", nil)
	if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/constants", map[string]any{"values": map[string]any{"tax_regime": "general_vat"}, "version": c["version"]}); resp.StatusCode != http.StatusOK {
		t.Fatalf("regime: %d %v", resp.StatusCode, b)
	}
	post := func(name string, header map[string]any, row map[string]any) {
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+name, map[string]any{"header": header, "sections": map[string]any{"rows": []map[string]any{row}}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", name, resp.StatusCode, got)
		}
		if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+name+"/"+got["id"].(string)+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", name, resp.StatusCode, b)
		}
	}
	post("Purchase", map[string]any{"supplier": sup, "warehouse": wh}, map[string]any{"item": item, "quantity": "10", "price": "112.00", "amount": "1120.00", "vat_rate": "12", "vat_amount": "120.00"})
	post("Sale", map[string]any{"customer": cust, "warehouse": wh}, map[string]any{"item": item, "quantity": "5", "price": "168.00", "amount": "840.00", "vat_rate": "12", "vat_amount": "90.00"})

	resp, got := doJSONArray(t, http.MethodPost, ts.URL+"/api/v1/ledgers/Management/balances", map[string]any{
		"resources": []string{"amount"}, "accounts": []string{"2910", "4010", "4410", "6010", "6410", "9020", "9120"}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("balances: %d", resp.StatusCode)
	}
	bal := map[string]decimal.Decimal{}
	sum := decimal.Zero
	for _, m := range got {
		if m["found"] == true {
			v := decimal.RequireFromString(m["net"].(map[string]any)["amount"].(string))
			bal[m["account"].(string)] = v
			sum = sum.Add(v)
		}
	}
	for acc, w := range map[string]string{"2910": "500", "4010": "840", "4410": "120", "6010": "-1120", "6410": "-90", "9020": "-750", "9120": "500"} {
		if !bal[acc].Equal(decimal.RequireFromString(w)) {
			t.Errorf("%s = %s, kutilgan %s", acc, bal[acc], w)
		}
	}
	if !sum.IsZero() {
		t.Errorf("ikki tomonlama yozuv buzildi: yig'indi %s", sum)
	}
}
