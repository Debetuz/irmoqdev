package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// "Savdo" 2-bosqich (2026-12-01): kontragentlar bilan hisob-kitob, kassa/bank,
// pul oqimi. Qoldiq ishorasi Settlements'da: + kontragent bizga qarz, − biz qarzmiz.

func TestSQLite_Savdo_Money(t *testing.T)      { runSavdoMoney(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Savdo_Money(t *testing.T) { runSavdoMoney(t, testServerPostgresSavdo(t)) }

func runSavdoMoney(t *testing.T, ts *httptest.Server) {
	mk := func(cat string, body map[string]any) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/"+cat, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", cat, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	unit := mk("Units", map[string]any{"title": "dona"})
	item := mk("Items", map[string]any{"title": "Daftar", "sku": "D-1", "unit": unit})
	wh := mk("Warehouses", map[string]any{"title": "Ombor"})
	supplier := mk("Counterparties", map[string]any{"title": "Ta'minotchi", "tin": "100000001"})
	customer := mk("Counterparties", map[string]any{"title": "Xaridor", "tin": "100000002"})
	landlord := mk("Counterparties", map[string]any{"title": "Ijara beruvchi", "tin": "100000003"})
	kassa := mk("CashAccounts", map[string]any{"title": "Kassa", "kind": "cash"})
	bank := mk("CashAccounts", map[string]any{"title": "Bank", "kind": "bank"})
	fromCustomer := mk("CashFlowItems", map[string]any{"title": "Xaridordan tushum", "kind": "settlements"})
	toSupplier := mk("CashFlowItems", map[string]any{"title": "Ta'minotchiga to'lov", "kind": "settlements"})
	rent := mk("CashFlowItems", map[string]any{"title": "Ijara", "kind": "expense"})
	otherIncome := mk("CashFlowItems", map[string]any{"title": "Boshqa daromad", "kind": "income"})

	create := func(doc string, header map[string]any, sections map[string]any) string {
		t.Helper()
		body := map[string]any{"header": header}
		if sections != nil {
			body["sections"] = sections
		}
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s yaratilmadi: %d %v", doc, resp.StatusCode, got)
		}
		return got["id"].(string)
	}
	post := func(doc, id, period string) (int, map[string]any) {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/"+id+"/post", map[string]any{"period": period})
		return resp.StatusCode, got
	}
	mustPost := func(doc, id, period string) {
		t.Helper()
		if code, got := post(doc, id, period); code != http.StatusOK {
			t.Fatalf("%s post: %d %v", doc, code, got)
		}
	}
	balance := func(reg, dim, key string) string {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/"+reg+"/balances?"+dim+"="+key, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s balances: %d %v", reg, resp.StatusCode, rows)
		}
		if len(rows) == 0 {
			return "0"
		}
		return trimDec(rows[0]["resources"].(map[string]any)["amount"].(string))
	}
	cash := func(doc, acc, cp, flow, amount string) string {
		return create(doc, map[string]any{"cash_account": acc, "counterparty": cp, "flow_item": flow, "amount": amount, "comment": ""}, nil)
	}
	rows := func(qty, price string) map[string]any {
		return map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty, "price": price, "amount": savdoAmount(qty, price)}}}
	}

	// Kirim 10 x 100 = 1000 -> ta'minotchiga qarzimiz -1000.
	p := create("Purchase", map[string]any{"supplier": supplier, "warehouse": wh}, rows("10", "100.00"))
	mustPost("Purchase", p, "2026-01-05T09:00:00Z")
	if got := balance("Settlements", "counterparty", supplier); got != "-1000" {
		t.Errorf("ta'minotchi qarzi = %s, kutilgan -1000", got)
	}
	// Sotuv 4 x 150 = 600 -> xaridor bizga +600.
	s := create("Sale", map[string]any{"customer": customer, "warehouse": wh}, rows("4", "150.00"))
	mustPost("Sale", s, "2026-01-06T09:00:00Z")
	if got := balance("Settlements", "counterparty", customer); got != "600" {
		t.Errorf("xaridor qarzi = %s, kutilgan 600", got)
	}

	// Sotuv asosida pul kirimi — summa va kontragent to'ldiriladi.
	resp, fill := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/CashIn/based-on", map[string]any{"source": "Sale", "source_id": s})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("based-on: %d %v", resp.StatusCode, fill)
	}
	if h := fill["header"].(map[string]any); h["counterparty"] != customer || trimDec(h["amount"].(string)) != "600" {
		t.Errorf("CashIn based-on header = %v", h)
	}

	// Xaridor 600 to'ladi -> qarzi 0, kassada 600.
	mustPost("CashIn", cash("CashIn", kassa, customer, fromCustomer, "600.00"), "2026-01-07T09:00:00Z")
	if got := balance("Settlements", "counterparty", customer); got != "0" {
		t.Errorf("to'lovdan keyin xaridor qarzi = %s", got)
	}
	if got := balance("Cash", "cash_account", kassa); got != "600" {
		t.Errorf("kassa = %s, kutilgan 600", got)
	}

	// Bugungi sana (operativ) bilan kassadan ortiqcha to'lov — rad etiladi.
	now := time.Now().Format("2006-01-02T15:04:05") + "Z"
	tooMuch := cash("CashOut", kassa, supplier, toSupplier, "700.00")
	code, body := post("CashOut", tooMuch, now)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body["error"].(string), "yetarli emas") {
		t.Fatalf("ortiqcha to'lov: 422 kutilgandi, %d %v", code, body)
	}
	// 400 to'lov ta'minotchiga -> qarzimiz -600, kassada 200.
	mustPost("CashOut", cash("CashOut", kassa, supplier, toSupplier, "400.00"), now)
	if got := balance("Settlements", "counterparty", supplier); got != "-600" {
		t.Errorf("ta'minotchi qarzi = %s, kutilgan -600", got)
	}
	// Ijara (xarajat) — qarz yozilmaydi.
	mustPost("CashOut", cash("CashOut", kassa, landlord, rent, "50.00"), now)
	if got := balance("Settlements", "counterparty", landlord); got != "0" {
		t.Errorf("ijara qarz yozdi: %s", got)
	}
	// Boshqa daromad — kirimda ruxsat, chiqimda rad. Izoh ixtiyoriy (optional: true) — berilmaydi.
	noComment := create("CashIn", map[string]any{"cash_account": kassa, "counterparty": landlord, "flow_item": otherIncome, "amount": "10.00"}, nil)
	mustPost("CashIn", noComment, now)
	if code, body := post("CashOut", cash("CashOut", kassa, landlord, otherIncome, "1.00"), now); code != http.StatusUnprocessableEntity {
		t.Errorf("daromad moddasi chiqimda: 422 kutilgandi, %d %v", code, body)
	}
	if got := balance("Cash", "cash_account", kassa); got != "160" {
		t.Errorf("kassa = %s, kutilgan 600-400-50+10 = 160", got)
	}

	// Kassadan bankka 100.
	tr := create("CashTransfer", map[string]any{"from_account": kassa, "to_account": bank, "amount": "100.00"}, nil)
	mustPost("CashTransfer", tr, now)
	if k, b := balance("Cash", "cash_account", kassa), balance("Cash", "cash_account", bank); k != "60" || b != "100" {
		t.Errorf("o'tkazmadan keyin kassa=%s bank=%s, kutilgan 60/100", k, b)
	}
	same := create("CashTransfer", map[string]any{"from_account": kassa, "to_account": kassa, "amount": "1.00"}, nil)
	if code, _ := post("CashTransfer", same, now); code != http.StatusUnprocessableEntity {
		t.Errorf("o'ziga o'tkazma: 422 kutilgandi, %d", code)
	}

	// Pul oqimi: ijara moddasi bo'yicha 50 chiqim.
	resp2, flows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/CashFlow?flow_item="+rent, nil)
	if resp2.StatusCode != http.StatusOK || len(flows) != 1 || flows[0]["movement_kind"] != "expense" || trimDec(flows[0]["amount"].(string)) != "50" {
		t.Errorf("CashFlow ijara: %d %v", resp2.StatusCode, flows)
	}
}
