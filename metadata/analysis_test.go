package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// 0.30: dashbord davri, KPI va trend vidjetlari, drill, ko'p qatorli diagramma.

func TestLoadFS_DashboardKPI_OK(t *testing.T) {
	reg, err := dashSchema(t, `kind: dashboard
name: Main
params:
  - {name: period, type: period, default: last_month}
widgets:
  - report: Grouped
    view: kpi
    value: quantity
    compare: [previous_period, previous_year]
    trend: 6
    good: down
    warn_at: {gt: "80.5"}
    drill: Report.Plain
  - report: Grouped
    view: trend
    value: quantity
    trend: {periods: 12, by: week, type: area}
`)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	d := reg.Dashboards["Main"]
	if d.Period == nil || d.Period.Default != "last_month" {
		t.Fatalf("davr: %+v", d.Period)
	}
	k := d.Widgets[0]
	if k.View != "kpi" || len(k.Compare) != 2 || k.Trend.Periods != 6 || k.Good != "down" || k.WarnAt.Op != "gt" || k.WarnAt.Value != "80.5" || k.DrillKind != "report" || k.DrillName != "Plain" {
		t.Fatalf("kpi: %+v", k)
	}
	tr := d.Widgets[1]
	if tr.Trend.Periods != 12 || tr.Trend.By != "week" || tr.Trend.Type != "area" || tr.Good != "up" {
		t.Fatalf("trend: %+v %+v", tr, tr.Trend)
	}
}

func TestLoadFS_DashboardKPI_Validation(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"param nomi", "params:\n  - {name: x, type: period}\nwidgets:\n  - report: Plain\n", "faqat {name: period"},
		{"param default", "params:\n  - {name: period, type: period, default: yesterday}\nwidgets:\n  - report: Plain\n", "default \"yesterday\" noma'lum"},
		{"kpi value", "widgets:\n  - report: Grouped\n    view: kpi\n", "value (hisobot son ustuni) majburiy"},
		{"kpi value totals", "widgets:\n  - report: Grouped\n    view: kpi\n    value: zzz\n", "totals'ida yo'q"},
		{"compare", "widgets:\n  - report: Grouped\n    view: kpi\n    value: quantity\n    compare: [yesterday]\n", "compare \"yesterday\" noma'lum"},
		{"compare table", "widgets:\n  - report: Grouped\n    compare: [previous_year]\n", "faqat view: kpi yoki trend"},
		{"trend periods", "widgets:\n  - report: Grouped\n    view: trend\n    value: quantity\n    trend: 1\n", "2..36"},
		{"trend by", "widgets:\n  - report: Grouped\n    view: trend\n    value: quantity\n    trend: {by: hour}\n", "trend.by \"hour\""},
		{"good", "widgets:\n  - report: Grouped\n    view: kpi\n    value: quantity\n    good: left\n", "good \"left\""},
		{"warn_at", "widgets:\n  - report: Grouped\n    view: kpi\n    value: quantity\n    warn_at: {gt: abc}\n", "son emas"},
		{"drill turi", "widgets:\n  - report: Grouped\n    drill: Catalog.X\n", "Report.X yoki Journal.X"},
		{"drill yo'q", "widgets:\n  - report: Grouped\n    drill: Report.Nope\n", "Report.Nope topilmadi"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := dashSchema(t, "kind: dashboard\nname: D\n"+c.body)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("xato %q kutilgandi, olingani: %v", c.want, err)
			}
		})
	}
}

func seriesSchema(t *testing.T, rep string) (*SchemaRegistry, error) {
	t.Helper()
	return LoadFS(fstest.MapFS{
		"registers/stock.yaml": &fstest.MapFile{Data: []byte(reportBaseSchema)},
		"reports/plain.yaml":   &fstest.MapFile{Data: []byte("kind: report\nname: Plain\nsource: Register.Stock\n")},
		"reports/r.yaml":       &fstest.MapFile{Data: []byte("kind: report\nname: R\nsource: Register.Stock\ngroup_by: [item]\ntotals: [quantity]\n" + rep)},
	}, ".")
}

func TestLoadFS_ChartSeriesAndDrill(t *testing.T) {
	reg, err := seriesSchema(t, `chart:
  label: item
  stacked: true
  y_label: "dona"
  series:
    - {value: quantity}
drill: {column: item, open: Report.Plain, filter: {item: item}}
`)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	r := reg.Reports["R"]
	if c := r.Chart; c.Type != "bar" || len(c.Series) != 1 || c.Series[0].Type != "bar" || c.Series[0].Axis != "left" || !c.Stacked || c.YLabel != "dona" {
		t.Fatalf("chart: %+v", c)
	}
	if len(r.Drill) != 1 || r.Drill[0].Kind != "report" || r.Drill[0].Filter["item"] != "item" {
		t.Fatalf("drill: %+v", r.Drill)
	}

	cases := []struct{ name, body, want string }{
		{"value va series", "chart:\n  label: item\n  value: quantity\n  series: [{value: quantity}]\n", "birga yozilmaydi"},
		{"series turi", "chart:\n  label: item\n  series: [{value: quantity, type: pie}]\n", "(bar, line yoki area)"},
		{"o'q", "chart:\n  label: item\n  series: [{value: quantity, axis: top}]\n", "axis \"top\""},
		{"takror", "chart:\n  label: item\n  series: [{value: quantity}, {value: quantity}]\n", "takrorlandi"},
		{"stacked bitta", "chart:\n  type: bar\n  label: item\n  value: quantity\n  stacked: true\n", "faqat series bilan"},
		{"series ustuni", "chart:\n  label: item\n  series: [{value: zzz}]\n", "ustunlarida yo'q"},
		{"drill ustun", "drill: {column: zzz, open: Report.Plain}\n", "drill.column \"zzz\""},
		{"drill nişon", "drill: {column: item, open: Catalog.Items}\n", "Journal.X yoki Report.X"},
		{"drill filtr", "drill: {column: item, open: Report.Plain, filter: {nope: item}}\n", "\"nope\" filtri yo'q"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := seriesSchema(t, c.body)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("xato %q kutilgandi, olingani: %v", c.want, err)
			}
		})
	}
}
