package api

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/metadata"
)

// BI-2 (0.30): kind: chart - ma'lumot, drill-down (oddiy ustun va sana bo'lagi), progress/gauge maqsadi, kpi,
// oldindan köriş (admin), ruxsat (dataset o'qiş huquqi), /metadata.
var biChartFS = fstest.MapFS{
	"datasets/sales.yaml": &fstest.MapFile{Data: []byte(`kind: dataset
name: Sales
source: excel
date_field: date
fields:
  - {name: date, type: timestamp}
  - {name: region, type: string, length: 20}
  - {name: client, type: string, length: 20}
  - {name: amount, type: decimal, precision: 18, scale: 2}
  - {name: plan, type: decimal, precision: 18, scale: 2}
measures:
  revenue: SUM(amount)
  planned: SUM(plan)
  orders: COUNT(*)
`)},
	"bi_charts/by_region.yaml": &fstest.MapFile{Data: []byte(`kind: chart
name: ByRegion
dataset: Sales
type: bar
dimensions: [region]
measures: [revenue]
hierarchy: [region, "date:month", client]
sort: [{key: revenue, desc: true}]
`)},
	"bi_charts/by_month.yaml": &fstest.MapFile{Data: []byte(`kind: chart
name: ByMonth
dataset: Sales
type: combo
dimensions: ["date:month"]
measures: [revenue, {measure: orders, type: line, axis: right, labels: true}]
`)},
	"bi_charts/gauge.yaml": &fstest.MapFile{Data: []byte("kind: chart\nname: Gauge\ndataset: Sales\ntype: gauge\nmeasures: [revenue]\ntarget: {measure: planned}\n")},
	"bi_charts/prog.yaml":  &fstest.MapFile{Data: []byte("kind: chart\nname: Prog\ndataset: Sales\ntype: progress\nmeasures: [revenue]\ntarget: {value: \"500\"}\nfilters: [{field: region, op: eq, value: North}]\n")},
	"bi_charts/kpi.yaml":   &fstest.MapFile{Data: []byte("kind: chart\nname: K\ndataset: Sales\ntype: kpi\nmeasures: [revenue]\ncompare: [previous_year]\n")},
	"bi_charts/table.yaml": &fstest.MapFile{Data: []byte("kind: chart\nname: T\ndataset: Sales\ntype: table\ndimensions: [client]\nmeasures: [revenue, orders]\nbars: [revenue]\n")},
	"dashboards/d.yaml":    &fstest.MapFile{Data: []byte("kind: dashboard\nname: D\nparams:\n  - {name: period, type: period}\nwidgets:\n  - {chart: ByRegion, title: Hududlar}\n")},
	"roles/viewer.yaml":    &fstest.MapFile{Data: []byte("kind: role\nname: Viewer\npermissions:\n  datasets: {Sales: [read]}\n")},
	"roles/keeper.yaml":    &fstest.MapFile{Data: []byte("kind: role\nname: Keeper\npermissions:\n  dashboards: {D: [run]}\n")},
}

