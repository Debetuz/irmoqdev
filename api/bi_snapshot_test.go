package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// BI-1 (0.30): dataset nusxasi - Excel/CSV, işlov skripti, http, 1C (lookup bilan), holat, xatoda eski nusxa qoladi,
// so'rov tilida Dataset.X (nusxa va jonli), reglament böyiça yangilaş.
var biSnapFS = fstest.MapFS{
	"app.yaml": &fstest.MapFile{Data: []byte("kind: app\nhttp_endpoints:\n  - {name: shop}\nonec_sources:\n  - {name: buh}\n")},
	"catalogs/clients.yaml": &fstest.MapFile{Data: []byte(`kind: catalog
name: Clients
attributes:
  - {name: title, type: string, length: 100}
  - {name: onec_id, type: string, length: 36, optional: true}
indexes:
  - {fields: [onec_id], unique: true}
onec:
  source: buh
  object: Catalog_Контрагенты
  key: onec_id
  fields:
    title: Description
`)},
	"datasets/prices.yaml": &fstest.MapFile{Data: []byte(`kind: dataset
name: Prices
source: excel
fields:
  - {name: code, type: string, length: 20, from: "Код"}
  - {name: price, type: decimal, precision: 18, scale: 2, from: "Цена"}
  - {name: day, type: timestamp, from: "Дата"}
date_field: day
measures:
  total: SUM(price)
  n: COUNT(*)
`)},
	"datasets/plan.yaml": &fstest.MapFile{Data: []byte(`kind: dataset
name: Plan
source: script
date_field: d
fields:
  - {name: k, type: string, length: 20}
  - {name: v, type: decimal, precision: 18, scale: 2}
  - {name: d, type: timestamp}
measures:
  total: SUM(v)
  total_py: PREV_YEAR(total)
`)},
	"datasets/shop.yaml": &fstest.MapFile{Data: []byte(`kind: dataset
name: ShopSales
source: http
http: {endpoint: shop, path: /sales, rows: data.items}
refresh: "0 6 * * *"
fields:
  - {name: name, type: string, length: 50}
  - {name: amount, type: decimal, precision: 18, scale: 2, from: sum.value}
measures:
  revenue: SUM(amount)
`)},
	"datasets/unf.yaml": &fstest.MapFile{Data: []byte(`kind: dataset
name: Unf
source: onec
onec: {source: buh, object: AccumulationRegister_Продажи, order_by: "Recorder_Key"}
date_field: period
fields:
  - {name: period, type: timestamp, from: Period}
  - {name: client, type: ref, ref: Catalog.Clients, from: Контрагент_Key, lookup: onec}
  - {name: amount, type: decimal, precision: 18, scale: 2, from: Сумма}
measures:
  revenue: SUM(amount)
`)},
	"datasets/live.yaml": &fstest.MapFile{Data: []byte("kind: dataset\nname: LiveClients\nquery: |\n  SELECT c.title AS title FROM Catalog.Clients AS c\nmeasures:\n  n: COUNT(*)\n")},
	"processors/fill_plan.yaml": &fstest.MapFile{Data: []byte(`kind: processor
name: FillPlan
script_inline: |
  dataset.put("Plan", [
    {k: "a", v: decimal("10.50"), d: "2026-11-05T00:00:00Z"},
    {k: "b", v: "4.25", d: "2026-11-20T00:00:00Z"},
    {k: "a", v: decimal("7"), d: "2025-11-10T00:00:00Z"}
  ])
`)},
}

