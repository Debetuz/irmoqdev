package metadata

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"gopkg.in/yaml.v3"
)

// Analiz ekranlari (0.30, IRMOQ buyurtmalari 6, 7, 8): ko'p qatorli diagramma, hisobotdan "ichkariga kiriş" (drill),
// dashbord davri va KPI plitkasi. Hammasi taqdimot: bazaga ta'siri yo'q, hisob-kitob serverda aniq decimal bilan.

// ---- ko'p qatorli diagramma ----

// ChartSeries — diagrammaning bitta qatori: Value - son ustuni, Type - bar | line | area, Axis - left (standart) | right.
// Stacked - bir xil turdagi bar (yoki area) qatorlari ustma-ust.
type ChartSeries struct {
	Value string
	Type  string
	Axis  string
}

type rawChartSeries struct {
	Value string `yaml:"value"`
	Type  string `yaml:"type"`
	Axis  string `yaml:"axis"`
}

const chartMaxSeries = 6

// Values — diagramma son ustunlari (bitta qatorli diagrammada - [Value]).
func (c *ReportChart) Values() []string {
	if c == nil {
		return nil
	}
	if len(c.Series) == 0 {
		return []string{c.Value}
	}
	out := make([]string, len(c.Series))
	for i, s := range c.Series {
		out[i] = s.Value
	}
	return out
}

// parseReportChart — `chart:`; series bo'lsa value yozilmaydi, turlar faqat bar | line (pie - bitta qatorli).
func parseReportChart(el errorList, name string, rc *rawReportChart) *ReportChart {
	c := &ReportChart{Type: rc.Type, Label: rc.Label, Value: rc.Value, Stacked: rc.Stacked, YLabel: strings.TrimSpace(rc.YLabel)}
	if rc.Label == "" {
		el.addf("chart.label", "Report.%s: chart.label majburiy", name)
	}
	if len(rc.Series) == 0 {
		if rc.Type != "bar" && rc.Type != "line" && rc.Type != "area" && rc.Type != "pie" {
			el.addf("chart.type", "Report.%s: chart.type %q noma'lum (bar, line, area yoki pie)", name, rc.Type)
		}
		if rc.Value == "" {
			el.addf("chart", "Report.%s: chart.label va chart.value majburiy (yoki series)", name)
		}
		if rc.Stacked {
			el.addf("chart.stacked", "Report.%s: chart.stacked faqat series bilan", name)
		}
		return c
	}
	if rc.Value != "" {
		el.addf("chart.value", "Report.%s: chart.value va chart.series birga yozilmaydi", name)
	}
	if c.Type == "" {
		c.Type = "bar"
	}
	if c.Type != "bar" && c.Type != "line" && c.Type != "area" {
		el.addf("chart.type", "Report.%s: series bilan chart.type faqat bar, line yoki area", name)
	}
	if len(rc.Series) > chartMaxSeries {
		el.addf("chart.series", "Report.%s: chart.series %d tadan ko'p bo'lmasin", name, chartMaxSeries)
	}
	seen := map[string]bool{}
	for i, s := range rc.Series {
		p := fmt.Sprintf("chart.series[%d]", i)
		cs := ChartSeries{Value: s.Value, Type: s.Type, Axis: s.Axis}
		if cs.Type == "" {
			cs.Type = c.Type
		}
		if cs.Axis == "" {
			cs.Axis = "left"
		}
		switch {
		case s.Value == "":
			el.addf(p+".value", "Report.%s: %s.value majburiy", name, p)
		case seen[s.Value]:
			el.addf(p+".value", "Report.%s: %s.value %q takrorlandi", name, p, s.Value)
		}
		seen[s.Value] = true
		if cs.Type != "bar" && cs.Type != "line" && cs.Type != "area" {
			el.addf(p+".type", "Report.%s: %s.type %q noma'lum (bar, line yoki area)", name, p, s.Type)
		}
		if cs.Axis != "left" && cs.Axis != "right" {
			el.addf(p+".axis", "Report.%s: %s.axis %q noma'lum (left yoki right)", name, p, s.Axis)
		}
		c.Series = append(c.Series, cs)
	}
	return c
}

// ---- hisobotdan ichkariga kiriş ----

// ReportDrill — hisobot ustunini bosganda ochiladigan obyekt: `open: Journal.X | Report.X`, Filter - nishon maydoni
// (jurnal filtri yoki hisobot parametri/filtri) -> shu qatorning ustuni. Davr (dashbord yoki hisobot) ham uzatiladi.
type ReportDrill struct {
	Column string
	Open   string
	Kind   string // journal | report
	Name   string
	Filter map[string]string
}