func TestSQLite_BICharts(t *testing.T) {
	reg, err := metadata.LoadFS(biChartFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	runBICharts(t, func(mod func(*Server)) *httptest.Server { return testServerSQLiteReg(t, reg, nil, mod) })
}

func TestIntegration_BICharts(t *testing.T) {
	reg, err := metadata.LoadFS(biChartFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	runBICharts(t, func(mod func(*Server)) *httptest.Server { return testServerPostgresReg(t, reg, nil, mod) })
}

func runBICharts(t *testing.T, server func(func(*Server)) *httptest.Server) {
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := server(func(s *Server) {
		s.AuthPath = authPath
		s.Now = func() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC) }
	})
	base := ts.URL + "/api/v1"
	csv := "date;region;client;amount;plan\n2026-10-05;North;A;100.00;90\n2026-11-10;North;A;200.00;150\n" +
		"2026-11-12;North;B;50.00;60\n2026-11-20;South;C;30.00;40\n2025-11-15;North;A;80.00;0\n"
	if code, b := rbacCall(t, "POST", base+"/bi/datasets/Sales/refresh", "", map[string]any{"file": map[string]any{"name": "s.csv",
		"data": base64.StdEncoding.EncodeToString([]byte(csv))}}); code != http.StatusOK {
		t.Fatalf("yuklaş: %d %v", code, b)
	}
	nov := "start=2026-11-01T00:00:00Z&end=2026-12-01T00:00:00Z&unit=month"
	get := func(tok, path string) (int, map[string]any) {
		t.Helper()
		return rbacCall(t, "GET", base+path, tok, nil)
	}
	// rows: "ölçov=qiymat" (decimal aniq soliştiriladi: yozuv shakli backend'ga qarab farq qilishi mumkin).
	rows := func(b map[string]any, dim, m string) string {
		t.Helper()
		var out []string
		rs, _ := b["rows"].([]any)
		for _, r := range rs {
			c := r.(map[string]any)["cells"].(map[string]any)
			d, err := decimal.NewFromString(fmt.Sprint(c[m]))
			if err != nil {
				t.Fatalf("%s: %v", m, c)
			}
			out = append(out, fmt.Sprint(c[dim], "=", d.String()))
		}
		return strings.Join(out, " ")
	}
	decIs := func(v any, want string) bool {
		d, err := decimal.NewFromString(fmt.Sprint(v))
		return err == nil && d.Equal(decimal.RequireFromString(want))
	}

	// Bar + saralaş, keyin drill: hudud -> oy (sana bo'lagi) -> mijoz.
	code, b := get("", "/bi/charts/ByRegion/data?"+nov)
	if code != http.StatusOK || rows(b, "region", "revenue") != "North=250 South=30" || b["chart"].(map[string]any)["type"] != "bar" || b["level"].(float64) != 0 {
		t.Fatalf("bar: %d %v", code, b)
	}
	code, b = get("", "/bi/charts/ByRegion/data?path=North")
	if code != http.StatusOK || rows(b, "date:month", "revenue") != "2025-11=80 2026-10=100 2026-11=250" || b["dimension"] != "date:month" {
		t.Fatalf("drill 1: %d %v", code, b)
	}
	code, b = get("", "/bi/charts/ByRegion/data?path=North&path=2026-11")
	if code != http.StatusOK || rows(b, "client", "revenue") != "A=200 B=50" {
		t.Fatalf("drill 2 (oy oralig'i): %d %v", code, b)
	}
	for _, bad := range []string{"path=North&path=2026-11&path=A", "path=North&path=2026-13"} {
		if code, _ := get("", "/bi/charts/ByRegion/data?"+bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
	if code, _ := get("", "/bi/charts/ByMonth/data?path=x"); code != http.StatusBadRequest {
		t.Errorf("ierarxiyasiz drill: %d", code)
	}
	// Combo: ikki ko'rsatkiç, davrsiz.
	code, b = get("", "/bi/charts/ByMonth/data")
	if code != http.StatusOK || rows(b, "date:month", "revenue") != "2025-11=80 2026-10=100 2026-11=280" || rows(b, "date:month", "orders") != "2025-11=1 2026-10=1 2026-11=3" {
		t.Fatalf("combo: %d %v", code, b)
	}
	// Gauge (maqsad - ko'rsatkiç), progress (maqsad - son, doimiy filtr).
	if code, b := get("", "/bi/charts/Gauge/data?"+nov); code != http.StatusOK || !decIs(b["value"], "280") || !decIs(b["target"], "250") || b["percent"] != "112.0" {
		t.Errorf("gauge: %d %v", code, b)
	}
	if code, b := get("", "/bi/charts/Prog/data?"+nov); code != http.StatusOK || !decIs(b["value"], "250") || !decIs(b["target"], "500") || b["percent"] != "50.0" {
		t.Errorf("progress: %d %v", code, b)
	}
	// KPI: davr berilmasa joriy oy (Now - 25.11.2026).
	if code, b := get("", "/bi/charts/K/data"); code != http.StatusOK || !decIs(b["value"], "280") ||
		!decIs(b["compare"].(map[string]any)["previous_year"].(map[string]any)["value"], "80") || b["chart"] == nil {
		t.Errorf("kpi: %d %v", code, b)
	}
	// Jadval.
	if code, b := get("", "/bi/charts/T/data?"+nov); code != http.StatusOK || rows(b, "client", "revenue") != "A=200 B=50 C=30" {
		t.Errorf("table: %d %v", code, b)
	}
	if code, _ := get("", "/bi/charts/Nope/data"); code != http.StatusNotFound {
		t.Errorf("yo'q diagramma: %d", code)
	}
	// Oldindan köriş: saqlanmagan spetsifikatsiya; xato spetsifikatsiya - 400.
	code, b = rbacCall(t, "POST", base+"/bi/charts/preview?"+nov, "", map[string]any{"dataset": "Sales", "type": "pie", "dimensions": []string{"client"}, "measures": []string{"revenue"}})
	if code != http.StatusOK || rows(b, "client", "revenue") != "A=200 B=50 C=30" || b["chart"].(map[string]any)["name"] != "Preview" {
		t.Errorf("preview: %d %v", code, b)
	}
	if code, b := rbacCall(t, "POST", base+"/bi/charts/preview", "", map[string]any{"dataset": "Sales", "type": "pie", "measures": []string{"nope"}}); code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(b["error"]), "nope") {
		t.Errorf("preview xato: %d %v", code, b)
	}
	// /metadata: diagrammalar va dashbord vidjetidagi spetsifikatsiya.
	_, md := get("", "/metadata")
	if len(md["bi_charts"].([]any)) != 6 {
		t.Errorf("metadata bi_charts: %v", md["bi_charts"])
	}
	for _, d := range md["dashboards"].([]any) {
		if dm := d.(map[string]any); dm["name"] == "D" {
			w := dm["widgets"].([]any)[0].(map[string]any)
			if w["view"] != "bichart" || w["chart"].(map[string]any)["type"] != "bar" {
				t.Errorf("vidjet: %v", w)
			}
		}
	}

	// Ruxsat: Keeper (dataset huquqisiz) - 403 va röyxat bo'ş; Viewer - ruxsat, preview - yo'q (admin).
	const pw = "correct-horse-1"
	if code, b := rbacCall(t, "POST", base+"/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %v", b)
	}
	admin := rbacLogin(t, ts.URL, "boss", pw)
	for _, u := range []map[string]any{{"name": "keeper", "password": pw, "roles": []string{"Keeper"}}, {"name": "viewer", "password": pw, "roles": []string{"Viewer"}}} {
		if code, b := rbacCall(t, "POST", base+"/users", admin, u); code != http.StatusCreated {
			t.Fatalf("user: %v", b)
		}
	}
	keeper, viewer := rbacLogin(t, ts.URL, "keeper", pw), rbacLogin(t, ts.URL, "viewer", pw)
	if code, _ := get(keeper, "/bi/charts/ByRegion/data"); code != http.StatusForbidden {
		t.Errorf("keeper: %d", code)
	}
	if names := metaNames(t, ts.URL, keeper, "bi_charts"); len(names) != 0 {
		t.Errorf("keeper bi_charts: %v", names)
	}
	// Diagramma röyxati va bittasi: ruxsatsizga böş / 403, ruxsati borga töliq.
	if code, list := rbacCallArr(t, base+"/bi/charts", keeper); code != http.StatusOK || len(list) != 0 {
		t.Errorf("keeper charts: %d %v", code, list)
	}
	if code, list := rbacCallArr(t, base+"/bi/charts", viewer); code != http.StatusOK || len(list) != 6 {
		t.Errorf("viewer charts: %d %d", code, len(list))
	}
	if code, b := rbacCall(t, "GET", base+"/bi/charts/ByRegion", viewer, nil); code != http.StatusOK || b["name"] != "ByRegion" {
		t.Errorf("viewer chart: %d %v", code, b)
	}
	if code, _ := rbacCall(t, "GET", base+"/bi/charts/ByRegion", keeper, nil); code != http.StatusForbidden {
		t.Errorf("keeper chart: %d", code)
	}
	if code, _ := get(viewer, "/bi/charts/ByRegion/data?"+nov); code != http.StatusOK {
		t.Errorf("viewer: %d", code)
	}
	if code, _ := rbacCall(t, "POST", base+"/bi/charts/preview", viewer, map[string]any{"dataset": "Sales", "type": "kpi", "measures": []string{"revenue"}}); code != http.StatusForbidden {
		t.Errorf("viewer preview: %d", code)
	}
}
