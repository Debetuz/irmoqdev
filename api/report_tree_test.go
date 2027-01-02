package api

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/query"
	"github.com/Debetuz/irmoqdev/storage"
)

// treeLines - daraxt matnda: guruh "daraja nom: jamlanmalar", qator "- kataklar".
func treeLines(tr *placedTotals) string {
	var out []string
	var walk func(n *query.TotalsNode, pad string)
	walk = func(n *query.TotalsNode, pad string) {
		for _, c := range n.Children {
			out = append(out, fmt.Sprintf("%s%v: %v", pad, c.Key, c.Totals))
			walk(c, pad+" ")
		}
		for _, r := range n.Rows {
			out = append(out, fmt.Sprintf("%s- %v", pad, r))
		}
	}
	walk(tr.Root, "")
	return strings.Join(append(out, fmt.Sprintf("= %v", tr.Root.Totals)), "\n")
}

func buildTree(t *testing.T, rep *metadata.ReportDef, recs []storage.Record, dims []string, hidden map[string]bool) (string, map[string]any) {
	t.Helper()
	res, rows, err := buildReportResult(rep, recs, len(recs), dims)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := reportTree(rep, rows, recs, dims, hidden)
	if err != nil {
		t.Fatal(err)
	}
	if tr == nil {
		return "", res
	}
	for i, f := range tr.Fields {
		if got, want := fmt.Sprint(tr.Root.Totals[i]), fmt.Sprint(res["totals"].(map[string]any)[f.Name]); got != want {
			t.Errorf("%s: daraxt ildizi %s, umumiy jami %s", f.Name, got, want)
		}
	}
	return treeLines(tr), res
}

// Foiz har darajada yiğindidan qayta hisoblanadi, guruhlar ham hisobot tartibida (öz jamisi böyiça) turadi.
func TestReportTree_RatiosAndOrder(t *testing.T) {
	rep, err := savdoSchema(t).Reports["ProfitByCustomer"].Regroup([]string{"customer", "item"}, []string{"revenue", "cost"})
	if err != nil {
		t.Fatal(err)
	}
	rec := func(customer, item, revenue, cost string) storage.Record {
		return storage.Record{Fields: map[string]any{"customer": customer, "item": item, "revenue": revenue, "cost": cost}}
	}
	recs := []storage.Record{
		rec("Ali", "non", "100.00", "50.00"), rec("Vali", "non", "500.00", "430.00"),
		rec("Ali", "sut", "300.00", "270.00"), rec("Vali", "sut", "100.00", "40.00"), rec("Ali", "non", "100.00", "50.00"),
	}
	// Jami foyda teng (130): eng foydali qatori birinçi kelgan Ali oldin.
	got, _ := buildTree(t, rep, recs, nil, nil)
	want := `Ali: [500.00 370.00 130.00 26.0]
 - [Ali non 200.00 100.00 100.00 50.0]
 - [Ali sut 300.00 270.00 30.00 10.0]
Vali: [600.00 470.00 130.00 21.7]
 - [Vali non 500.00 430.00 70.00 14.0]
 - [Vali sut 100.00 40.00 60.00 60.0]
= [1100.00 840.00 260.00 23.6]`
	if got != want {
		t.Errorf("daraxt:\n%s\nkutilgan:\n%s", got, want)
	}
	// Valining foydasi oşdi, eng foydali qator esa hali ham Aliniki: guruhlar qatoriga emas, jamisiga qarab turadi.
	recs = append(recs, rec("Vali", "suv", "10.00", "0.00"))
	if got, _ = buildTree(t, rep, recs, nil, nil); !strings.HasPrefix(got, "Vali: [610.00 470.00 140.00 23.0]") {
		t.Errorf("guruhlar öz jamisi böyiça turmadi:\n%s", got)
	}
}

// Qoldiq yiğilmaydi: har tovarning boşi birinçi davridan, oxiri sönggisidan. Keyinroq boşlangan tovarning boşlanğiç qoldiği
// umumiy jamida ham bor (ilgari u faqat eng birinçi davrdan olinib, tuşib qolardi).
func TestReportTree_BalancesNotSummed(t *testing.T) {
	rep, err := demoSchema(t).Reports["StockBalancesByMonth"].Regroup([]string{"item", "period"}, []string{"quantity_opening", "quantity_receipt", "quantity_expense", "quantity_closing"})
	if err != nil {
		t.Fatal(err)
	}
	rec := func(period, item, open, in, out, end string) storage.Record {
		return storage.Record{Fields: map[string]any{"period": period, "item": item, "quantity_opening": open, "quantity_receipt": in, "quantity_expense": out, "quantity_closing": end}}
	}
	recs := []storage.Record{
		rec("2026-01", "non", "0.000", "10.000", "0.000", "10.000"),
		rec("2026-02", "non", "10.000", "0.000", "4.000", "6.000"),
		rec("2026-02", "sut", "7.000", "2.000", "0.000", "9.000"),
	}
	rep.Sort = nil
	got, _ := buildTree(t, rep, recs, []string{"item"}, nil)
	want := `non: [0.000 10.000 4.000 6.000]
 - [non 2026-01 0.000 10.000 0.000 10.000]
 - [non 2026-02 10.000 0.000 4.000 6.000]
sut: [7.000 2.000 0.000 9.000]
 - [sut 2026-02 7.000 2.000 0.000 9.000]
= [7.000 12.000 4.000 15.000]`
	if got != want {
		t.Errorf("daraxt:\n%s\nkutilgan:\n%s", got, want)
	}
}

