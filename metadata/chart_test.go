package metadata

import (
	"strings"
	"testing"
)

// BI-2 (0.30): kind: chart va dashbordda chart vidjeti.
const chartDS = `kind: dataset
name: S
source: excel
date_field: date
fields:
  - {name: date, type: timestamp}
  - {name: client, type: string, length: 50}
  - {name: region, type: string, length: 50}
  - {name: amount, type: decimal, precision: 18, scale: 2}
measures:
  revenue: SUM(amount)
  plan: SUM(amount)
  orders: COUNT(*)
`

func chartFS(chart string, extra map[string]string) map[string]string {
	m := map[string]string{"bi_charts/c.yaml": chart}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestChart_OK(t *testing.T) {
	reg, err := LoadFS(dsFS(chartDS, chartFS(`kind: chart
name: ByMonth
dataset: S
type: combo
dimensions: ["date:month"]
measures:
  - revenue
  - {measure: orders, type: line, axis: right, labels: true}
filters: [{field: region, op: in, values: [A, B]}]
sort: [{key: revenue, desc: true}]
hierarchy: ["date:month", client]
`, map[string]string{
		"bi_charts/k.yaml":       "kind: chart\nname: Rev\ndataset: S\ntype: gauge\nmeasures: [revenue]\ntarget: {value: \"1000\"}\n",
		"dashboards/d.yaml":      "kind: dashboard\nname: D\nwidgets:\n  - {chart: ByMonth, title: Oylar}\n  - {chart: Rev}\n",
		"charts/plan.yaml":       "kind: chart_of_accounts\nname: Main\naccounts:\n  - {name: a1, code: \"10\", title: Kassa}\n",
		"bi_charts/kpi.yaml":     "kind: chart\nname: K\ndataset: S\ntype: kpi\nmeasures: [revenue]\ncompare: [previous_year]\ntrend: 6\n",
		"bi_charts/table.yaml":   "kind: chart\nname: T\ndataset: S\ntype: table\ndimensions: [client]\nmeasures: [revenue, orders]\nbars: [revenue]\n",
		"bi_charts/progress.yml": "kind: chart\nname: P\ndataset: S\ntype: progress\nmeasures: [revenue]\ntarget: {measure: plan}\n",
	})), ".")
	if err != nil {
		t.Fatal(err)
	}
	c := reg.Charts["ByMonth"]
	if c == nil || c.Type != "combo" || len(c.Measures) != 2 || c.Measures[1].Axis != "right" || !c.Measures[1].Labels || c.Measures[0].Axis != "left" || len(c.Hierarchy) != 2 {
		t.Fatalf("chart: %+v", c)
	}
	if reg.Charts["Rev"].Target.Value != "1000" || reg.Charts["K"].Trend == nil {
		t.Fatalf("gauge/kpi: %+v", reg.Charts)
	}
	w := reg.Dashboards["D"].Widgets
	if w[0].Chart != "ByMonth" || w[0].View != "bichart" || w[0].Title != "Oylar" {
		t.Fatalf("vidjet: %+v", w[0])
	}
}

func TestChart_Validation(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"tur", "type: radar\nmeasures: [revenue]\n", "type \"radar\""},
		{"dataset", "dataset: Nope\ntype: kpi\nmeasures: [revenue]\n", "Dataset.Nope topilmadi"},
		{"ko'rsatkiç", "type: bar\ndimensions: [client]\nmeasures: [nope]\n", "\"nope\" ko'rsatkiçi yo'q"},
		{"ölçov", "type: bar\ndimensions: [nope]\nmeasures: [revenue]\n", "ölçov \"nope\""},
		{"bo'lak", "type: bar\ndimensions: [\"client:month\"]\nmeasures: [revenue]\n", "ölçov \"client:month\""},
		{"bar ölçovsiz", "type: bar\nmeasures: [revenue]\n", "kamida bitta ölçov"},
		{"pie ikki", "type: pie\ndimensions: [client]\nmeasures: [revenue, orders]\n", "aynan bitta ölçov"},
		{"kpi ölçovli", "type: kpi\ndimensions: [client]\nmeasures: [revenue]\n", "ölçovsiz"},
		{"gauge target", "type: gauge\nmeasures: [revenue]\n", "target"},
		{"target son", "type: gauge\nmeasures: [revenue]\ntarget: {value: abc}\n", "son emas"},
		{"target ko'rsatkiç", "type: gauge\nmeasures: [revenue]\ntarget: {measure: nope}\n", "target ko'rsatkiçi"},
		{"bars", "type: bar\ndimensions: [client]\nmeasures: [revenue]\nbars: [revenue]\n", "bars faqat table"},
		{"bars ko'rsatkiç", "type: table\ndimensions: [client]\nmeasures: [revenue]\nbars: [orders]\n", "diagramma ko'rsatkiçi emas"},
		{"hierarchy", "type: bar\ndimensions: [client]\nmeasures: [revenue]\nhierarchy: [region, client]\n", "hierarchy"},
		{"compare", "type: bar\ndimensions: [client]\nmeasures: [revenue]\ncompare: [previous_year]\n", "faqat kpi"},
		{"stacked", "type: pie\ndimensions: [client]\nmeasures: [revenue]\nstacked: true\n", "stacked"},
		{"filtr op", "type: bar\ndimensions: [client]\nmeasures: [revenue]\nfilters: [{field: client, op: like, value: x}]\n", "op \"like\""},
		{"filtr ustun", "type: bar\ndimensions: [client]\nmeasures: [revenue]\nfilters: [{field: zz, op: eq, value: x}]\n", "\"zz\""},
		{"sort", "type: bar\ndimensions: [client]\nmeasures: [revenue]\nsort: [{key: amount}]\n", "saralaş \"amount\""},
		{"axis", "type: combo\ndimensions: [client]\nmeasures: [{measure: revenue, axis: top}]\n", "axis \"top\""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := c.body
			if !strings.Contains(body, "dataset:") {
				body = "dataset: S\n" + body
			}
			_, err := LoadFS(dsFS(chartDS, chartFS("kind: chart\nname: C\n"+body, nil)), ".")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%q kutilgan, olingan: %v", c.want, err)
			}
		})
	}
	ok := "kind: chart\nname: C\ndataset: S\ntype: kpi\nmeasures: [revenue]\n"
	for dash, want := range map[string]string{
		"  - {chart: Nope}\n":                   "Chart.Nope topilmadi",
		"  - {chart: C, view: kpi}\n":           "faqat chart, title va drill",
		"  - {chart: C, drill: Journal.Nope}\n": "Journal.Nope topilmadi",
	} {
		_, err := LoadFS(dsFS(chartDS, chartFS(ok, map[string]string{"dashboards/d.yaml": "kind: dashboard\nname: D\nwidgets:\n" + dash})), ".")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q kutilgan, olingan: %v", strings.TrimSpace(dash), want, err)
		}
	}
}

