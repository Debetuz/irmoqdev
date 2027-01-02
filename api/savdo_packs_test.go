package api

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
)

// Savdo 2.0 öramlari ikkala bazada: hujjat qutida, qoldiq donada; buyurtma asosida öram saqlanadi, işlatilgan öram
// miqdori qulflanadi, Excel blankda öram nomi bor. Töliq ssenariy - configs/savdo/tests/packs.tengo.
func TestSQLite_Savdo_Packs(t *testing.T)      { runSavdoPacks(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Savdo_Packs(t *testing.T) { runSavdoPacks(t, testServerPostgresSavdo(t)) }

func runSavdoPacks(t *testing.T, ts *httptest.Server) {
	base := ts.URL + "/api/v1"
	call := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		resp, b := doJSON(t, method, base+path, body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d %v", method, path, resp.StatusCode, b)
		}
		return b
	}
	mk := func(cat string, b map[string]any) string {
		t.Helper()
		return call(http.MethodPost, "/catalogs/"+cat, b, http.StatusCreated)["id"].(string)
	}
	wh := mk("Warehouses", map[string]any{"title": "Ombor"})
	cp := mk("Counterparties", map[string]any{"title": "Hamkor"})
	tea := mk("Items", map[string]any{"title": "Çoy", "sku": "PK-1", "unit": mk("Units", map[string]any{"title": "dona"})})
	box := mk("ItemUnits", map[string]any{"owner": tea, "title": "Quti (12)", "ratio": "12"})
	post := func(doc, period string, header, row map[string]any) string {
		t.Helper()
		id := call(http.MethodPost, "/documents/"+doc, map[string]any{"header": header, "sections": map[string]any{"rows": []map[string]any{row}}}, http.StatusCreated)["id"].(string)
		call(http.MethodPost, "/documents/"+doc+"/"+id+"/post", map[string]any{"period": period}, http.StatusOK)
		return id
	}
	row := func(qty, price, amount string) map[string]any {
		return map[string]any{"item": tea, "pack": box, "quantity": qty, "price": price, "amount": amount}
	}
	post("Purchase", "2026-03-01T09:00:00Z", map[string]any{"supplier": cp, "warehouse": wh}, row("10", "10000", "100000"))
	order := row("3", "12000", "36000")
	order["reserve"] = "1"
	o := post("CustomerOrder", "2026-03-02T09:00:00Z", map[string]any{"customer": cp, "warehouse": wh}, order)
	sale := post("Sale", "2026-03-03T09:00:00Z", map[string]any{"customer": cp, "warehouse": wh, "customer_order": o}, row("2", "12000", "24000"))

	resp, err := http.Get(base + "/registers/Stock/balances")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if b, _ := io.ReadAll(resp.Body); !strings.Contains(string(b), `"quantity":"96`) {
		t.Errorf("qoldiq donada 96 bölişi kerak: %s", b)
	}
	f := call(http.MethodPost, "/documents/Sale/based-on", map[string]any{"source": "CustomerOrder", "source_id": o}, http.StatusOK)
	left := f["sections"].(map[string]any)["rows"].([]any)
	if len(left) != 1 || left[0].(map[string]any)["pack"] != box || left[0].(map[string]any)["amount"] != "12000" {
		t.Errorf("buyurtmaning qolgan qismi: %v", left)
	}
	resp2, b := doJSON(t, http.MethodPut, base+"/catalogs/ItemUnits/"+box, map[string]any{"owner": tea, "title": "Quti (12)", "ratio": "10", "version": 1})
	if resp2.StatusCode < 400 || !strings.Contains(fmt.Sprint(b), "уже используется") {
		t.Errorf("işlatilgan öram miqdori özgardi: %d %v", resp2.StatusCode, b)
	}

	x, err := http.Get(base + "/documents/Sale/" + sale + "/print/InvoiceExcel.xlsx?lang=ru")
	if err != nil {
		t.Fatal(err)
	}
	defer x.Body.Close()
	data, _ := io.ReadAll(x.Body)
	grid, err := xlsx.Read(data, 100)
	if err != nil {
		t.Fatalf("xlsx: %v", err)
	}
	if all := fmt.Sprint(grid); !strings.Contains(all, "Çoy Quti (12)") {
		t.Errorf("Excel blankda öram yöq: %s", all)
	}
}
