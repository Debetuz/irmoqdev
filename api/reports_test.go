package api

import (
	"github.com/shopspring/decimal"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Hisobotlar (2026-09-18) — demo sxemaning `reports/` fayllari ustida, SQLite
// va Postgres'da. Guruhlash/yig'ish decimal (aniq), shartli formatlash
// qoidalari serverda hisoblanadi.

func TestSQLite_Reports_DemoSchema(t *testing.T) { runReports(t, testServerSQLiteDemo(t, fixedNow)) }

func TestIntegration_Reports_DemoSchema(t *testing.T) {
	runReports(t, testServerPostgresDemo(t, fixedNow))
}

func reportRows(t *testing.T, body map[string]any) []map[string]any {
	t.Helper()
	raw, _ := body["rows"].([]any)
	out := make([]map[string]any, len(raw))
	for i, r := range raw {
		out[i] = r.(map[string]any)
	}
	return out
}

func runReports(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	mkItem := func(title, price string) string {
		resp, it := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": title, "unit": unit["id"], "price": price})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("item: %d %v", resp.StatusCode, it)
		}
		return it["id"].(string)
	}
	itemA := mkItem("A tovar", "12000.50")
	itemB := mkItem("B tovar", "300.25")
	cp := demoCounterparty(t, ts, "Kontragent")

	doc := func(kind string, header map[string]any, item, qty string) {
		t.Helper()
		resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+kind, map[string]any{
			"header": header, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty, "price": "100.00"}}},
		})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", kind, resp.StatusCode, body)
		}
		// O'tgan sana — operativ emas, qoldiq tekshirilmaydi (manfiyga tushishi mumkin).
		resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+kind+"/"+body["id"].(string)+"/post", map[string]any{"period": "2026-01-10T10:00:00Z"})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", kind, resp.StatusCode, body)
		}
	}
	doc("Receipt", map[string]any{"supplier": cp}, itemA, "10.000")
	doc("Receipt", map[string]any{"supplier": cp}, itemA, "5.500")
	doc("Receipt", map[string]any{"supplier": cp}, itemB, "3.000")
	doc("Sale", map[string]any{"customer": cp}, itemA, "20.000")

	// ---- Guruhlangan hisobot: harakatlar tovar bo'yicha yig'iladi ----
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("StockByItem: %d %v", resp.StatusCode, body)
	}
	rows := reportRows(t, body)
	if len(rows) != 2 {
		t.Fatalf("2 ta tovar guruhi kutilgandi: %v", rows)
	}
	byItem := map[string]map[string]any{}
	for _, r := range rows {
		byItem[r["cells"].(map[string]any)["item"].(string)] = r
	}
	a, b := byItem[itemA], byItem[itemB]
	if a == nil || b == nil {
		t.Fatalf("guruhlar: %v", byItem)
	}
	// A: 10 + 5.5 - 20 = -4.5 (manfiy -> danger), B: +3
	if q := trimDec(a["cells"].(map[string]any)["quantity"].(string)); q != "-4.5" {
		t.Errorf("A yig'indisi -4.5 bo'lishi kerak, olingani %s", q)
	}
	if a["styles"].(map[string]any)["quantity"] != "danger" {
		t.Errorf("manfiy qoldiq danger uslubini olishi kerak: %v", a["styles"])
	}
	if b["styles"] != nil {
		t.Errorf("B ga uslub tegmasligi kerak: %v", b["styles"])
	}
	// Jami: -4.5 + 3 = -1.5, scale 3 saqlanadi.
	totals := body["totals"].(map[string]any)
	if got := totals["quantity"].(string); got != "-1.500" {
		t.Errorf("jami -1.500 kutilgandi, olingani %s", got)
	}
	if ch, _ := body["chart"].(map[string]any); ch == nil || ch["type"] != "bar" || ch["label"] != "item" || ch["value"] != "quantity" {
		t.Errorf("chart ta'rifi javobda bo'lishi kerak: %v", body["chart"])
	}
	if body["source_rows"].(float64) != 4 {
		t.Errorf("manba qatorlari 4 ta bo'lishi kerak: %v", body["source_rows"])
	}

	// ---- Filtr: faqat bitta tovar ----
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem?item="+itemB, nil)
	if resp.StatusCode != http.StatusOK || len(reportRows(t, body)) != 1 {
		t.Fatalf("item filtri: %d %v", resp.StatusCode, body)
	}
	if got := body["totals"].(map[string]any)["quantity"].(string); got != "3.000" {
		t.Errorf("filtrlangan jami 3.000 kutilgandi: %s", got)
	}

	// ---- Ish vaqtidagi guruhlash (2026-12-01, O8) ----
	// Guruhsiz: har harakat alohida qator, jami o'zgarmaydi.
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem?_group=&_totals=quantity", nil)
	if resp.StatusCode != http.StatusOK || body["grouped"] != false || len(reportRows(t, body)) < 3 {
		t.Fatalf("guruhsiz: %d %v", resp.StatusCode, body["rows"])
	}
	// Oy bo'yicha (item o'rniga) — bitta oy qatori, diagramma tashlanadi (item ustuni yo'q).
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem?_group=period:month&_totals=quantity", nil)
	if resp.StatusCode != http.StatusOK || len(reportRows(t, body)) != 1 || body["chart"] != nil {
		t.Fatalf("oy bo'yicha: %d %v chart=%v", resp.StatusCode, body["rows"], body["chart"])
	}
	// Excel ham shu variant bilan.
	if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem?format=xlsx&_group=period:month&_totals=quantity", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("xlsx variant: %d", resp.StatusCode)
	}
	for _, bad := range []string{"_group=quantity&_totals=quantity", "_group=item&_totals=", "_group=zzz&_totals=quantity", "_group=item:week&_totals=quantity", "_group=item&_totals=item"} {
		if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem?"+bad, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: 400 kutilgandi, %d", bad, resp.StatusCode)
		}
	}

	// ---- Pivot (2026-12-01): tovar x harakat turi, kataklarda miqdor ----
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem?_group=item,movement_kind&_totals=quantity&_pivot=movement_kind", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pivot: %d %v", resp.StatusCode, body)
	}
	var pcols []string
	labels := map[string]string{}
	for _, c := range body["columns"].([]any) {
		cm := c.(map[string]any)
		pcols = append(pcols, cm["name"].(string))
		if syn, ok := cm["synonyms"].(map[string]any); ok {
			labels[cm["name"].(string)], _ = syn["ru"].(string)
		}
	}
	if strings.Join(pcols, ",") != "item,pv_0,pv_1,pv_total" || labels["pv_0"] != "Расход" || labels["pv_1"] != "Приход" {
		t.Fatalf("pivot ustunlari = %v %v", pcols, labels)
	}
	prow := map[string]map[string]any{}
	for _, r := range reportRows(t, body) {
		c := r["cells"].(map[string]any)
		prow[c["item"].(string)] = c
	}
	if a := prow[itemA]; a["pv_0"] != "-20.000" || a["pv_1"] != "15.500" || a["pv_total"] != "-4.500" {
		t.Errorf("A qatori = %v", a)
	}
	if b := prow[itemB]; b["pv_0"] != nil || b["pv_1"] != "3.000" {
		t.Errorf("B qatori = %v", b)
	}
	if tot := body["totals"].(map[string]any); tot["pv_total"] != "-1.500" || tot["pv_1"] != "18.500" {
		t.Errorf("pivot jami = %v", tot)
	}
	if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem?_pivot=zzz", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri pivot: %d", resp.StatusCode)
	}
	if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem?format=xlsx&_group=item,movement_kind&_totals=quantity&_pivot=movement_kind", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("pivot xlsx: %d", resp.StatusCode)
	}

	// ---- Guruhlanmagan ro'yxat: spravochnik, narx kamayishi bo'yicha ----
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/ItemPrices", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ItemPrices: %d %v", resp.StatusCode, body)
	}
	rows = reportRows(t, body)
	if len(rows) != 2 || rows[0]["cells"].(map[string]any)["title"] != "A tovar" {
		t.Fatalf("narx bo'yicha kamayish tartibi: %v", rows)
	}
	if rows[0]["styles"].(map[string]any)["price"] != "warn" || rows[1]["styles"] != nil {
		t.Errorf("faqat >=10000 warn olishi kerak: %v", rows)
	}
	if got := body["totals"].(map[string]any)["price"].(string); got != "12300.75" {
		t.Errorf("narx jami 12300.75 kutilgandi: %s", got)
	}

	// ---- O'chirishga belgilangan element hisobotga kirmaydi ----
	if resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items/"+itemB+"/deletion-mark", map[string]any{"deleted": true}); resp.StatusCode != http.StatusOK {
		t.Fatalf("deletion-mark: %d", resp.StatusCode)
	}
	_, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/ItemPrices", nil)
	if len(reportRows(t, body)) != 1 {
		t.Errorf("belgilangan element ko'rinmasligi kerak: %v", body["rows"])
	}

	// ---- Xatolar ----
	if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/Yoq", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum hisobot: 404 kutilgandi, %d", resp.StatusCode)
	}
	if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByItem?zzz=1", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum filtr: 400 kutilgandi, %d", resp.StatusCode)
	}

	// ---- /metadata hisobotlar ro'yxatini beradi ----
	_, meta := doJSON(t, http.MethodGet, ts.URL+"/api/v1/metadata", nil)
	reports, _ := meta["reports"].([]any)
	if len(reports) != 7 {
		t.Errorf("/metadata 7 ta hisobot ko'rsatishi kerak: %v", meta["reports"])
	}

	// ---- Buxgalteriya registri manbasi: provodkalar debet hisob bo'yicha ----
	// Kirimlar: Dt 2910 = 1000 + 550 + 300; sotuv: Dt 4010 = 2000 (narx 100.00).
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/JournalByDebit", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("JournalByDebit: %d %v", resp.StatusCode, body)
	}
	rows = reportRows(t, body)
	if len(rows) != 2 {
		t.Fatalf("2 ta debet hisob kutilgandi: %v", rows)
	}
	if got := trimDec(body["totals"].(map[string]any)["amount"].(string)); got != "3850" {
		t.Errorf("provodkalar jami 3850 kutilgandi: %s", got)
	}
	if cols := body["columns"].([]any); cols[0].(map[string]any)["ref_kind"] != "chart" {
		t.Errorf("debit_account hisoblar rejasiga havola bo'lishi kerak: %v", cols[0])
	}

	// ---- Davr bo'yicha guruhlash va sana oralig'i (2026-09-18) ----
	// Fevralda B tovar +1.000 (yanvardagilar yuqorida tekshirildi).
	resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt", map[string]any{
		"header": map[string]any{"supplier": cp}, "sections": map[string]any{"rows": []map[string]any{{"item": itemB, "quantity": "1.000", "price": "100.00"}}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("fevral hujjati: %d %v", resp.StatusCode, body)
	}
	if resp, body = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/Receipt/"+body["id"].(string)+"/post", map[string]any{"period": "2026-02-05T10:00:00Z"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("fevral post: %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByMonth", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("StockByMonth: %d %v", resp.StatusCode, body)
	}
	rows = reportRows(t, body)
	if len(rows) != 2 || rows[0]["cells"].(map[string]any)["period"] != "2026-01" || rows[1]["cells"].(map[string]any)["period"] != "2026-02" {
		t.Fatalf("oylar tartibi: %v", rows)
	}
	if q := rows[0]["cells"].(map[string]any)["quantity"].(string); q != "-1.500" {
		t.Errorf("yanvar jami -1.500 kutilgandi: %s", q)
	}
	if q := rows[1]["cells"].(map[string]any)["quantity"].(string); q != "1.000" {
		t.Errorf("fevral jami 1.000 kutilgandi: %s", q)
	}
	if cols := body["columns"].([]any); cols[0].(map[string]any)["type"] != "string" {
		t.Errorf("davr ustuni string turida chiqishi kerak: %v", cols[0])
	}

	// ---- RegisterTurnover manbasi: oy bo'yicha kirim/chiqim/aylanma (2026-09-19) ----
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockTurnoverByMonth", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("StockTurnoverByMonth: %d %v", resp.StatusCode, body)
	}
	rows = reportRows(t, body)
	if len(rows) != 2 || rows[0]["cells"].(map[string]any)["period"] != "2026-01" || rows[1]["cells"].(map[string]any)["period"] != "2026-02" {
		t.Fatalf("turnover oylar: %v", rows)
	}
	jan, feb := rows[0]["cells"].(map[string]any), rows[1]["cells"].(map[string]any)
	if jan["quantity_turnover"] != "-1.500" || feb["quantity_turnover"] != "1.000" || feb["quantity_receipt"] != "1.000" || feb["quantity_expense"] != "0.000" {
		t.Errorf("turnover qiymatlari: yanvar=%v fevral=%v", jan, feb)
	}
	jr, _ := decimal.NewFromString(jan["quantity_receipt"].(string))
	je, _ := decimal.NewFromString(jan["quantity_expense"].(string))
	if !jr.Sub(je).Equal(decimal.RequireFromString("-1.500")) {
		t.Errorf("yanvar: kirim %s - chiqim %s != -1.500", jr, je)
	}
	if tot := body["totals"].(map[string]any); tot["quantity_turnover"] != "-0.500" {
		t.Errorf("aylanma jami -0.500 kutilgandi: %v", tot)
	}
	// balances: true — har oy uchun boshlang'ich va oxirgi qoldiq (2026-09-19).
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockBalancesByMonth", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("StockBalancesByMonth: %d %v", resp.StatusCode, body)
	}
	rows = reportRows(t, body)
	if len(rows) != 2 {
		t.Fatalf("balances hisoboti: %v", rows)
	}
	jan, feb = rows[0]["cells"].(map[string]any), rows[1]["cells"].(map[string]any)
	if jan["quantity_opening"] != "0.000" || jan["quantity_closing"] != "-1.500" || feb["quantity_opening"] != "-1.500" || feb["quantity_closing"] != "-0.500" {
		t.Errorf("oylik qoldiqlar: yanvar=%v fevral=%v", jan, feb)
	}
	// "Итого": boshlang'ich = birinchi davr, oxirgi = so'nggi davr (davrlar yig'indisi emas).
	if tot := body["totals"].(map[string]any); tot["quantity_opening"] != "0.000" || tot["quantity_closing"] != "-0.500" {
		t.Errorf("boshlang'ich/oxirgi jami: %v", tot)
	}

	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockTurnoverByMonth?moment__from=2026-02-01T00:00:00Z", nil)
	if resp.StatusCode != http.StatusOK || len(reportRows(t, body)) != 1 {
		t.Fatalf("moment__from: %d %v", resp.StatusCode, body)
	}
	for _, q := range []string{"?moment__from=kecha", "?zzz=1", "?moment__from=2026-03-01T00:00:00Z&moment__to=2026-01-01T00:00:00Z"} {
		if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockTurnoverByMonth"+q, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("StockTurnoverByMonth%s: %d, kutilgan 400", q, resp.StatusCode)
		}
	}

	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByMonth?period__from=2026-02-01T00:00:00Z", nil)
	if resp.StatusCode != http.StatusOK || len(reportRows(t, body)) != 1 {
		t.Fatalf("period__from: %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByMonth?period__to=2026-01-31T23:59:59Z", nil)
	if resp.StatusCode != http.StatusOK || len(reportRows(t, body)) != 1 || reportRows(t, body)[0]["cells"].(map[string]any)["period"] != "2026-01" {
		t.Fatalf("period__to: %d %v", resp.StatusCode, body)
	}
	if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByMonth?quantity__from=1", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("decimal oraliq: 400 kutilgandi, %d", resp.StatusCode)
	}
	if resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/reports/StockByMonth?zzz__from=1", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum oraliq maydoni: 400 kutilgandi, %d", resp.StatusCode)
	}
}