// BI-3: slayserlar, to'r joylaşuvi, bazadagi dashbord spetsifikatsiyasi, bi_author ruxsati.
func TestDashboardBI3(t *testing.T) {
	charts := map[string]string{"bi_charts/k.yaml": "kind: chart\nname: K\ndataset: S\ntype: bar\ndimensions: [client]\nmeasures: [revenue]\n",
		"roles/a.yaml": "kind: role\nname: A\npermissions:\n  system: [bi_author]\n  datasets: {S: [read]}\n"}
	dash := func(body string) map[string]string {
		m := map[string]string{"dashboards/d.yaml": "kind: dashboard\nname: D\n" + body}
		for k, v := range charts {
			m[k] = v
		}
		return m
	}
	reg, err := LoadFS(dsFS(chartDS, dash("folder: Savdo\nfilters: [{field: region, synonyms: {ru: Регион}}]\nwidgets:\n  - {chart: K, layout: {x: 0, y: 0, w: 6, h: 4}}\n  - {dataset: S, view: kpi, value: revenue, layout: {x: 6, y: 0, w: 6, h: 2}}\n")), ".")
	if err != nil {
		t.Fatal(err)
	}
	d := reg.Dashboards["D"]
	if d.Folder != "Savdo" || len(d.Filters) != 1 || d.Filters[0].Synonyms.Get("ru") != "Регион" || d.Widgets[0].Layout.W != 6 || d.Widgets[1].Layout.X != 6 {
		t.Fatalf("dashbord: %+v", d)
	}
	for body, want := range map[string]string{
		"filters: [{field: nope}]\nwidgets:\n  - {chart: K}\n":                         "\"nope\" ustuni birorta vidjet",
		"filters: [{field: amount}]\nwidgets:\n  - {chart: K}\n":                       "slayserda yo'q",
		"filters: [{field: region}, {field: region}]\nwidgets:\n  - {chart: K}\n":      "takrorlangan",
		"widgets:\n  - {chart: K, layout: {x: 8, y: 0, w: 6, h: 2}}\n":                 "x+w <= 12",
		"widgets:\n  - {chart: K, layout: {x: 0, y: 0, w: 6, h: 2}}\n  - {chart: K}\n": "hammasida",
	} {
		if _, err := LoadFS(dsFS(chartDS, dash(body)), "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgan, olingan: %v", want, err)
		}
	}
	// Bazadagi spetsifikatsiya: JSON, diagramma sxemadan yoki bazadan (chartOf).
	db := &ChartDef{Name: "Db", Dataset: "S", Type: "pie"}
	chartOf := func(n string) *ChartDef {
		if n == "Db" {
			return db
		}
		return reg.Charts[n]
	}
	sd, err := ParseDashboardSpec(reg, []byte(`{"name": "My", "filters": [{"field": "client"}], "widgets": [{"chart": "K"}, {"chart": "Db", "title": "X"}]}`), chartOf)
	if err != nil || len(sd.Widgets) != 2 || sd.Widgets[1].Chart != "Db" {
		t.Fatalf("spec: %v %+v", err, sd)
	}
	if _, err := ParseDashboardSpec(reg, []byte(`{"widgets": [{"chart": "Nope"}]}`), chartOf); err == nil || !strings.Contains(err.Error(), "Chart.Nope") {
		t.Errorf("spec xato: %v", err)
	}
	if _, err := LoadFS(dsFS(chartDS, map[string]string{"roles/a.yaml": "kind: role\nname: A\npermissions:\n  system: [bi_maker]\n"}), "."); err == nil || !strings.Contains(err.Error(), "bi_author") {
		t.Errorf("system ruxsati: %v", err)
	}
}
