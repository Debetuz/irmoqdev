package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// "Savdo" 6-bosqich (2026-12-01): xaridor buyurtmasi (rezerv), ta'minotchiga buyurtma,
// ixtiyoriy havola (Sale.order, Purchase.supplier_order).

func TestSQLite_Savdo_Orders(t *testing.T)      { runSavdoOrders(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Savdo_Orders(t *testing.T) { runSavdoOrders(t, testServerPostgresSavdo(t)) }

func runSavdoOrders(t *testing.T, ts *httptest.Server) {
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
	wh := mk("Warehouses", map[string]any{"title": "Ombor"})
	sup := mk("Counterparties", map[string]any{"title": "Ta'minotchi", "tin": "100000001"})
	cusA := mk("Counterparties", map[string]any{"title": "A", "tin": "100000002"})
	cusB := mk("Counterparties", map[string]any{"title": "B", "tin": "100000003"})

	type row map[string]any
	line := func(qty, price string, extra ...string) row {
		r := row{"item": item, "quantity": qty, "price": price, "amount": savdoAmount(qty, price)}
		for i := 0; i+1 < len(extra); i += 2 {
			r[extra[i]] = extra[i+1]
		}
		return r
	}
	create := func(doc string, header map[string]any, rows ...row) string {
		t.Helper()
		resp, got := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+doc, map[string]any{"header": header, "sections": map[string]any{"rows": rows}})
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
	bal := func(reg, qs, res string) string {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/"+reg+"/balances?hide_zero=true&"+qs, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %v", reg, resp.StatusCode, rows)
		}
		if len(rows) == 0 {
			return "0"
		}
		return trimDec(rows[0]["resources"].(map[string]any)[res].(string))
	}

	// Ta'minotchiga buyurtma 20 -> kirim buyurtma asosida, 15 keladi -> 5 kutilmoqda.
	so := create("SupplierOrder", map[string]any{"supplier": sup, "warehouse": wh}, line("20", "100.00"))
	mustPost("SupplierOrder", so, "2026-01-02T09:00:00Z")
	resp, fill := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Purchase/based-on", map[string]any{"source": "SupplierOrder", "source_id": so})
	if resp.StatusCode != http.StatusOK || fill["header"].(map[string]any)["supplier_order"] != so {
		t.Fatalf("Purchase based-on: %d %v", resp.StatusCode, fill)
	}
	p := create("Purchase", map[string]any{"supplier": sup, "warehouse": wh, "supplier_order": so}, line("15", "100.00"))
	mustPost("Purchase", p, "2026-01-05T09:00:00Z")
	if got := bal("OrdersToReceive", "supplier_order="+so, "quantity"); got != "5" {
		t.Errorf("kutilayotgan kirim = %s, kutilgan 5", got)
	}
	// Buyurtmasiz kirim (supplier_order berilmagan) — ham o'tadi.
	mustPost("Purchase", create("Purchase", map[string]any{"supplier": sup, "warehouse": wh}, line("5", "100.00")), "2026-01-05T10:00:00Z")
	// Ombor: 20.

	// A buyurtmasi 12, rezerv 12.
	oa := create("CustomerOrder", map[string]any{"customer": cusA, "warehouse": wh}, line("12", "150.00", "reserve", "12"))
	mustPost("CustomerOrder", oa, "2026-01-06T09:00:00Z")
	if got := bal("Reserves", "customer_order="+oa, "quantity"); got != "12" {
		t.Errorf("rezerv = %s", got)
	}
	// B buyurtmasi rezerv 9 — bo'sh qoldiq 20 - 12 = 8 -> rad.
	ob := create("CustomerOrder", map[string]any{"customer": cusB, "warehouse": wh}, line("9", "150.00", "reserve", "9"))
	if code, b := post("CustomerOrder", ob, "2026-01-06T10:00:00Z"); code != http.StatusUnprocessableEntity || !strings.Contains(b["error"].(string), "Недостаточно свободного остатка для резерва") {
		t.Errorf("ortiqcha rezerv: 422 kutilgandi, %d %v", code, b)
	}
	// Buyurtmasiz sotuv 9 — bo'sh 8 -> rad; 8 -> o'tadi.
	if code, b := post("Sale", create("Sale", map[string]any{"customer": cusB, "warehouse": wh}, line("9", "150.00")), "2026-01-07T09:00:00Z"); code != http.StatusUnprocessableEntity || !strings.Contains(b["error"].(string), "в резерве") {
		t.Errorf("rezervdagi tovar sotildi: %d %v", code, b)
	}
	mustPost("Sale", create("Sale", map[string]any{"customer": cusB, "warehouse": wh}, line("8", "150.00")), "2026-01-07T10:00:00Z")

	// A buyurtmasi asosida sotuv: jo'natilmagan 12 to'ldiriladi; 10 jo'natamiz.
	resp, fill = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/based-on", map[string]any{"source": "CustomerOrder", "source_id": oa})
	if resp.StatusCode != http.StatusOK || fill["header"].(map[string]any)["customer_order"] != oa {
		t.Fatalf("Sale based-on: %d %v", resp.StatusCode, fill)
	}
	if rows := fill["sections"].(map[string]any)["rows"].([]any); len(rows) != 1 || trimDec(rows[0].(map[string]any)["quantity"].(string)) != "12" {
		t.Errorf("to'ldirilgan qatorlar = %v", rows)
	}
	// Boshqa xaridor nomidan — rad.
	if code, _ := post("Sale", create("Sale", map[string]any{"customer": cusB, "warehouse": wh, "customer_order": oa}, line("1", "150.00")), "2026-01-08T09:00:00Z"); code != http.StatusUnprocessableEntity {
		t.Errorf("boshqa xaridor buyurtmasi: 422 kutilgandi, %d", code)
	}
	sa := create("Sale", map[string]any{"customer": cusA, "warehouse": wh, "customer_order": oa}, line("10", "150.00"))
	mustPost("Sale", sa, "2026-01-08T10:00:00Z")
	if q, r := bal("OrdersToShip", "customer_order="+oa, "quantity"), bal("Reserves", "customer_order="+oa, "quantity"); q != "2" || r != "2" {
		t.Errorf("jo'natishdan keyin: buyurtma qoldig'i %s, rezerv %s (kutilgan 2/2)", q, r)
	}
	if got := bal("Stock", "warehouse="+wh, "quantity"); got != "2" {
		t.Errorf("ombor = %s, kutilgan 2", got)
	}
	// Sotuvni bekor qilish — buyurtma va rezerv qaytadi.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+sa+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unpost: %d %v", resp.StatusCode, b)
	}
	if q, r := bal("OrdersToShip", "customer_order="+oa, "quantity"), bal("Reserves", "customer_order="+oa, "quantity"); q != "12" || r != "12" {
		t.Errorf("bekor qilgandan keyin: %s/%s", q, r)
	}

	// Hisobotlar: jo'natiladigan buyurtma va bo'sh qoldiq (ombor 12, rezerv 12 -> bo'sh 0).
	resp, rep := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/OrdersToShipReport", nil)
	if resp.StatusCode != http.StatusOK || len(rep["rows"].([]any)) != 1 {
		t.Errorf("OrdersToShipReport: %d %v", resp.StatusCode, rep)
	}
	resp, rep = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/ReservesReport", nil)
	if resp.StatusCode != http.StatusOK || len(rep["rows"].([]any)) != 1 {
		t.Fatalf("ReservesReport: %d %v", resp.StatusCode, rep)
	}
	if c := rep["rows"].([]any)[0].(map[string]any)["cells"].(map[string]any); trimDec(c["stock"].(string)) != "12" || trimDec(c["free"].(string)) != "0" {
		t.Errorf("ReservesReport qatori = %v", c)
	}
	// S1 (2026-12-01): buyurtmani yopish — 10 jo'natildi, 2 qolgan va rezerv 2 bo'shaydi.
	mustPost("Sale", sa, "2026-01-08T10:00:00Z")
	resp, cfill := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/OrderClosing/based-on", map[string]any{"source": "CustomerOrder", "source_id": oa})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("OrderClosing based-on: %d %v", resp.StatusCode, cfill)
	}
	resp, cl := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/OrderClosing", map[string]any{"header": cfill["header"], "sections": map[string]any{}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("OrderClosing: %d %v", resp.StatusCode, cl)
	}
	closing := cl["id"].(string)
	mustPost("OrderClosing", closing, "2026-01-09T09:00:00Z")
	if q, r := bal("OrdersToShip", "customer_order="+oa, "quantity"), bal("Reserves", "customer_order="+oa, "quantity"); q != "0" || r != "0" {
		t.Errorf("yopilgandan keyin: buyurtma qoldig'i %s, rezerv %s (kutilgan 0/0)", q, r)
	}
	// Ikkinchi marta yopib bo'lmaydi (qoldiq yo'q).
	resp, cl2 := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/OrderClosing", map[string]any{"header": cfill["header"], "sections": map[string]any{}})
	if code, _ := post("OrderClosing", cl2["id"].(string), "2026-01-09T10:00:00Z"); resp.StatusCode != http.StatusCreated || code != http.StatusUnprocessableEntity {
		t.Errorf("takroriy yopish: %d / %d", resp.StatusCode, code)
	}
	// Yopishni bekor qilish — qoldiq va rezerv qaytadi.
	if resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/OrderClosing/"+closing+"/unpost", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("closing unpost: %d %v", resp.StatusCode, b)
	}
	if q, r := bal("OrdersToShip", "customer_order="+oa, "quantity"), bal("Reserves", "customer_order="+oa, "quantity"); q != "2" || r != "2" {
		t.Errorf("yopish bekor qilingach: %s/%s (kutilgan 2/2)", q, r)
	}

	// Jurnallar metadata'da.
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	if js, _ := meta["journals"].([]any); len(js) != 3 {
		t.Errorf("journals = %v", meta["journals"])
	}
}
