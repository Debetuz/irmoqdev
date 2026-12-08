package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// KPI va trend (0.30): hisobot har davr uçun serverda bajariladi, farq va foiz aniq decimal'da.
func TestSQLite_DashboardKPI(t *testing.T) {
	dir := copySchemaToTemp(t)
	files := map[string]string{
		"reports/kpi_sales.yaml": `kind: report
name: KpiSales
query: |
  SELECT SUM(r.quantity * r.price) AS total FROM Document.Sale.rows AS r
  WHERE r.doc_id.date >= &PeriodStart AND r.doc_id.date < &PeriodEnd
`,
		"reports/kpi_items.yaml": "kind: report\nname: KpiItems\nquery: |\n  SELECT COUNT(*) AS n FROM Catalog.Items AS i\n",
		"dashboards/kpi.yaml": `kind: dashboard
name: Kpi
params:
  - {name: period, type: period}
widgets:
  - report: KpiSales
    view: kpi
    value: total
    compare: [previous_period, previous_year]
    trend: 3
    warn_at: {gt: 100}
  - report: KpiSales
    view: trend
    value: total
    trend: {periods: 2, by: quarter}
  - report: KpiItems
    view: kpi
    value: n
    compare: [previous_period]
  - report: KpiItems
    view: table
`,
	}
	for p, body := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	ts := testServerSQLiteReg(t, reg, time.Now, nil)
	base := ts.URL + "/api/v1"
	_, unit := doJSON(t, http.MethodPost, base+"/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, base+"/catalogs/Items", map[string]any{"title": "Qovun", "unit": unit["id"], "price": "100.00"})
	cp := demoCounterparty(t, ts, "Xaridor")
	for _, s := range []struct{ date, qty, price string }{
		{"2026-10-15T10:00:00Z", "1", "100.00"}, {"2026-11-10T10:00:00Z", "2", "100.00"}, {"2025-11-05T10:00:00Z", "1", "50.00"},
	} {
		resp, b := doJSON(t, http.MethodPost, base+"/documents/Sale", map[string]any{"header": map[string]any{"customer": cp, "date": s.date},
			"sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": s.qty, "price": s.price}}}})
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("sale: %d %v", resp.StatusCode, b)
		}
	}
	period := "?start=2026-11-01T00:00:00Z&end=2026-12-01T00:00:00Z&unit=month"

	resp, k := doJSON(t, http.MethodGet, base+"/dashboards/Kpi/widgets/0"+period, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("kpi: %d %v", resp.StatusCode, k)
	}
	if k["value"] != "200" || k["warn"] != true {
		t.Errorf("qiymat: %v", k)
	}
	cmp := k["compare"].(map[string]any)
	pp := cmp["previous_period"].(map[string]any)
	py := cmp["previous_year"].(map[string]any)
	if pp["value"] != "100" || pp["delta"] != "100" || pp["percent"] != "100" || !strings.HasPrefix(pp["start"].(string), "2026-10-01") {
		t.Errorf("ötgan davr: %v", pp)
	}
	if py["value"] != "50" || py["delta"] != "150" || py["percent"] != "300" || !strings.HasPrefix(py["start"].(string), "2025-11-01") {
		t.Errorf("ötgan yil: %v", py)
	}
	pts := k["trend"].(map[string]any)["points"].([]any)
	got := []any{}
	for _, p := range pts {
		got = append(got, p.(map[string]any)["value"])
	}
	if len(got) != 3 || got[0] != nil || got[1] != "100" || got[2] != "200" {
		t.Errorf("trend: %v", got)
	}

	// Çorak böyiça trend: Q3 2026 - yo'q, Q4 2026 - 300.
	resp, tr := doJSON(t, http.MethodGet, base+"/dashboards/Kpi/widgets/1"+period, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("trend: %v", tr)
	}
	q := tr["trend"].(map[string]any)
	qp := q["points"].([]any)
	if q["by"] != "quarter" || len(qp) != 2 || qp[0].(map[string]any)["value"] != nil || qp[1].(map[string]any)["value"] != "300" ||
		!strings.HasPrefix(qp[1].(map[string]any)["start"].(string), "2026-10-01") {
		t.Errorf("çorak trend: %v", q)
	}

	// Davrga bog'liq bo'lmagan hisobot bilan soliştiriş - aniq xato; davrsiz (joriy oy) - ishlaydi.
	if resp, b := doJSON(t, http.MethodGet, base+"/dashboards/Kpi/widgets/2"+period, nil); resp.StatusCode != http.StatusBadRequest || !strings.Contains(b["error"].(string), "davrga bog'liq emas") {
		t.Errorf("davrsiz hisobot: %d %v", resp.StatusCode, b)
	}
	if resp, b := doJSON(t, http.MethodGet, base+"/dashboards/Kpi/widgets/0", nil); resp.StatusCode != http.StatusOK || b["unit"] != "month" {
		t.Errorf("standart davr: %d %v", resp.StatusCode, b)
	}
	// Faqat kpi/trend; mavjud bo'lmagan vidjet.
	if resp, _ := doJSON(t, http.MethodGet, base+"/dashboards/Kpi/widgets/3", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("table vidjet: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodGet, base+"/dashboards/Kpi/widgets/9", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("yo'q vidjet: %d", resp.StatusCode)
	}
	if resp, _ := doJSON(t, http.MethodGet, base+"/dashboards/Kpi/widgets/0?start=x&end=y", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noto'g'ri davr: %d", resp.StatusCode)
	}
	// /metadata: davr va vidjet sozlamalari.
	_, md := doJSON(t, http.MethodGet, base+"/metadata", nil)
	for _, d := range md["dashboards"].([]any) {
		dm := d.(map[string]any)
		if dm["name"] == "Kpi" {
			w0 := dm["widgets"].([]any)[0].(map[string]any)
			if dm["period"].(map[string]any)["default"] != "this_month" || w0["good"] != "up" || w0["trend"].(map[string]any)["periods"].(float64) != 3 {
				t.Errorf("metadata: %v", dm)
			}
		}
	}
}

func TestKPIShift(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	cases := []struct {
		p    kpiPeriod
		unit string
		want string
	}{
		{kpiPeriod{d("2026-03-01T00:00:00Z"), d("2026-04-01T00:00:00Z")}, "month", "2026-02-01T00:00:00Z"},
		{kpiPeriod{d("2026-01-01T00:00:00Z"), d("2026-04-01T00:00:00Z")}, "quarter", "2025-10-01T00:00:00Z"},
		{kpiPeriod{d("2026-12-07T00:00:00Z"), d("2026-12-14T00:00:00Z")}, "week", "2026-11-30T00:00:00Z"},
		{kpiPeriod{d("2026-12-03T00:00:00Z"), d("2026-12-13T00:00:00Z")}, "custom", "2026-11-23T00:00:00Z"},
	}
	for _, c := range cases {
		if got := kpiShift(c.p, c.unit, 1).start.Format(time.RFC3339); got != c.want {
			t.Errorf("%s: %s, %s kutilgan", c.unit, got, c.want)
		}
	}
	if w := kpiUnitPeriod(d("2026-12-06T15:00:00Z"), "week"); w.start.Format("2006-01-02") != "2026-11-30" {
		t.Errorf("hafta boşi: %v", w.start)
	}
}
