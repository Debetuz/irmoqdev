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

// Savdo 2.0 xarakteristikalari ikkala bazada: `Stock` jamlanmali va `variant` ixtiyoriy ölçov (NULL), şuning uçun
// xarakteristikali va xarakteristikasiz tovar bitta registrda. Töliq ssenariy - configs/savdo/tests/variants.tengo.
func TestSQLite_Savdo_Variants(t *testing.T)      { runSavdoVariants(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Savdo_Variants(t *testing.T) { runSavdoVariants(t, testServerPostgresSavdo(t)) }

func runSavdoVariants(t *testing.T, ts *httptest.Server) {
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
	// Opsiya öçiq: maydon va maʼlumotnoma interfeysda yöq; yoqilgandan keyin bor.
	hasVariant := func() bool {
		return strings.Contains(fmt.Sprint(call(http.MethodGet, "/metadata", nil, http.StatusOK)["catalogs"]), "ItemVariants")
	}
	if hasVariant() {
		t.Error("opsiya öçiq, lekin ItemVariants /metadata da bor")
	}
	call(http.MethodPut, "/constants", map[string]any{"values": map[string]any{"use_variants": true},
		"version": call(http.MethodGet, "/constants", nil, http.StatusOK)["version"]}, http.StatusOK)
	if !hasVariant() {
		t.Error("opsiya yoqilgan, lekin ItemVariants /metadata da yöq")
	}

	unit := mk("Units", map[string]any{"title": "dona"})
	wh := mk("Warehouses", map[string]any{"title": "Ombor"})
	cp := mk("Counterparties", map[string]any{"title": "Hamkor"})
	shirt := mk("Items", map[string]any{"title": "Köylak", "sku": "VR-1", "unit": unit})
	pen := mk("Items", map[string]any{"title": "Ruçka", "sku": "VR-2", "unit": unit})
	red := mk("ItemVariants", map[string]any{"owner": shirt, "title": "Qizil"})
	blue := mk("ItemVariants", map[string]any{"owner": shirt, "title": "Kök"})
	row := func(item, variant, qty, price, amount string) map[string]any {
		r := map[string]any{"item": item, "quantity": qty, "price": price, "amount": amount}
		if variant != "" {
			r["variant"] = variant
		}
		return r
	}
	post := func(doc, period string, want int, header map[string]any, rows ...map[string]any) (string, map[string]any) {
		t.Helper()
		id := call(http.MethodPost, "/documents/"+doc, map[string]any{"header": header, "sections": map[string]any{"rows": rows}}, http.StatusCreated)["id"].(string)
		return id, call(http.MethodPost, "/documents/"+doc+"/"+id+"/post", map[string]any{"period": period}, want)
	}
	balance := func(item, variant string) string {
		t.Helper()
		sum := "0"
		resp, rows := doJSONArray(t, http.MethodGet, base+"/registers/Stock/balances?item="+item, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("qoldiq: %d", resp.StatusCode)
		}
		for _, m := range rows {
			if v, _ := m["key"].(map[string]any)["variant"].(string); v == variant {
				sum = strings.TrimSuffix(fmt.Sprint(m["resources"].(map[string]any)["quantity"]), ".000")
			}
		}
		return sum
	}
	check := func(label string, want ...string) {
		t.Helper()
		if got := []string{balance(shirt, red), balance(shirt, blue), balance(pen, "")}; fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: qizil, kök, ruçka = %v, kutilgan %v", label, got, want)
		}
	}
	buy := map[string]any{"supplier": cp, "warehouse": wh}
	sell := map[string]any{"customer": cp, "warehouse": wh}
	post("Purchase", "2026-03-01T09:00:00Z", http.StatusOK, buy, row(shirt, red, "10", "100", "1000"), row(shirt, blue, "5", "120", "600"), row(pen, "", "20", "1", "20"))
	post("Purchase", "2026-03-02T09:00:00Z", http.StatusOK, buy, row(pen, "", "20", "1", "20"), row(shirt, red, "1", "100", "100")) // şu oyning özida: jamlanma qatori yangilanadi
	check("kirim", "11", "5", "40")
	sale, _ := post("Sale", "2026-03-03T09:00:00Z", http.StatusOK, sell, row(shirt, red, "4", "200", "800"), row(pen, "", "15", "2", "30"))
	check("sotuv", "7", "5", "25")
	if _, b := post("Sale", "2026-03-04T09:00:00Z", http.StatusUnprocessableEntity, sell, row(shirt, blue, "6", "200", "1200")); !strings.Contains(fmt.Sprint(b), "Köylak (Kök)") {
		t.Errorf("xabarda xarakteristika nomi yöq: %v", b)
	}
	if _, b := post("Sale", "2026-03-04T10:00:00Z", http.StatusUnprocessableEntity, sell, row(shirt, "", "1", "200", "200")); !strings.Contains(fmt.Sprint(b), "Не выбрана характеристика") {
		t.Errorf("tanlanmagan xarakteristika: %v", b)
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
	if all := fmt.Sprintf("%q", grid); !strings.Contains(all, `"Köylak Qizil"`) || !strings.Contains(all, `"Ruçka"`) {
		t.Errorf("Excel blankda xarakteristika: %s", all)
	}
	if resp, b := doJSON(t, http.MethodPost, base+"/documents/Sale/"+sale+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("bekor qiliş: %d %v", resp.StatusCode, b)
	}
	check("bekor qilingandan keyin", "11", "5", "40")
}
