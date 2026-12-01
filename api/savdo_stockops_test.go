package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// "Savdo" 3-bosqich (2026-12-01): ko'chirish, hisobdan chiqarish, inventarizatsiya,
// xaridordan qaytarish. FIFO umumiy modulda (configs/savdo/modules/fifo.tengo).

func TestSQLite_Savdo_StockOps(t *testing.T)      { runSavdoStockOps(t, testServerSQLiteSavdo(t)) }
func TestIntegration_Savdo_StockOps(t *testing.T) { runSavdoStockOps(t, testServerPostgresSavdo(t)) }

func runSavdoStockOps(t *testing.T, ts *httptest.Server) {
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
	whA := mk("Warehouses", map[string]any{"title": "A"})
	whB := mk("Warehouses", map[string]any{"title": "B"})
	supplier := mk("Counterparties", map[string]any{"title": "Ta'minotchi", "tin": "100000001"})
	customer := mk("Counterparties", map[string]any{"title": "Xaridor", "tin": "100000002"})

	create := func(doc string, header map[string]any, rows ...map[string]any) string {
		t.Helper()
		for _, r := range rows {
			r["item"] = item
			if doc == "Purchase" || doc == "Sale" {
				r["amount"] = savdoAmount(r["quantity"].(string), r["price"].(string))
			}
		}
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
	// batches — ombordagi partiyalar: "YYYY-MM-DD" -> "miqdor/summa".
	batches := func(wh string) map[string]string {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Batches/balances?hide_zero=true&warehouse="+wh, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Batches: %d %v", resp.StatusCode, rows)
		}
		out := map[string]string{}
		for _, r := range rows {
			k := r["key"].(map[string]any)["batch_date"].(string)[:10]
			res := r["resources"].(map[string]any)
			out[k] = trimDec(res["quantity"].(string)) + "/" + trimDec(res["amount"].(string))
		}
		return out
	}
	stock := func(wh string) string {
		t.Helper()
		resp, rows := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/balances?warehouse="+wh, nil)
		if resp.StatusCode != http.StatusOK || len(rows) != 1 {
			t.Fatalf("Stock: %d %v", resp.StatusCode, rows)
		}
		return trimDec(rows[0]["resources"].(map[string]any)["quantity"].(string))
	}
	r := func(kv ...string) map[string]any {
		m := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}

	mustPost("Purchase", create("Purchase", map[string]any{"supplier": supplier, "warehouse": whA}, r("quantity", "5", "price", "100.00")), "2026-01-05T09:00:00Z")
	mustPost("Purchase", create("Purchase", map[string]any{"supplier": supplier, "warehouse": whA}, r("quantity", "5", "price", "120.00")), "2026-01-09T09:00:00Z")

	// Ko'chirish A -> B, 6 dona: partiyalar sanasi va tannarxi bilan o'tadi.
	mustPost("Transfer", create("Transfer", map[string]any{"from_warehouse": whA, "to_warehouse": whB}, r("quantity", "6")), "2026-01-10T09:00:00Z")
	if a, b := batches(whA), batches(whB); len(a) != 1 || a["2026-01-09"] != "4/480" || b["2026-01-05"] != "5/500" || b["2026-01-09"] != "1/120" {
		t.Fatalf("ko'chirishdan keyin A=%v B=%v", a, b)
	}
	same := create("Transfer", map[string]any{"from_warehouse": whA, "to_warehouse": whA}, r("quantity", "1"))
	if code, _ := post("Transfer", same, "2026-01-10T10:00:00Z"); code != http.StatusUnprocessableEntity {
		t.Errorf("o'ziga ko'chirish: 422 kutilgandi, %d", code)
	}

	// Hisobdan chiqarish A, 1 dona (buzilgan) -> tannarx 120 yo'qotishga.
	wo := create("WriteOff", map[string]any{"warehouse": whA, "reason": "damage"}, r("quantity", "1"))
	mustPost("WriteOff", wo, "2026-01-11T09:00:00Z")
	if a := batches(whA); a["2026-01-09"] != "3/360" {
		t.Errorf("hisobdan chiqarishdan keyin A=%v", a)
	}

	// Inventarizatsiya A: hisobda 3, sanaldi 2 -> kamomad 1 (120).
	mustPost("Inventory", create("Inventory", map[string]any{"warehouse": whA}, r("quantity", "2", "price", "0.00")), "2026-01-12T09:00:00Z")
	if a, s := batches(whA), stock(whA); a["2026-01-09"] != "2/240" || s != "2" {
		t.Errorf("kamomaddan keyin A=%v stock=%s", a, s)
	}
	// Inventarizatsiya B: hisobda 6, sanaldi 7 -> ortiqcha 1 (narx 90), yangi partiya.
	mustPost("Inventory", create("Inventory", map[string]any{"warehouse": whB}, r("quantity", "7", "price", "90.00")), "2026-01-12T10:00:00Z")
	if b, s := batches(whB), stock(whB); b["2026-01-12"] != "1/90" || s != "7" {
		t.Errorf("ortiqchadan keyin B=%v stock=%s", b, s)
	}
	// Yo'qotishlar: shikast 120 + kamomad 120 - ortiqcha 90.
	resp, losses := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Losses", nil)
	if resp.StatusCode != http.StatusOK || len(losses) != 3 {
		t.Fatalf("Losses: %d %v", resp.StatusCode, losses)
	}

	// Sotuv B, 2 x 200 -> eng eski partiya (2026-01-05) dan 200 tannarx.
	sale := create("Sale", map[string]any{"customer": customer, "warehouse": whB}, r("quantity", "2", "price", "200.00"))
	mustPost("Sale", sale, "2026-01-13T09:00:00Z")

	// Sotuv asosida qaytarish to'ldiriladi.
	resp, fill := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/CustomerReturn/based-on", map[string]any{"source": "Sale", "source_id": sale})
	if resp.StatusCode != http.StatusOK || fill["header"].(map[string]any)["sale"] != sale {
		t.Fatalf("based-on: %d %v", resp.StatusCode, fill)
	}
	// Qaytarish 1 dona: sotuvdagi tannarx (100) bilan yangi partiya, qarz 400 - 200 = 200.
	ret := create("CustomerReturn", map[string]any{"customer": customer, "warehouse": whB, "sale": sale}, r("quantity", "1", "price", "200.00"))
	mustPost("CustomerReturn", ret, "2026-01-14T09:00:00Z")
	if b := batches(whB); b["2026-01-14"] != "1/100" {
		t.Errorf("qaytarishdan keyin B=%v", b)
	}
	resp, sett := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Settlements/balances?counterparty="+customer, nil)
	if resp.StatusCode != http.StatusOK || len(sett) != 1 || trimDec(sett[0]["resources"].(map[string]any)["amount"].(string)) != "200" {
		t.Errorf("xaridor qarzi: %d %v", resp.StatusCode, sett)
	}
	// Yana 2 dona qaytarish — sotilgan 2, qaytarilgan 1 -> rad.
	ret2 := create("CustomerReturn", map[string]any{"customer": customer, "warehouse": whB, "sale": sale}, r("quantity", "2", "price", "200.00"))
	code, body := post("CustomerReturn", ret2, "2026-01-14T10:00:00Z")
	if code != http.StatusUnprocessableEntity || !strings.Contains(body["error"].(string), "qaytarish mumkin bo'lganidan ko'p") {
		t.Errorf("ortiqcha qaytarish: 422 kutilgandi, %d %v", code, body)
	}
	// S2: bir hujjatda bir tovar ikki qatorda (1 + 1) — qolgan 1 dan oshadi -> rad.
	ret4 := create("CustomerReturn", map[string]any{"customer": customer, "warehouse": whB, "sale": sale},
		r("quantity", "1", "price", "200.00"), r("quantity", "1", "price", "200.00"))
	if code, body := post("CustomerReturn", ret4, "2026-01-14T10:30:00Z"); code != http.StatusUnprocessableEntity {
		t.Errorf("ikki qatorli ortiqcha qaytarish: 422 kutilgandi, %d %v", code, body)
	}
	// 1 dona — o'tadi; qoldiq 0, tannarx ham to'liq qaytgan.
	ret3 := create("CustomerReturn", map[string]any{"customer": customer, "warehouse": whB, "sale": sale}, r("quantity", "1", "price", "200.00"))
	mustPost("CustomerReturn", ret3, "2026-01-14T11:00:00Z")
	resp, left := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Returnable/balances?hide_zero=true&sale="+sale, nil)
	if resp.StatusCode != http.StatusOK || len(left) != 0 {
		t.Errorf("Returnable qoldig'i 0 bo'lishi kerak: %v", left)
	}
	// S3: orqa sanadagi inventarizatsiya hisob qoldig'ini HUJJAT SANASI bo'yicha oladi.
	resp, asof := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Stock/balances?warehouse="+whA+"&as_of=2026-01-15T12:00:00Z", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("as_of: %d %v", resp.StatusCode, asof)
	}
	bookA := "0"
	if len(asof) > 0 {
		bookA = trimDec(asof[0]["resources"].(map[string]any)["quantity"].(string))
	}
	mustPost("Purchase", create("Purchase", map[string]any{"supplier": supplier, "warehouse": whA}, r("quantity", "5", "price", "100.00")), "2026-01-20T09:00:00Z")
	inv := create("Inventory", map[string]any{"warehouse": whA}, r("quantity", bookA, "price", "0.00"))
	mustPost("Inventory", inv, "2026-01-15T12:00:00Z")
	if resp, moves := doJSONArray(t, http.MethodGet, ts.URL+"/api/v1/registers/Losses?recorder_id="+inv, nil); resp.StatusCode != http.StatusOK || len(moves) != 0 {
		t.Errorf("orqa sanadagi inventarizatsiya farq yozdi (keyingi kirim hisobga olingan): %v", moves)
	}

	// Qaytarish bor sotuvni bekor qilib bo'lmaydi (keyingi hujjat bloklaydi).
	if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Sale/"+sale+"/unpost", nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("qaytarishi bor sotuvni bekor qilish: 409 kutilgandi, %d", resp.StatusCode)
	}
}