type rawReportDrill struct {
	Column string            `yaml:"column"`
	Open   string            `yaml:"open"`
	Filter map[string]string `yaml:"filter"`
}

// rawReportDrills — `drill:` bitta xarita yoki röyxat.
type rawReportDrills []rawReportDrill

func (d *rawReportDrills) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		var one rawReportDrill
		if err := n.Decode(&one); err != nil {
			return err
		}
		*d = rawReportDrills{one}
		return nil
	}
	var many []rawReportDrill
	if err := n.Decode(&many); err != nil {
		return err
	}
	*d = many
	return nil
}

// parseDrillTarget — "Journal.X" | "Report.X".
func parseDrillTarget(open string) (kind, name string, ok bool) {
	k, n, found := strings.Cut(strings.TrimSpace(open), ".")
	if !found || n == "" {
		return "", "", false
	}
	switch k {
	case "Journal":
		return "journal", n, true
	case "Report":
		return "report", n, true
	}
	return "", "", false
}

func parseReportDrills(el errorList, name string, raw rawReportDrills) []ReportDrill {
	var out []ReportDrill
	seen := map[string]bool{}
	for i, d := range raw {
		p := fmt.Sprintf("drill[%d]", i)
		kind, target, ok := parseDrillTarget(d.Open)
		if !ok {
			el.addf(p+".open", "Report.%s: drill.open %q — Journal.X yoki Report.X", name, d.Open)
			continue
		}
		if d.Column == "" {
			el.addf(p+".column", "Report.%s: drill.column majburiy", name)
			continue
		}
		if seen[d.Column] {
			el.addf(p+".column", "Report.%s: drill.column %q takrorlandi", name, d.Column)
		}
		seen[d.Column] = true
		out = append(out, ReportDrill{Column: d.Column, Open: d.Open, Kind: kind, Name: target, Filter: d.Filter})
	}
	return out
}

// checkReportDrills — ustunlar va nishon (barça hisobotlar ustunlari ma'lum bo'lgandan keyin).
func checkReportDrills(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Reports) {
		checkReportDrill(el.withFile(fileOf["Report."+name]), reg, name)
	}
}

func checkReportDrill(rel errorList, reg *SchemaRegistry, name string) {
	r := reg.Reports[name]
	cols := map[string]bool{}
	for _, c := range r.EffectiveColumns() {
		cols[c] = true
	}
	for i, d := range r.Drill {
		p := fmt.Sprintf("drill[%d]", i)
		if !cols[d.Column] {
			rel.addf(p+".column", "Report.%s: drill.column %q hisobot ustunlarida yo'q", name, d.Column)
		}
		var known map[string]bool
		switch d.Kind {
		case "journal":
			j, ok := reg.Journals[d.Name]
			if !ok {
				rel.addf(p+".open", "Report.%s: %s topilmadi", name, d.Open)
				continue
			}
			known = map[string]bool{}
			for _, f := range j.Filters {
				known[f] = true
			}
			for _, f := range j.Columns {
				known[f] = true
			}
		case "report":
			t, ok := reg.Reports[d.Name]
			if !ok {
				rel.addf(p+".open", "Report.%s: %s topilmadi", name, d.Open)
				continue
			}
			known = map[string]bool{}
			if t.Query != "" {
				for _, f := range t.QueryParams() {
					known[f.Name] = true
				}
			} else {
				for _, k := range sortedKeys(d.Filter) {
					if _, ok := t.Field(k); ok {
						known[k] = true
					}
				}
			}
		}
		for _, k := range sortedKeys(d.Filter) {
			if !known[k] {
				rel.addf(p+".filter."+k, "Report.%s: %s'da %q filtri yo'q", name, d.Open, k)
			}
			if !cols[d.Filter[k]] {
				rel.addf(p+".filter."+k, "Report.%s: drill.filter qiymati %q hisobot ustuni emas", name, d.Filter[k])
			}
		}
	}
}

// ---- dashbord davri va KPI ----

// DashboardPeriodPresets — dashbord davri tanlovlari (UI hisoblaydi, server KPI'da surishni shu turdan biladi).
var DashboardPeriodPresets = []string{"today", "this_week", "this_month", "last_month", "this_quarter", "last_quarter", "this_year", "last_year"}

