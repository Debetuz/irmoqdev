package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// O102: Savdo skriptlari har qatorga alohida sörov yubormaydi. Natija ikkala bazada bir xil, sörovlar soni qatorlar soniga
// boğliq emas (SQLite'da sanaladi).
func TestSQLite_SavdoBatch(t *testing.T) {
	var n atomic.Int64
	runSavdoBatch(t, testServerSQLiteSavdoWith(t, func(s *Server) { s.Store = countQueries{s.Store.(*sqlite.Engine), &n} }), &n)
}
func TestIntegration_SavdoBatch(t *testing.T) {
	runSavdoBatch(t, testServerPostgresSavdo(t), new(atomic.Int64))
}

type countQueries struct {
	*sqlite.Engine
	n *atomic.Int64
}

func (c countQueries) RunQuery(ctx context.Context, plan *storage.PlanQuery, args map[string]any, opts storage.QueryOptions) (*storage.QueryResult, error) {
	c.n.Add(1)
	return c.Engine.RunQuery(ctx, plan, args, opts)
}

func runSavdoBatch(t *testing.T, ts *httptest.Server, count *atomic.Int64) {
	type m = map[string]any
	call := func(method, path string, body any, want int) m {
		t.Helper()
		resp, b := doJSON(t, method, ts.URL+"/api/v1"+path, body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d %v", method, path, resp.StatusCode, b)
		}
		return b
	}
	mk := func(cat string, b m) string {
		t.Helper()
		return call(http.MethodPost, "/catalogs/"+cat, b, http.StatusCreated)["id"].(string)
	}
	post := func(doc, period string, header m, rows ...any) string {
		t.Helper()
		id := call(http.MethodPost, "/documents/"+doc, m{"header": header, "sections": m{"rows": rows}}, http.StatusCreated)["id"].(string)
		call(http.MethodPost, "/documents/"+doc+"/"+id+"/post", m{"period": period}, http.StatusOK)
		return id
	}
	queries := func(f func()) int64 {
		from := count.Load()
		f()
		return count.Load() - from
	}
	unit, wh := mk("Units", m{"title": "dona"}), mk("Warehouses", m{"title": "Ombor"})
	cp := mk("Counterparties", m{"title": "Hamkor", "tin": "100000200"})
	cash := mk("CashAccounts", m{"title": "Kassa", "kind": "cash"})
	usd := mk("Currencies", m{"code": "USD", "title": "Dollar"})
	call(http.MethodPut, "/constants", m{"values": m{"main_warehouse": wh, "retail_customer": cp, "main_cash_account": cash}, "version": 1}, http.StatusOK)
	var item []string
	add := func(n int) {
		for range n {
			k := len(item)
			item = append(item, mk("Items", m{"title": fmt.Sprintf("T%02d", k), "sku": fmt.Sprintf("S%02d", k), "unit": unit, "ikpu": "02001001001000000", "package_code": "1209885"}))
		}
	}
	add(5)
	box := mk("ItemUnits", m{"owner": item[2], "title": "Quti", "ratio": "12"})
	row := func(i int, qty, price, amount string) m {
		return m{"item": item[i], "quantity": qty, "price": price, "amount": amount}
	}
	boxed := row(2, "1", "24000", "24000")
	boxed["pack"] = box
	call(http.MethodPost, "/info-registers/ExchangeRates", m{"period": "2026-02-01T00:00:00Z", "currency": usd, "rate": "12500"}, http.StatusCreated)
	// T00 - kirimi yöq; T01 - keyingi kirim yutadi; T02 - qutida; T03 - dollarda (registr kursi), bir hujjatda ikki narx: oxirgi qator; T04 - narxi bekor qilingan (0).
	post("Purchase", "2026-02-10T09:00:00Z", m{"supplier": cp, "warehouse": wh}, row(1, "10", "1100", "11000"), boxed, row(4, "10", "500", "5000"))
	post("Purchase", "2026-02-01T09:00:00Z", m{"supplier": cp, "warehouse": wh}, row(1, "10", "900", "9000")) // keyin kiritilgan, lekin sanasi eski
	post("Purchase", "2026-02-11T09:00:00Z", m{"supplier": cp, "warehouse": wh, "currency": usd}, row(3, "5", "1.30", "6.50"), row(3, "5", "1.37", "6.85"))
	post("PriceSetup", "2026-02-12T09:00:00Z", m{}, m{"item": item[0], "price": "70"}, m{"item": item[1], "price": "1500"}, m{"item": item[4], "price": "0"})
	post("PriceSetup", "2026-02-20T09:00:00Z", m{}, m{"item": item[1], "price": "1600"})

	form := func(path string, body m) string {
		t.Helper()
		var out []string
		for _, r := range call(http.MethodPost, "/documents/PriceSetup/"+path, body, http.StatusOK)["sections"].(m)["rows"].(m)["rows"].([]any) {
			r, title := r.(m), "-"
			for i, id := range item {
				if r["item"] == id {
					title = fmt.Sprintf("T%02d", i)
				}
			}
			out = append(out, fmt.Sprint(title, " ", r["cost"], " ", r["old_price"], " ", r["price"]))
		}
		return strings.Join(out, "\n")
	}
	fill := func() string {
		return form("command", m{"command": "fill_items", "header": m{"date": "2026-02-15T10:00:00Z"}, "sections": m{"rows": []any{}}})
	}
	first := queries(func() {
		if got, want := fill(), "T00 <nil> 70 70\nT01 1100 1500 1500\nT02 2000 <nil> 0\nT03 17125 <nil> 0\nT04 500 <nil> 0"; got != want {
			t.Errorf("hamma tovar:\n%s\nkutilgan:\n%s", got, want)
		}
	})
	// Sana böş - hozirgi narx; böş qator va qölda yozilgan narx özgarmaydi, takror tovar ham joyida.
	if got, want := form("on-change", m{"field": "price_type", "header": m{"date": ""}, "sections": m{"rows": []any{m{"item": item[1], "price": ""}, m{"item": "", "price": ""}, m{"item": item[1], "price": "5"}}}}),
		"T01 1100 1600 1600\n- <nil> <nil> <nil>\nT01 1100 1600 5"; got != want {
		t.Errorf("narx turi almaşdi:\n%s\nkutilgan:\n%s", got, want)
	}
	// Taşqi dastur id'ni katta harfda yuborsa ham narx topiladi va tovar yagona yozuvda qaytadi (O236).
	if got := form("on-change", m{"field": "price_type", "header": m{"date": ""}, "sections": m{"rows": []any{m{"item": strings.ToUpper(item[1]), "price": ""}}}}); got != "T01 1100 1600 1600" {
		t.Errorf("katta harfli id: %s", got)
	}

	// Kassa: T01 da 20 ta, 19 tasi buyurtmaga band; T04 da 10 ta. Xato çekdagi BIRINÇI yetmagan tovarni aytadi.
	order := row(1, "19", "1", "19")
	order["reserve"] = "19"
	post("CustomerOrder", "2026-02-21T09:00:00Z", m{"customer": cp, "warehouse": wh}, order)
	term := mk("PosTerminals", m{"title": "Kassa 1", "warehouse": wh, "provider": "test"})
	check := func(want int, rows ...any) string {
		t.Helper()
		total := 0
		for _, r := range rows {
			var q int
			_, _ = fmt.Sscan(r.(m)["quantity"].(string), &q)
			total += q * 100
		}
		id := call(http.MethodPost, "/documents/PosReceipt", m{"header": m{"terminal": term, "cash": fmt.Sprint(total), "card": "0"}, "sections": m{"rows": rows}}, http.StatusCreated)["id"].(string)
		return fmt.Sprint(call(http.MethodPost, "/documents/PosReceipt/"+id+"/external/prepare", m{}, want)["error"])
	}
	pos := func(i int, qty string) any { return m{"item": item[i], "quantity": qty, "price": "100"} }
	one := queries(func() { check(http.StatusOK, pos(4, "1")) })
	three := queries(func() { check(http.StatusOK, pos(4, "10"), pos(1, "1"), pos(3, "10")) })
	if got := check(http.StatusUnprocessableEntity, pos(4, "6"), pos(1, "1"), pos(4, "5"), pos(0, "1")); !strings.Contains(got, "T04 - нужно 11, свободно 10") {
		t.Errorf("ikki qatorga bölingan tovar: %s", got)
	}
	if got := check(http.StatusUnprocessableEntity, pos(1, "2"), pos(0, "1")); !strings.Contains(got, "T01 - нужно 2, свободно 1") {
		t.Errorf("band qoldiq: %s", got)
	}
	if got := check(http.StatusUnprocessableEntity, pos(0, "1")); !strings.Contains(got, "T00 - нужно 1, свободно 0") {
		t.Errorf("qoldiği yöq tovar: %s", got)
	}

	// Internet-dökon: tartib saqlanadi, takror SKU ham mumkin, yöq SKU nomi bilan aytiladi.
	shop := func(want int, skus ...any) m {
		t.Helper()
		var rows []any
		for _, s := range skus {
			rows = append(rows, m{"sku": s, "quantity": "2", "price": "10.50"})
		}
		code, b, _ := hsDo(t, http.MethodPost, ts.URL+"/hs/Shop/orders", string(mustJSON(t, m{"customer_tin": "100000200", "rows": rows})))
		if code != want {
			t.Fatalf("buyurtma: %d %v", code, b)
		}
		return b
	}
	small := queries(func() { shop(http.StatusCreated, "S03") })
	var res m
	big := queries(func() { res = shop(http.StatusCreated, "S03", "S01", "S03", "S04") })
	doc := call(http.MethodGet, "/documents/CustomerOrder/"+res["created"].([]any)[0].(m)["id"].(string), nil, http.StatusOK)
	var got []string
	for _, r := range doc["sections"].(m)["rows"].([]any) {
		got = append(got, r.(m)["item"].(string))
	}
	if want := []string{item[3], item[1], item[3], item[4]}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("buyurtma qatorlari: %v, kutilgan %v", got, want)
	}
	if b := shop(http.StatusUnprocessableEntity, "S01", "YOQ"); !strings.Contains(fmt.Sprint(b["error"]), "topilmadi: YOQ") {
		t.Errorf("yöq SKU: %v", b)
	}

	add(20)
	// Kassada qatorga 5 ta sörov fiskal çek yiğişniki (packages/kassa: nom, ştrixkod, QQS); qoldiq sörovlari qatorga boğliq emas.
	if more := queries(func() { fill() }); more != first || three-one > 2*5 || big != small {
		t.Errorf("sörovlar soni qatorga boğliq: hamma tovar %d -> %d, kassa %d -> %d, dökon %d -> %d", first, more, one, three, small, big)
	}
	t.Logf("sörovlar: hamma tovar %d, kassa %d, dökon %d", first, one, small)
}