func TestSQLite_BISnapshot(t *testing.T) {
	reg, err := metadata.LoadFS(biSnapFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	runBISnapshot(t, reg, func(mod func(*Server)) *httptest.Server { return testServerSQLiteReg(t, reg, nil, mod) })
}

func TestIntegration_BISnapshot(t *testing.T) {
	reg, err := metadata.LoadFS(biSnapFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	runBISnapshot(t, reg, func(mod func(*Server)) *httptest.Server { return testServerPostgresReg(t, reg, nil, mod) })
}

func runBISnapshot(t *testing.T, reg *metadata.SchemaRegistry, server func(func(*Server)) *httptest.Server) {
	var shopCalls atomic.Int32
	shop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		shopCalls.Add(1)
		_, _ = w.Write([]byte(`{"data": {"items": [{"name": "Qovun", "sum": {"value": 1500.75}}, {"name": "Tarvuz", "sum": {"value": "99.25"}}]}}`))
	}))
	defer shop.Close()
	one := &fake1CData{rows: map[string][]map[string]any{}}
	oneSrv := fake1CSync(t, one)
	var srv *Server
	now := time.Date(2026, 12, 8, 6, 0, 30, 0, time.UTC)
	ts := server(func(s *Server) { srv = s; s.Now = func() time.Time { return now } })
	base := ts.URL + "/api/v1"
	query := func(ds string, body map[string]any) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, "POST", base+"/bi/datasets/"+ds+"/query", "", body)
	}
	cell := func(b map[string]any, row int, col string) any {
		return b["rows"].([]any)[row].(map[string]any)["cells"].(map[string]any)[col]
	}

	// Yuklanmagan nusxa - 409.
	if code, b := query("Prices", map[string]any{"measures": []string{"total"}}); code != http.StatusConflict || b["code"] != "no_snapshot" {
		t.Fatalf("yuklanmagan: %d %v", code, b)
	}
	// Excel (CSV): sarlavhalar from böyiça, son vergul bilan ham.
	csv := "Код;Цена;Дата\nA1;10,50;05.11.2026\nB2;\"1 200.00\";2026-11-06\n\n"
	refresh := func(ds string, body any) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, "POST", base+"/bi/datasets/"+ds+"/refresh", "", body)
	}
	file := func(name, data string) map[string]any {
		return map[string]any{"file": map[string]any{"name": name, "data": base64.StdEncoding.EncodeToString([]byte(data))}}
	}
	if code, b := refresh("Prices", file("p.csv", csv)); code != http.StatusOK || b["rows"].(float64) != 2 {
		t.Fatalf("excel: %d %v", code, b)
	}
	if code, b := query("Prices", map[string]any{"measures": []string{"total", "n"}}); code != http.StatusOK || cell(b, 0, "total") != "1210.50" {
		t.Fatalf("excel so'rov: %d %v", code, b)
	}
	// Xato fayl - nusxa almaşmaydi, xato holatda.
	if code, b := refresh("Prices", file("p.csv", "Код;Цена;Дата\nA1;abc;05.11.2026\n")); code != http.StatusBadRequest || !strings.Contains(b["error"].(string), "son emas") {
		t.Fatalf("xato fayl: %d %v", code, b)
	}
	_, st := rbacCall(t, "GET", base+"/bi/datasets/Prices", "", nil)
	snap := st["snapshot"].(map[string]any)
	if snap["rows"].(float64) != 2 || !strings.Contains(fmt.Sprint(snap["error"]), "son emas") {
		t.Errorf("holat: %v", snap)
	}
	if code, b := refresh("Prices", file("p.csv", "Kod;Narx\n1;2\n")); code != http.StatusBadRequest || !strings.Contains(b["error"].(string), "sarlavha topilmadi") {
		t.Errorf("sarlavha: %d %v", code, b)
	}

	// Işlov skripti: dataset.put, PREV_YEAR.
	if code, b := rbacCall(t, "POST", base+"/processors/FillPlan/run", "", map[string]any{}); code != http.StatusOK || !strings.Contains(fmt.Sprint(b["log"]), "3 qator") {
		t.Fatalf("işlov: %d %v", code, b)
	}
	nov := map[string]any{"start": "2026-11-01T00:00:00Z", "end": "2026-12-01T00:00:00Z", "unit": "month"}
	if code, b := query("Plan", map[string]any{"dimensions": []string{"k"}, "measures": []string{"total", "total_py"}, "period": nov}); code != http.StatusOK ||
		cell(b, 0, "k") != "a" || cell(b, 0, "total") != "10.50" || cell(b, 0, "total_py") != "7.00" || cell(b, 1, "total") != "4.25" || cell(b, 1, "total_py") != nil {
		t.Fatalf("script so'rov: %d %v", code, b)
	}
	if code, _ := refresh("Plan", nil); code != http.StatusBadRequest {
		t.Errorf("script refresh API orqali emas: %d", code)
	}

	// http: manzil sozlamada, JSON yöli, son json.Number.
	if code, b := rbacCall(t, "PUT", base+"/http-endpoints/shop", "", map[string]any{"url": shop.URL}); code != http.StatusOK {
		t.Fatalf("endpoint: %v", b)
	}
	if code, b := refresh("ShopSales", nil); code != http.StatusOK || b["rows"].(float64) != 2 {
		t.Fatalf("http: %d %v", code, b)
	}
	if _, b := query("ShopSales", map[string]any{"measures": []string{"revenue"}}); cell(b, 0, "revenue") != "1600.00" {
		t.Errorf("http so'rov: %v", b)
	}

	// 1C: lookup: onec - GUID IRMOQ elementiga, topilmagani NULL va hisoblanadi.
	if code, b := rbacCall(t, "PUT", base+"/onec/sources/buh", "", map[string]any{"url": oneSrv.URL + "/Buh"}); code != http.StatusOK {
		t.Fatalf("1C: %v", b)
	}
	_, cl := doJSON(t, http.MethodPost, base+"/catalogs/Clients", map[string]any{"title": "Alfa", "onec_id": g(1)})
	one.set("AccumulationRegister_Продажи",
		map[string]any{"Period": "2026-11-03T10:00:00", "Контрагент_Key": g(1), "Сумма": json.Number("100.10"), "Recorder_Key": g(10)},
		map[string]any{"Period": "2026-11-04T10:00:00", "Контрагент_Key": g(1), "Сумма": json.Number("50"), "Recorder_Key": g(11)},
		map[string]any{"Period": "2026-11-05T10:00:00", "Контрагент_Key": g(2), "Сумма": json.Number("7.5"), "Recorder_Key": g(12)})
	code, b := refresh("Unf", nil)
	if code != http.StatusOK || b["rows"].(float64) != 3 || b["unmatched"].(float64) != 1 {
		t.Fatalf("1C: %d %v", code, b)
	}
	_, q := query("Unf", map[string]any{"dimensions": []string{"client"}, "measures": []string{"revenue"}, "sort": []map[string]any{{"key": "revenue", "desc": true}}})
	if cell(q, 0, "client") != cl["id"] || cell(q, 0, "revenue") != "150.10" || cell(q, 1, "client") != nil || cell(q, 1, "revenue") != "7.50" {
		t.Errorf("1C so'rov: %v", q)
	}

	// So'rov tilida Dataset.X: nusxa (havola bo'ylab o'tiş bilan) va jonli dataset.
	if code, b := rbacCall(t, "POST", base+"/query", "", map[string]any{"query": "SELECT u.client.title AS t, SUM(u.amount) AS s FROM Dataset.Unf AS u WHERE u.client IS NOT NULL GROUP BY u.client.title"}); code != http.StatusOK ||
		!strings.Contains(fmt.Sprint(b["rows"]), "Alfa") || !strings.Contains(fmt.Sprint(b["rows"]), "150.10") {
		t.Errorf("Dataset.X nusxa: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", base+"/query", "", map[string]any{"query": "SELECT COUNT(*) AS n FROM Dataset.LiveClients AS l"}); code != http.StatusOK || !strings.Contains(fmt.Sprint(b["rows"]), "1") {
		t.Errorf("Dataset.X jonli: %d %v", code, b)
	}

	// Reglament: 06:00 - ShopSales yangilanadi (bir daqiqada bir marta).
	before := shopCalls.Load()
	srv.tickJobs(context.Background()).Wait()
	srv.tickJobs(context.Background()).Wait()
	if shopCalls.Load() != before+1 {
		t.Errorf("reglament: %d ta çaqiriq", shopCalls.Load()-before)
	}
	// Röyxatda holat.
	_, list := doJSONArray(t, http.MethodGet, base+"/bi/datasets", nil)
	if len(list) != 5 {
		t.Errorf("röyxat: %d", len(list))
	}
}