// DashboardPeriod — `params: [{name: period, type: period, default: this_month}]`: hamma vidjetlarga &PeriodStart (shu kun
// boşi) va &PeriodEnd (keyingi kun boşi - çegara, kirmaydi); hisobotda From/To kabi nomlar bo'lsa - ularga ham.
type DashboardPeriod struct {
	Default string
}

type rawDashParam struct {
	Name    string `yaml:"name"`
	Type    string `yaml:"type"`
	Default string `yaml:"default"`
}

// KPIWarn — `warn_at: {gt: 80}`: shart bajarilsa plitka sariq.
type KPIWarn struct {
	Op    string // gt | gte | lt | lte
	Value string // aniq decimal matni
}

var kpiCompares = map[string]bool{"previous_period": true, "previous_year": true}

func parseDashParams(el errorList, name string, raw []rawDashParam) *DashboardPeriod {
	var out *DashboardPeriod
	for i, p := range raw {
		pp := fmt.Sprintf("params[%d]", i)
		if p.Name != "period" || p.Type != "period" {
			el.addf(pp, "Dashboard.%s: hozirça faqat {name: period, type: period} parametri bor", name)
			continue
		}
		if out != nil {
			el.addf(pp, "Dashboard.%s: period parametri takrorlandi", name)
			continue
		}
		def := p.Default
		if def == "" {
			def = "this_month"
		}
		ok := false
		for _, x := range DashboardPeriodPresets {
			ok = ok || x == def
		}
		if !ok {
			el.addf(pp+".default", "Dashboard.%s: default %q noma'lum (%s)", name, p.Default, strings.Join(DashboardPeriodPresets, ", "))
		}
		out = &DashboardPeriod{Default: def}
	}
	return out
}

func parseKPIWarn(el errorList, p, name string, raw map[string]string) *KPIWarn {
	if len(raw) == 0 {
		return nil
	}
	if len(raw) != 1 {
		el.addf(p+".warn_at", "Dashboard.%s: warn_at bitta şart: {gt | gte | lt | lte: son}", name)
		return nil
	}
	for op, v := range raw {
		if op != "gt" && op != "gte" && op != "lt" && op != "lte" {
			el.addf(p+".warn_at", "Dashboard.%s: warn_at.%s noma'lum (gt, gte, lt, lte)", name, op)
			return nil
		}
		d, err := decimal.NewFromString(strings.TrimSpace(v))
		if err != nil {
			el.addf(p+".warn_at", "Dashboard.%s: warn_at.%s %q son emas", name, op, v)
			return nil
		}
		return &KPIWarn{Op: op, Value: d.String()}
	}
	return nil
}

// KPITrend — oxirgi N davr (dashbord davri bilan tugaydi): `trend: 6` yoki `trend: {periods: 6, by: week, type: line}`.
type KPITrend struct {
	Periods int
	By      string // "" (dashbord davri turi) | day | week | month | quarter | year
	Type    string // view: trend grafigi: line (standart) | bar | area
}

type rawKPITrend struct {
	Periods int    `yaml:"periods"`
	By      string `yaml:"by"`
	Type    string `yaml:"type"`
}

func (t *rawKPITrend) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		return n.Decode(&t.Periods)
	}
	type plain rawKPITrend
	return n.Decode((*plain)(t))
}

var trendUnits = map[string]bool{"": true, "day": true, "week": true, "month": true, "quarter": true, "year": true}

func parseKPITrend(el errorList, p, name string, raw *rawKPITrend, required bool) *KPITrend {
	if raw == nil {
		if required {
			return &KPITrend{Periods: 6, Type: "line"}
		}
		return nil
	}
	t := &KPITrend{Periods: raw.Periods, By: raw.By, Type: raw.Type}
	if t.Periods == 0 {
		t.Periods = 6
	}
	if t.Periods < 2 || t.Periods > 36 {
		el.addf(p+".trend", "Dashboard.%s: trend.periods 2..36 oraliğida", name)
	}
	if !trendUnits[t.By] {
		el.addf(p+".trend.by", "Dashboard.%s: trend.by %q noma'lum (day, week, month, quarter, year)", name, t.By)
	}
	if t.Type == "" {
		t.Type = "line"
	}
	if t.Type != "line" && t.Type != "bar" && t.Type != "area" {
		el.addf(p+".trend.type", "Dashboard.%s: trend.type %q noma'lum (line, bar, area)", name, t.Type)
	}
	return t
}