// Daraxt ustunlarining turi bor (sörovli hisobotdagidek), davr böyiça guruhlangani - matn.
func TestReportTree_ColumnTypes(t *testing.T) {
	rep, err := demoSchema(t).Reports["StockByItem"].Regroup([]string{"item", "period:month"}, []string{"quantity"})
	if err != nil {
		t.Fatal(err)
	}
	recs := []storage.Record{{Fields: map[string]any{"item": "non", "period": fixedNow, "quantity": "1.000"}}}
	_, rows, err := buildReportResult(rep, recs, len(recs), nil)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := reportTree(rep, rows, recs, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range append(tr.Columns, tr.Totals...) {
		got = append(got, c.Name+" "+c.Type.String()+" "+c.Ref)
	}
	if want := "item uuid Catalog.Items|period string |quantity decimal(18,3) |quantity decimal(18,3) "; strings.Join(got, "|") != want {
		t.Errorf("turlar: %q, kutilgan %q", strings.Join(got, "|"), want)
	}
}

// Drill qoidasi faqat ustunlari natijada bor bölsa beriladi; svod jadvalda ham işlaydi.
func TestReportResult_DrillFollowsColumns(t *testing.T) {
	rep := *demoSchema(t).Reports["StockByItem"]
	rep.Drill = []metadata.ReportDrill{{Column: "item", Open: "Report.X", Kind: "report", Name: "X", Filter: map[string]string{"item": "item"}},
		{Column: "period", Open: "Report.X", Kind: "report", Name: "X"}, {Column: "quantity", Open: "Report.X", Kind: "report", Name: "X", Filter: map[string]string{"period": "period"}}}
	recs := []storage.Record{{Fields: map[string]any{"item": "non", "period": fixedNow, "quantity": "1.000"}}}
	rules := func(group []string, pivot string) string {
		t.Helper()
		r, err := rep.Regroup(group, []string{"quantity"})
		if err == nil && pivot != "" {
			r, err = r.WithPivot(pivot, "quantity")
		}
		if err != nil {
			t.Fatal(err)
		}
		res, _, err := buildReportResult(r, recs, len(recs), nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		list, _ := res["drill"].([]map[string]any)
		for _, d := range list {
			out = append(out, fmt.Sprint(d["column"]))
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct{ group, pivot, want string }{
		{"item,period:month", "", "item period quantity"}, {"item", "", "item"}, {"item,period:month", "period", "item"}, {"item,period:month", "item", "period"},
	} {
		if got := rules(strings.Split(c.group, ","), c.pivot); got != c.want {
			t.Errorf("%s / %s: %q, kutilgan %q", c.group, c.pivot, got, c.want)
		}
	}
}

// Öçiq opsiya yaşirgan maydon daraja bölmaydi; bitta maydonli, guruhsiz va svod hisobotda daraxt yöq.
func TestReportTree_WhenNone(t *testing.T) {
	base := savdoSchema(t).Reports["StockByItem"]
	recs := []storage.Record{{Fields: map[string]any{"item": "non", "variant": nil, "quantity": "1.000"}}, {Fields: map[string]any{"item": "sut", "variant": nil, "quantity": "2.000"}}}
	if got, _ := buildTree(t, base, recs, nil, nil); got == "" {
		t.Error("ikki maydonda daraxt kutilgandi")
	}
	if got, _ := buildTree(t, base, recs, nil, map[string]bool{"variant": true}); got != "" {
		t.Errorf("yaşirin maydon daraja boldi:\n%s", got)
	}
	for _, group := range [][]string{{"item"}, nil} {
		rep, err := base.Regroup(group, []string{"quantity"})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := buildTree(t, rep, recs, nil, nil); got != "" {
			t.Errorf("%v: daraxt kutilmagandi:\n%s", group, got)
		}
	}
	rep, err := base.WithPivot("variant", "quantity")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := buildTree(t, rep, recs, nil, nil); got != "" {
		t.Errorf("svodda daraxt kutilmagandi:\n%s", got)
	}
}

func TestSQLite_ReportTree(t *testing.T) { runReportTree(t, testServerSQLiteDemo(t, fixedNow)) }
func TestIntegration_ReportTree(t *testing.T) {
	runReportTree(t, testServerPostgresDemo(t, fixedNow))
}

// API: uç darajada har tugun jamisi bolalari yiğindisiga, ildiz umumiy jamiga teng; Excel qatorlari daraxt tartibida.
func runReportTree(t *testing.T, ts *httptest.Server) {
	_, unit := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Units", map[string]any{"title": "dona"})
	cp := demoCounterparty(t, ts, "Kontragent")
	post := func(kind, party, item, qty, at string) {
		t.Helper()
		resp, b := doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+kind, map[string]any{
			"header": map[string]any{party: cp}, "sections": map[string]any{"rows": []map[string]any{{"item": item, "quantity": qty, "price": "100.00"}}}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("%s: %d %v", kind, resp.StatusCode, b)
		}
		if resp, b = doJSON(t, http.MethodPost, ts.URL+"/api/v1/documents/"+kind+"/"+b["id"].(string)+"/post", map[string]any{"period": at}); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s post: %d %v", kind, resp.StatusCode, b)
		}
	}
	for i, title := range []string{"Non", "Sut"} {
		_, it := doJSON(t, http.MethodPost, ts.URL+"/api/v1/catalogs/Items", map[string]any{"title": title, "unit": unit["id"], "price": "1.00"})
		id := it["id"].(string)
		post("Receipt", "supplier", id, fmt.Sprintf("%d.500", 10+i), "2026-01-10T10:00:00Z")
		post("Receipt", "supplier", id, "2.000", "2026-02-10T10:00:00Z")
		post("Sale", "customer", id, "3.250", "2026-02-11T10:00:00Z")
	}

	const path = "/api/v1/reports/StockByItem?_group=period:month,item,movement_kind&_totals=quantity"
	resp, body := doJSON(t, http.MethodGet, ts.URL+path, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %v", resp.StatusCode, body)
	}
	tr, _ := body["query_totals"].(map[string]any)
	if tr == nil {
		t.Fatalf("daraxt yöq: %v", body)
	}
	if fmt.Sprint(tr["totals_levels"]) != "[period item]" {
		t.Errorf("darajalar: %v", tr["totals_levels"])
	}
	list := func(v any) []any { l, _ := v.([]any); return l }
	var excel []string
	nodes := 0
	var check func(n map[string]any) decimal.Decimal
	check = func(n map[string]any) decimal.Decimal {
		nodes++
		if key := n["key"]; key != nil {
			excel = append(excel, list(n["totals"])[0].(string))
		}
		sum := decimal.Zero
		for _, c := range list(n["children"]) {
			sum = sum.Add(check(c.(map[string]any)))
		}
		for _, r := range list(n["rows"]) {
			cells := list(r)
			excel = append(excel, cells[len(cells)-1].(string))
			sum = sum.Add(decimal.RequireFromString(cells[len(cells)-1].(string)))
		}
		own := decimal.RequireFromString(list(n["totals"])[0].(string))
		if !own.Equal(sum) {
			t.Errorf("%v: jami %s, ostidagilar yiğindisi %s", n["key"], own, sum)
		}
		return own
	}
	root := check(tr["root"].(map[string]any))
	if total := body["totals"].(map[string]any)["quantity"]; !root.Equal(decimal.RequireFromString("19.5")) || total != "19.500" {
		t.Errorf("umumiy jami 19.500 kutilgandi: %s, %v", root, total)
	}
	if nodes != 1+2+4 {
		t.Errorf("tugunlar: %d", nodes)
	}

	xr, err := http.Get(ts.URL + path + "&format=xlsx&lang=uz-Latn")
	if err != nil {
		t.Fatal(err)
	}
	defer xr.Body.Close()
	raw, _ := io.ReadAll(xr.Body)
	sheet, err := xlsx.Read(raw, 100)
	if err != nil {
		t.Fatalf("xlsx: %d %v", xr.StatusCode, err)
	}
	var got []string
	for _, r := range sheet[1:] {
		got = append(got, r[len(r)-1])
	}
	if want := strings.Join(append(excel, "19.500"), " "); strings.Join(got, " ") != want {
		t.Errorf("Excel: %s\nkutilgan: %s", strings.Join(got, " "), want)
	}
	if first := sheet[1]; first[0] != "2026-01" || sheet[2][1] != "Non" {
		t.Errorf("guruh nomlari: %v, %v", sheet[1], sheet[2])
	}
}
