package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopspring/decimal"
)

// B42 (2026-12-01): Savdo QQS - soliq rejimi konstantasi, qatorlarda QQS, VatTurnover registri,
// umumiy rejimda tannarx va tushum QQSsiz.

func TestSQLite_SavdoVat(t *testing.T)      { runSavdoVat(t, testServerSQLiteSavdo(t)) }
func TestIntegration_SavdoVat(t *testing.T) { runSavdoVat(t, testServerPostgresSavdo(t)) }

func runSavdoVat(t *testing.T, ts *httptest.Server) {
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
	free := mk("Items", map[string]any{"title": "Kitob", "sku": "K", "unit": unit, "vat_rate": "0"})
	wh := mk("Warehouses", map[string]any{"title": "Asosiy"})
	sup := mk("Counterparties", map[string]any{"title": "Taminotchi", "tin": "100000001"})
	cust := mk("Counterparties", map[string]any{"title": "Xaridor", "tin": "100000002"})

	setRegime := func(regime string) {
		t.Helper()
		_, c := doJSON(t, http.MethodGet, ts.URL+"/api/v1/constants", nil)
		if resp, b := doJSON(t, http.MethodPut, ts.URL+"/api/v1/constants", map[string]any{"values": map[string]any{"tax_regime": regime}, "version": c["version"]}); resp.StatusCode != http.StatusOK {
			t.Fatalf("tax_regime: %d %v", resp.StatusCode, b)
		}
	}
	onChange := func(doc, field string, row map[string]any) map[string]any {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc+"/on-change", map[string]any{
			"field": field, "header": map[string]any{"warehouse": wh}, "row": row})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("on-change %s: %d %v", field, resp.StatusCode, got)
		}
		r, _ := got["row"].(map[string]any)
		return r
	}
	eq := func(got any, want string) bool {
		s, _ := got.(string)
		d, err := decimal.NewFromString(s)
		return err == nil && d.Equal(decimal.RequireFromString(want))
	}

	// Standart rejim - aylanmadan soliq: QQS hisoblanmaydi.
	if r := onChange("Sale", "rows.price", map[string]any{"item": item, "quantity": "2", "price": "112.00"}); r["vat_amount"] != nil {
		t.Errorf("aylanma rejimida QQS = %v", r)
	}
	setRegime("general_vat")
	r := onChange("Sale", "rows.price", map[string]any{"item": item, "quantity": "5", "price": "168.00"})
	if !eq(r["vat_rate"], "12") || !eq(r["vat_amount"], "90") || !eq(r["amount"], "840") {
		t.Errorf("umumiy rejim on_change = %v", r)
	}
	if r := onChange("Sale", "rows.price", map[string]any{"item": free, "quantity": "1", "price": "50.00"}); !eq(r["vat_rate"], "0") || !eq(r["vat_amount"], "0") {
		t.Errorf("0%% tovar = %v", r)
	}

	post := func(name string, header map[string]any, rows []map[string]any) (int, map[string]any, string) {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+name, map[string]any{"header": header, "sections": map[string]any{"rows": rows}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", name, resp.StatusCode, got)
		}
		id := got["id"].(string)
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+name+"/"+id+"/post", map[string]any{"period": "2026-01-05T09:00:00Z"})
		return resp.StatusCode, b, id
	}
	// Kirim 10 x 112 = 1120, QQS 120 -> tannarx 1000.
	if code, b, _ := post("Purchase", map[string]any{"supplier": sup, "warehouse": wh},
		[]map[string]any{{"item": item, "quantity": "10", "price": "112.00", "amount": "1120.00", "vat_rate": "12", "vat_amount": "120.00"}}); code != http.StatusOK {
		t.Fatalf("Purchase: %d %v", code, b)
	}
	// Sotuv 5 x 168 = 840, QQS 90 -> tushum 750, tannarx 500.
	code, b, sale := post("Sale", map[string]any{"customer": cust, "warehouse": wh},
		[]map[string]any{{"item": item, "quantity": "5", "price": "168.00", "amount": "840.00", "vat_rate": "12", "vat_amount": "90.00"}})
	if code != http.StatusOK {
		t.Fatalf("Sale: %d %v", code, b)
	}
	// Qaytarish 1 x 168, QQS 18.
	if code, b, _ := post("CustomerReturn", map[string]any{"customer": cust, "warehouse": wh, "sale": sale},
		[]map[string]any{{"item": item, "quantity": "1", "price": "168.00", "vat_rate": "12", "vat_amount": "18.00"}}); code != http.StatusOK {
		t.Fatalf("CustomerReturn: %d %v", code, b)
	}

	sum := func(reg, res string, filter string) decimal.Decimal {
		t.Helper()
		resp, list := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/"+reg+"?limit=1000"+filter, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", reg, resp.StatusCode)
		}
		s := decimal.Zero
		for _, m := range list {
			v := decimal.RequireFromString(m[res].(string))
			if m["movement_kind"] == "expense" {
				v = v.Neg()
			}
			s = s.Add(v)
		}
		return s
	}
	checks := []struct {
		name string
		got  decimal.Decimal
		want string
	}{
		{"Batches (tannarx QQSsiz, 1000 - 500 + 100 qaytgan)", sum("Batches", "amount", ""), "600"},
		{"GrossProfit tushum QQSsiz (750 - 150)", sum("GrossProfit", "revenue", ""), "600"},
		{"QQS output (90 - 18)", sum("VatTurnover", "vat", "&vat_kind=output"), "72"},
		{"QQS input", sum("VatTurnover", "vat", "&vat_kind=input"), "120"},
		{"Xaridor qarzi QQS bilan (840 - 168)", sum("Settlements", "amount", "&counterparty="+cust), "672"},
	}
	for _, c := range checks {
		if !c.got.Equal(decimal.RequireFromString(c.want)) {
			t.Errorf("%s = %s, kutilgan %s", c.name, c.got, c.want)
		}
	}

	// Aylanmadan soliq rejimida QQSli sotuv rad etiladi.
	setRegime("turnover")
	if code, b, _ := post("Sale", map[string]any{"customer": cust, "warehouse": wh},
		[]map[string]any{{"item": item, "quantity": "1", "price": "168.00", "amount": "168.00", "vat_rate": "12", "vat_amount": "18.00"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("aylanma rejimida QQS: %d %v, 422 kutilgandi", code, b)
	}
}