func TestBIValue(t *testing.T) {
	dec := metadata.FieldDef{Type: metadata.TypeDecimal, Precision: 5, Scale: 2}
	for _, c := range []struct {
		f    metadata.FieldDef
		in   any
		want any
		err  string
	}{
		{dec, "12,345", "12.35", ""},
		{dec, json.Number("1"), "1.00", ""},
		{dec, "1234", nil, "sig'maydi"},
		{dec, 1.5, nil, "float"},
		{dec, "", nil, ""},
		{metadata.FieldDef{Type: metadata.TypeTimestamp}, "0001-01-01T00:00:00", nil, ""},
		{metadata.FieldDef{Type: metadata.TypeTimestamp}, "05.11.2026", time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC), ""},
		{metadata.FieldDef{Type: metadata.TypeUUID}, "00000000-0000-0000-0000-000000000000", nil, ""},
		{metadata.FieldDef{Type: metadata.TypeUUID}, "x", nil, "GUID"},
		{metadata.FieldDef{Type: metadata.TypeString, Length: 3}, "abcd", nil, "uzun"},
		{metadata.FieldDef{Type: metadata.TypeEnum, Values: []string{"a"}}, "b", nil, "ruxsat"},
	} {
		got, err := biValue(c.f, c.in)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%v: %q xato kutilgan, olingan %v", c.in, c.err, err)
			}
			continue
		}
		if err != nil || fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%v: %v (%v), %v kutilgan", c.in, got, err, c.want)
		}
	}
}
