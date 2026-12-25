package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Ixtiyoriy (optional) registr ölçovi böş qolganda bazada NULL saqlanadi. 2026-12-19 gaça kalit soliştiruvi `=` / `IN`
// bilan edi - NULL hech narsaga teng emas, şuning uçun bunday kalit qoldig'i NOL öqilardi (nazorat xato rad etardi),
// Unpost şarti esa keyingi harakatni körmay, hujjatni bekor qilib yuborardi.
func optionalDimFS(totals bool) fstest.MapFS {
	totalsYAML := ""
	if totals {
		totalsYAML = "totals: {enabled: true}\n"
	}
	doc := func(name, kind, control string) string {
		return "kind: document\nname: " + name + "\nheader:\n" +
			"  - {name: counterparty, type: ref, ref: Catalog.Parties}\n" +
			"  - {name: contract, type: ref, ref: Catalog.Contracts, optional: true}\n" +
			"  - {name: amount, type: decimal, precision: 18, scale: 2}\n" +
			"post_registers: [Debts]\nscript_inline: |\n" + control +
			"  movements.Debts.add({movement_kind: \"" + kind + "\", counterparty: header.counterparty, contract: header.contract, amount: decimal(header.amount)})\n"
	}
	return fstest.MapFS{
		"catalogs/parties.yaml":   &fstest.MapFile{Data: []byte("kind: catalog\nname: Parties\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"catalogs/contracts.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Contracts\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"registers/debts.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Debts\ntype: balance\ndimensions:\n" +
			"  - {name: counterparty, type: ref, ref: Catalog.Parties}\n" +
			"  - {name: contract, type: ref, ref: Catalog.Contracts, optional: true}\n" +
			"lock_order: [counterparty, contract]\n" + totalsYAML + "resources:\n  - {name: amount, type: decimal, precision: 18, scale: 2}\n")},
		"documents/accrual.yaml": &fstest.MapFile{Data: []byte(doc("Accrual", "receipt", ""))},
		"documents/payment.yaml": &fstest.MapFile{Data: []byte(doc("Payment", "expense",
			"  debt := balances.Debts.get({counterparty: header.counterparty, contract: header.contract})\n"+
				"  if decimal(header.amount) > debt.amount {\n      reject(\"qarz yetmaydi: \" + string(debt.amount))\n  }\n"))},
	}
}

func TestSQLite_OptionalDimension_BalanceAndUnpost(t *testing.T) {
	for name, totals := range map[string]bool{"harakatlardan": false, "jamlanmadan": true} { // 0.58: totals bilan ham
		t.Run(name, func(t *testing.T) {
			reg, err := metadata.LoadFS(optionalDimFS(totals), ".")
			if err != nil {
				t.Fatal(err)
			}
			runOptionalDimension(t, testServerSQLiteReg(t, reg, nil, nil))
		})
	}
}

func TestIntegration_OptionalDimension_BalanceAndUnpost(t *testing.T) {
	for name, totals := range map[string]bool{"harakatlardan": false, "jamlanmadan": true} { // 0.58: totals bilan ham
		t.Run(name, func(t *testing.T) {
			reg, err := metadata.LoadFS(optionalDimFS(totals), ".")
			if err != nil {
				t.Fatal(err)
			}
			runOptionalDimension(t, testServerPostgresReg(t, reg, nil, nil))
		})
	}
}

func runOptionalDimension(t *testing.T, ts *httptest.Server) {
	api := ts.URL + "/api/v1/"
	create := func(path string, body map[string]any) string {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+path, body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, b)
		}
		return b["id"].(string)
	}
	post := func(doc, id, period string) (int, map[string]any) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, api+"documents/"+doc+"/"+id+"/post", map[string]any{"period": period})
		return resp.StatusCode, b
	}
	party := create("catalogs/Parties", map[string]any{"title": "Ali"})
	contract := create("catalogs/Contracts", map[string]any{"title": "Shartnoma 1"})

	// 1. Shartnomasiz (o'lchov NULL): hisoblash 100, keyin nazoratli to'lov 50 - o'tishi kerak.
	accrual := create("documents/Accrual", map[string]any{"header": map[string]any{"counterparty": party, "amount": "100.00"}})
	if code, b := post("Accrual", accrual, "2026-09-01T10:00:00Z"); code != http.StatusOK {
		t.Fatalf("hisoblash: %d %v", code, b)
	}
	pay := create("documents/Payment", map[string]any{"header": map[string]any{"counterparty": party, "amount": "50.00"}})
	if code, b := post("Payment", pay, "2026-09-02T10:00:00Z"); code != http.StatusOK {
		t.Fatalf("shartnomasiz qarz 100, to'lov 50 o'tishi kerak edi: %d %v", code, b)
	}
	// Qarzdan ortiq to'lov rad etiladi va xabarda HAQIQIY qoldiq (50) ko'rinadi.
	over := create("documents/Payment", map[string]any{"header": map[string]any{"counterparty": party, "amount": "60.00"}})
	if code, b := post("Payment", over, "2026-09-03T10:00:00Z"); code != http.StatusUnprocessableEntity || !strings.Contains(b["error"].(string), "50") {
		t.Fatalf("ortiqcha to'lov 422 va qoldiq 50 bilan rad etilishi kerak: %d %v", code, b)
	}
	// 2. Keyingi to'lov shu kalitga tayangan - hisoblashni bekor qilib bo'lmaydi.
	if resp, b := doJSON(t, http.MethodPost, api+"documents/Accrual/"+accrual+"/unpost", nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("keyingi to'lov bor - Unpost 409 bo'lishi kerak: %d %v", resp.StatusCode, b)
	}
	// 3. Shartnomali kalit alohida: qarz 30, to'lov 40 rad etiladi; shartnomasiz qoldiqqa ta'sir qilmaydi.
	acc2 := create("documents/Accrual", map[string]any{"header": map[string]any{"counterparty": party, "contract": contract, "amount": "30.00"}})
	if code, b := post("Accrual", acc2, "2026-09-04T10:00:00Z"); code != http.StatusOK {
		t.Fatalf("shartnomali hisoblash: %d %v", code, b)
	}
	pay2 := create("documents/Payment", map[string]any{"header": map[string]any{"counterparty": party, "contract": contract, "amount": "40.00"}})
	if code, b := post("Payment", pay2, "2026-09-05T10:00:00Z"); code != http.StatusUnprocessableEntity || !strings.Contains(b["error"].(string), "30") {
		t.Fatalf("shartnomali ortiqcha to'lov: %d %v", code, b)
	}
	// 4. Tartib bilan bekor qilish ishlaydi: avval to'lov, keyin hisoblash.
	if resp, b := doJSON(t, http.MethodPost, api+"documents/Payment/"+pay+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("to'lovni bekor qilish: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodPost, api+"documents/Accrual/"+accrual+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("hisoblashni bekor qilish: %d %v", resp.StatusCode, b)
	}
}
