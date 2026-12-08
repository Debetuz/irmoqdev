package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
)

// BI-0 (0.30): dataset API, dataset ko'rsatkiçli dashbord vidjetlari va ruxsat.
func TestSQLite_BIDataset(t *testing.T) {
	dir := copySchemaToTemp(t)
	files := map[string]string{
		"datasets/sales.yaml": `kind: dataset
name: Sales
title: Sotuvlar
date_field: date
query: |
  SELECT r.doc_id.date AS date, r.doc_id.customer AS customer, r.quantity * r.price AS amount
  FROM Document.Sale.rows AS r WHERE r.doc_id.deleted = FALSE
measures:
  revenue: {expr: "SUM(amount)", synonyms: {ru: "Выручка"}}
  revenue_py: PREV_YEAR(revenue)
  share: SHARE(SUM(amount))
`,
		"dashboards/bi.yaml": `kind: dashboard
name: BiDash
params:
  - {name: period, type: period}
widgets:
  - {dataset: Sales, view: kpi, value: revenue, compare: [previous_period, previous_year], trend: 3}
  - {dataset: Sales, view: chart, dimensions: [customer], measures: [revenue, share], chart_type: bar}
  - {dataset: Sales, view: trend, value: revenue, trend: {periods: 2, by: month}}
`,
		"roles/bi_viewer.yaml": "kind: role\nname: BiViewer\npermissions:\n  datasets: {Sales: [read]}\n  dashboards: {BiDash: [run]}\n",
		// BI-1: dataset qator çeklovi (mijoz böyiça) va boşqa joyda çeklangan, dataset qoidasi yo'q rol.
		"roles/bi_region.yaml":   "kind: role\nname: BiRegion\npermissions:\n  datasets: {Sales: [read]}\n  dashboards: {BiDash: [run]}\nrow_access:\n  datasets:\n    Sales: [{field: customer, user_attr: customer}]\n",
		"roles/bi_doc_only.yaml": "kind: role\nname: BiDocOnly\npermissions:\n  datasets: {Sales: [read]}\n  documents: {Sale: [read]}\nrow_access:\n  documents:\n    Sale: [{field: customer, user_attr: customer}]\n",
	}
	for p, body := range files {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(filepath.FromSlash(p))), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := metadata.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	authPath := filepath.Join(t.TempDir(), "auth.json")
	ts := testServerSQLiteReg(t, reg, time.Now, func(s *Server) { s.AuthPath = authPath })
	base := ts.URL + "/api/v1"
	_, unit := doJSON(t, http.MethodPost, base+"/catalogs/Units", map[string]any{"title": "dona"})
	_, item := doJSON(t, http.MethodPost, base+"/catalogs/Items", map[string]any{"title": "Qovun", "unit": unit["id"], "price": "100.00"})
	cpA, cpB := demoCounterparty(t, ts, "Alfa"), demoCounterparty(t, ts, "Beta")
	for _, s := range []struct{ cp, date, qty, price string }{
		{cpA, "2026-10-15T10:00:00Z", "1", "100.00"}, {cpA, "2026-11-10T10:00:00Z", "2", "100.00"},
		{cpB, "2025-11-05T10:00:00Z", "1", "50.00"}, {cpB, "2026-11-20T10:00:00Z", "3", "10.00"},
	} {
		if resp, b := doJSON(t, http.MethodPost, base+"/documents/Sale", map[string]any{"header": map[string]any{"customer": s.cp, "date": s.date},
			"sections": map[string]any{"rows": []map[string]any{{"item": item["id"], "quantity": s.qty, "price": s.price}}}}); resp.StatusCode != http.StatusCreated {
			t.Fatalf("sale: %v", b)
		}
	}
	nov := map[string]any{"start": "2026-11-01T00:00:00Z", "end": "2026-12-01T00:00:00Z", "unit": "month"}

	// Röyxat va model.
	_, list := doJSONArray(t, http.MethodGet, base+"/bi/datasets", nil)
	if len(list) != 1 || list[0]["name"] != "Sales" || len(list[0]["measures"].([]any)) != 3 || list[0]["date_field"] != "date" {
		t.Fatalf("röyxat: %v", list)
	}
	// So'rov: mijoz böyiça, ulush, ötgan yil.
	resp, q := doJSON(t, http.MethodPost, base+"/bi/datasets/Sales/query", map[string]any{"dimensions": []string{"customer"},
		"measures": []string{"revenue", "share", "revenue_py"}, "period": nov, "sort": []map[string]any{{"key": "revenue", "desc": true}}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("query: %v", q)
	}
	rows := q["rows"].([]any)
	r0, r1 := rows[0].(map[string]any)["cells"].(map[string]any), rows[1].(map[string]any)["cells"].(map[string]any)
	if r0["customer"] != cpA || r0["revenue"] != "200.00000" || r0["share"] != "0.869565" || r0["revenue_py"] != nil ||
		r1["customer"] != cpB || r1["revenue"] != "30.00000" || r1["revenue_py"] != "50.00000" {
		t.Errorf("qatorlar: %v %v", r0, r1)
	}
	cols := q["columns"].([]any)
	if cols[0].(map[string]any)["ref_kind"] == nil || cols[1].(map[string]any)["synonyms"].(map[string]any)["ru"] != "Выручка" {
		t.Errorf("ustunlar: %v", cols)
	}
	// Oylar böyiça - matn kalit.
	_, q = doJSON(t, http.MethodPost, base+"/bi/datasets/Sales/query", map[string]any{"dimensions": []string{"date:month"}, "measures": []string{"revenue"}})
	var months []string
	for _, r := range q["rows"].([]any) {
		c := r.(map[string]any)["cells"].(map[string]any)
		months = append(months, fmt.Sprint(c["date:month"], "=", c["revenue"]))
	}
	if strings.Join(months, " ") != "2025-11=50.00000 2026-10=100.00000 2026-11=230.00000" {
		t.Errorf("oylar: %v", months)
	}
	// Xatolar.
	if resp, b := doJSON(t, http.MethodPost, base+"/bi/datasets/Sales/query", map[string]any{"measures": []string{"nope"}}); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("noma'lum ko'rsatkiç: %d %v", resp.StatusCode, b)
	}
	if resp, _ := doJSON(t, http.MethodPost, base+"/bi/datasets/Nope/query", map[string]any{"measures": []string{"x"}}); resp.StatusCode != http.StatusNotFound {
		t.Errorf("noma'lum dataset: %d", resp.StatusCode)
	}
	// JSON son json.Number matni bo'lib o'tadi (float orqali emas): 100.00000 > 99.99999 aniq.
	if resp, b := doJSON(t, http.MethodPost, base+"/bi/datasets/Sales/query", map[string]any{"measures": []string{"revenue"},
		"filters": []map[string]any{{"field": "amount", "op": "gt", "value": 99.99999}}}); resp.StatusCode != http.StatusOK ||
		b["rows"].([]any)[0].(map[string]any)["cells"].(map[string]any)["revenue"] != "300.00000" {
		t.Errorf("JSON son filtr: %d %v", resp.StatusCode, b)
	}

	// Dashbord: KPI (bitta so'rovli trend bilan).
	qs := "?start=2026-11-01T00:00:00Z&end=2026-12-01T00:00:00Z&unit=month"
	resp, k := doJSON(t, http.MethodGet, base+"/dashboards/BiDash/widgets/0"+qs, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("kpi: %v", k)
	}
	cmp := k["compare"].(map[string]any)
	pp, py := cmp["previous_period"].(map[string]any), cmp["previous_year"].(map[string]any)
	if k["value"] != "230" || pp["value"] != "100" || pp["percent"] != "130" || py["value"] != "50" || py["percent"] != "360" {
		t.Errorf("kpi: %v", k)
	}
	var trend []any
	for _, p := range k["trend"].(map[string]any)["points"].([]any) {
		trend = append(trend, p.(map[string]any)["value"])
	}
	if len(trend) != 3 || trend[0] != nil || trend[1] != "100" || trend[2] != "230" {
		t.Errorf("trend: %v", trend)
	}
	if resp, tr := doJSON(t, http.MethodGet, base+"/dashboards/BiDash/widgets/2"+qs, nil); resp.StatusCode != http.StatusOK || len(tr["trend"].(map[string]any)["points"].([]any)) != 2 {
		t.Errorf("trend vidjeti: %v", tr)
	}
	// /metadata: dataset vidjeti.
	_, md := doJSON(t, http.MethodGet, base+"/metadata", nil)
	if len(md["datasets"].([]any)) != 1 {
		t.Errorf("metadata datasets: %v", md["datasets"])
	}

	// Ruxsat: omborçi (dataset huquqisiz) - 403 va röyxat bo'ş; BiViewer - ruxsat.
	const pw = "correct-horse-1"
	if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/users", "", map[string]any{"name": "boss", "password": pw}); code != http.StatusCreated {
		t.Fatalf("admin: %v", b)
	}
	admin := rbacLogin(t, ts.URL, "boss", pw)
	for _, u := range []map[string]any{{"name": "keeper", "password": pw, "roles": []string{"Storekeeper"}}, {"name": "viewer", "password": pw, "roles": []string{"BiViewer"}}} {
		if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/users", admin, u); code != http.StatusCreated {
			t.Fatalf("user: %v", b)
		}
	}
	keeper, viewer := rbacLogin(t, ts.URL, "keeper", pw), rbacLogin(t, ts.URL, "viewer", pw)
	body := map[string]any{"measures": []string{"revenue"}}
	if code, _ := rbacCall(t, "POST", ts.URL+"/api/v1/bi/datasets/Sales/query", keeper, body); code != http.StatusForbidden {
		t.Errorf("omborçi: %d", code)
	}
	if names := metaNames(t, ts.URL, keeper, "datasets"); len(names) != 0 {
		t.Errorf("omborçi datasets: %v", names)
	}
	if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/bi/datasets/Sales/query", viewer, body); code != http.StatusOK {
		t.Errorf("viewer: %d %v", code, b)
	}
	if code, _ := rbacCall(t, "GET", ts.URL+"/api/v1/dashboards/BiDash/widgets/0"+qs, viewer, nil); code != http.StatusOK {
		t.Errorf("viewer kpi: %d", code)
	}
	// Qator çeklovi: BiRegion faqat o'z mijozini ko'radi (so'rov va KPI); atributsiz - hech narsa; BiDocOnly - 403.
	for _, u := range []map[string]any{
		{"name": "regA", "password": pw, "roles": []string{"BiRegion"}, "attrs": map[string]string{"customer": cpA}},
		{"name": "regNone", "password": pw, "roles": []string{"BiRegion"}},
		{"name": "docOnly", "password": pw, "roles": []string{"BiDocOnly"}, "attrs": map[string]string{"customer": cpA}},
	} {
		if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/users", admin, u); code != http.StatusCreated {
			t.Fatalf("user: %v", b)
		}
	}
	regA, regNone, docOnly := rbacLogin(t, ts.URL, "regA", pw), rbacLogin(t, ts.URL, "regNone", pw), rbacLogin(t, ts.URL, "docOnly", pw)
	byCust := map[string]any{"dimensions": []string{"customer"}, "measures": []string{"revenue"}, "period": nov}
	code, b := rbacCall(t, "POST", ts.URL+"/api/v1/bi/datasets/Sales/query", regA, byCust)
	if code != http.StatusOK || len(b["rows"].([]any)) != 1 || b["rows"].([]any)[0].(map[string]any)["cells"].(map[string]any)["customer"] != cpA {
		t.Errorf("regA: %d %v", code, b)
	}
	if code, k := rbacCall(t, "GET", ts.URL+"/api/v1/dashboards/BiDash/widgets/0"+qs, regA, nil); code != http.StatusOK || k["value"] != "200" {
		t.Errorf("regA kpi: %d %v", code, k)
	}
	if code, b := rbacCall(t, "POST", ts.URL+"/api/v1/bi/datasets/Sales/query", regNone, byCust); code != http.StatusOK || len(b["rows"].([]any)) != 0 {
		t.Errorf("regNone: %d %v", code, b)
	}
	if code, _ := rbacCall(t, "POST", ts.URL+"/api/v1/bi/datasets/Sales/query", docOnly, byCust); code != http.StatusForbidden {
		t.Errorf("docOnly: %d", code)
	}
}
