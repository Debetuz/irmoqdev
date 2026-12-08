package metadata

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"gopkg.in/yaml.v3"
)

// ChartDef — BI diagrammasi alohida obyekt (0.30, BI-2; docs/bi.md): dataset ustida spetsifikatsiya ("ölçovlar x
// ko'rsatkiçlar x filtrlar"), bir nechta dashbordda qayta işlatiladi. SQL yo'q - so'rovni bi paketi tuzadi.
// Papka: `bi_charts/` (`charts/` - hisoblar rejasi).
type ChartDef struct {
	Name       string
	Title      string
	Synonyms   LocalizedString
	Folder     string
	Dataset    string
	Type       string
	Dimensions []string
	Measures   []ChartMeasure
	Filters    []ChartFilter
	Sort       []ChartSort
	Limit      int
	Target     *ChartTarget
	Compare    []string
	Trend      *KPITrend
	Good       string
	WarnAt     *KPIWarn
	Bars       []string // jadvalda ustun içida gistogramma (data bars)
	Hierarchy  []string // drill-down: birinçisi = Dimensions[0], bosilganda keyingisi
	Stacked    bool
	YLabel     string
}

// ChartMeasure — ko'rsatkiç va uning çiziliş usuli (combo'da har biri o'z turi, öng o'q, nuqta yozuvlari).
type ChartMeasure struct {
	Measure string
	Type    string // bar | line | area ("" - diagramma turi)
	Axis    string // left | right
	Labels  bool
}

// ChartFilter — doimiy filtr (dataset ustuni böyiça).
type ChartFilter struct {
	Field  string
	Op     string
	Value  string
	Values []string
}

// ChartSort — saralaş.
type ChartSort struct {
	Key  string
	Desc bool
}

// ChartTarget — progress/gauge maqsadi: shu dataset ko'rsatkiçi yoki son.
type ChartTarget struct {
	Measure string
	Value   string
}

// ChartTypes — çizuvçilar.
var ChartTypes = map[string]bool{"bar": true, "line": true, "area": true, "combo": true, "pie": true, "donut": true, "table": true,
	"kpi": true, "progress": true, "gauge": true, "funnel": true, "treemap": true}

type rawChart struct {
	Kind       string            `yaml:"kind"`
	Name       string            `yaml:"name"`
	Title      string            `yaml:"title"`
	Synonyms   map[string]string `yaml:"synonyms"`
	Folder     string            `yaml:"folder"`
	Dataset    string            `yaml:"dataset"`
	Type       string            `yaml:"type"`
	Dimensions []string          `yaml:"dimensions"`
	Measures   []rawChartMeasure `yaml:"measures"`
	Filters    []rawChartFilter  `yaml:"filters"`
	Sort       []ChartSortRaw    `yaml:"sort"`
	Limit      int               `yaml:"limit"`
	Target     *rawChartTarget   `yaml:"target"`
	Compare    []string          `yaml:"compare"`
	Trend      *rawKPITrend      `yaml:"trend"`
	Good       string            `yaml:"good"`
	WarnAt     map[string]string `yaml:"warn_at"`
	Bars       []string          `yaml:"bars"`
	Hierarchy  []string          `yaml:"hierarchy"`
	Stacked    bool              `yaml:"stacked"`
	YLabel     string            `yaml:"y_label"`
}

// rawChartMeasure — `revenue` yoki `{measure: revenue, type: line, axis: right, labels: true}`.
type rawChartMeasure struct {
	Measure string `yaml:"measure"`
	Type    string `yaml:"type"`
	Axis    string `yaml:"axis"`
	Labels  bool   `yaml:"labels"`
}

func (m *rawChartMeasure) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		m.Measure = n.Value
		return nil
	}
	type plain rawChartMeasure
	return n.Decode((*plain)(m))
}

type rawChartFilter struct {
	Field  string   `yaml:"field"`
	Op     string   `yaml:"op"`
	Value  string   `yaml:"value"`
	Values []string `yaml:"values"`
}

// ChartSortRaw — `{key, desc}`.
type ChartSortRaw struct {
	Key  string `yaml:"key"`
	Desc bool   `yaml:"desc"`
}

type rawChartTarget struct {
	Measure string `yaml:"measure"`
	Value   string `yaml:"value"`
}

var chartFilterOps = map[string]bool{"eq": true, "ne": true, "gt": true, "gte": true, "lt": true, "lte": true, "in": true}

func parseChart(el errorList, rc rawChart) *ChartDef {
	if !checkObjectName(el, "name", "Chart", rc.Name) {
		return nil
	}
	n := rc.Name
	c := &ChartDef{Name: n, Title: rc.Title, Synonyms: parseSynonyms(el, "synonyms", "Chart."+n, rc.Synonyms), Folder: strings.TrimSpace(rc.Folder),
		Dataset: rc.Dataset, Type: rc.Type, Dimensions: rc.Dimensions, Limit: rc.Limit, Compare: rc.Compare, Good: rc.Good,
		Bars: rc.Bars, Hierarchy: rc.Hierarchy, Stacked: rc.Stacked, YLabel: strings.TrimSpace(rc.YLabel)}
	if c.Dataset == "" {
		el.addf("dataset", "Chart.%s: dataset majburiy", n)
	}
	if !ChartTypes[c.Type] {
		el.addf("type", "Chart.%s: type %q noma'lum (bar, line, area, combo, pie, donut, table, kpi, progress, gauge, funnel, treemap)", n, rc.Type)
	}
	if len(rc.Measures) == 0 {
		el.addf("measures", "Chart.%s: measures (ko'rsatkiçlar) majburiy", n)
	}
	for i, m := range rc.Measures {
		p := fmt.Sprintf("measures[%d]", i)
		cm := ChartMeasure{Measure: m.Measure, Type: m.Type, Axis: m.Axis, Labels: m.Labels}
		if cm.Axis == "" {
			cm.Axis = "left"
		}
		if cm.Type != "" && cm.Type != "bar" && cm.Type != "line" && cm.Type != "area" {
			el.addf(p+".type", "Chart.%s: %s.type %q noma'lum (bar, line, area)", n, p, m.Type)
		}
		if cm.Axis != "left" && cm.Axis != "right" {
			el.addf(p+".axis", "Chart.%s: %s.axis %q (left yoki right)", n, p, m.Axis)
		}
		c.Measures = append(c.Measures, cm)
	}
	dims, ms := len(c.Dimensions), len(c.Measures)
	switch c.Type {
	case "bar", "line", "area", "combo":
		if dims < 1 {
			el.addf("dimensions", "Chart.%s: %s uçun kamida bitta ölçov (X o'qi)", n, c.Type)
		}
	case "pie", "donut", "funnel", "treemap":
		if dims != 1 || ms != 1 {
			el.addf("dimensions", "Chart.%s: %s - aynan bitta ölçov va bitta ko'rsatkiç", n, c.Type)
		}
	case "kpi", "progress", "gauge":
		if dims != 0 || ms != 1 {
			el.addf("dimensions", "Chart.%s: %s - ölçovsiz, bitta ko'rsatkiç", n, c.Type)
		}
	}
	if (c.Type == "progress" || c.Type == "gauge") != (rc.Target != nil) {
		el.addf("target", "Chart.%s: target (measure yoki value) faqat va albatta progress va gauge'da", n)
	}
	if rc.Target != nil {
		if (rc.Target.Measure == "") == (rc.Target.Value == "") {
			el.addf("target", "Chart.%s: target'da measure yoki value (bittasi)", n)
		} else if rc.Target.Value != "" {
			if _, err := decimal.NewFromString(rc.Target.Value); err != nil {
				el.addf("target.value", "Chart.%s: target.value %q son emas", n, rc.Target.Value)
			}
		}
		c.Target = &ChartTarget{Measure: rc.Target.Measure, Value: rc.Target.Value}
	}
	if c.Type != "kpi" && (len(rc.Compare) > 0 || rc.Trend != nil || len(rc.WarnAt) > 0) {
		el.addf("compare", "Chart.%s: compare, trend, warn_at faqat kpi'da", n)
	}
	for _, x := range rc.Compare {
		if !kpiCompares[x] {
			el.addf("compare", "Chart.%s: compare %q noma'lum (previous_period, previous_year)", n, x)
		}
	}
	if c.Type == "kpi" {
		c.Trend = parseKPITrend(el, "", "Chart."+n, rc.Trend, false)
		c.WarnAt = parseKPIWarn(el, "", "Chart."+n, rc.WarnAt)
	}
	if c.Good == "" {
		c.Good = "up"
	}
	if c.Good != "up" && c.Good != "down" {
		el.addf("good", "Chart.%s: good %q (up yoki down)", n, rc.Good)
	}
	if len(c.Bars) > 0 && c.Type != "table" {
		el.addf("bars", "Chart.%s: bars faqat table'da", n)
	}
	if len(c.Hierarchy) > 0 {
		if dims == 0 || c.Hierarchy[0] != c.Dimensions[0] || len(c.Hierarchy) < 2 {
			el.addf("hierarchy", "Chart.%s: hierarchy kamida 2 daraja, birinçisi dimensions[0] bilan bir xil", n)
		}
		if c.Type == "kpi" || c.Type == "progress" || c.Type == "gauge" {
			el.addf("hierarchy", "Chart.%s: %s'da drill-down yo'q", n, c.Type)
		}
	}
	if c.Stacked && c.Type != "bar" && c.Type != "area" && c.Type != "combo" {
		el.addf("stacked", "Chart.%s: stacked faqat bar, area, combo'da", n)
	}
	if c.Limit < 0 || c.Limit > 10000 {
		el.addf("limit", "Chart.%s: limit 0..10000", n)
	}
	for i, f := range rc.Filters {
		p := fmt.Sprintf("filters[%d]", i)
		if !chartFilterOps[f.Op] {
			el.addf(p+".op", "Chart.%s: op %q noma'lum (eq, ne, gt, gte, lt, lte, in)", n, f.Op)
		}
		if (f.Op == "in") != (len(f.Values) > 0) {
			el.addf(p, "Chart.%s: in - values röyxati bilan, boşqalar - value bilan", n)
		}
		c.Filters = append(c.Filters, ChartFilter{Field: f.Field, Op: f.Op, Value: f.Value, Values: f.Values})
	}
	for _, s := range rc.Sort {
		c.Sort = append(c.Sort, ChartSort{Key: s.Key, Desc: s.Desc})
	}
	return c
}

// checkCharts — diagrammalar dataset ustunlari va ko'rsatkiçlariga mos (dataset'lar hal qilingandan keyin).
func checkCharts(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Charts) {
		checkChart(el.withFile(fileOf["Chart."+name]), reg, reg.Charts[name])
	}
	// Dashbord vidjetlari: chart havolasi; slayserlar (BI-3).
	chartOf := func(n string) *ChartDef { return reg.Charts[n] }
	for _, dn := range sortedKeys(reg.Dashboards) {
		checkDashFilters(el.withFile(fileOf["Dashboard."+dn]), reg, reg.Dashboards[dn], chartOf)
		for i, w := range reg.Dashboards[dn].Widgets {
			if w.Chart == "" {
				continue
			}
			fel := el.withFile(fileOf["Dashboard."+dn])
			if _, ok := reg.Charts[w.Chart]; !ok {
				fel.addf(fmt.Sprintf("widgets[%d].chart", i), "Dashboard.%s: Chart.%s topilmadi", dn, w.Chart)
			}
			if w.DrillKind != "" {
				_, okJ := reg.Journals[w.DrillName]
				_, okR := reg.Reports[w.DrillName]
				if (w.DrillKind == "journal" && !okJ) || (w.DrillKind == "report" && !okR) {
					fel.addf(fmt.Sprintf("widgets[%d].drill", i), "Dashboard.%s: %s topilmadi", dn, w.Drill)
				}
			}
		}
	}
}

// checkChart — bitta diagrammani dataset ustunlari va ko'rsatkiçlariga soliştiradi.
func checkChart(fel errorList, reg *SchemaRegistry, c *ChartDef) {
	name := c.Name
	ds, ok := reg.Datasets[c.Dataset]
	if !ok {
		if c.Dataset != "" {
			fel.addf("dataset", "Chart.%s: Dataset.%s topilmadi", name, c.Dataset)
		}
		return
	}
	dimOK := func(dm string) bool {
		col, bucket, _ := strings.Cut(dm, ":")
		f, ok := ds.Field(col)
		return ok && (bucket == "" || (f.Type == TypeTimestamp && (bucket == "day" || bucket == "week" || bucket == "month" || bucket == "quarter" || bucket == "year")))
	}
	for _, dm := range append(append([]string{}, c.Dimensions...), c.Hierarchy...) {
		if !dimOK(dm) {
			fel.addf("dimensions", "Chart.%s: ölçov %q Dataset.%s ustuni (yoki sana:bo'lak) emas", name, dm, ds.Name)
		}
	}
	measures := map[string]bool{}
	for _, m := range c.Measures {
		if _, ok := ds.Measure(m.Measure); !ok {
			fel.addf("measures", "Chart.%s: Dataset.%s da %q ko'rsatkiçi yo'q", name, ds.Name, m.Measure)
		}
		measures[m.Measure] = true
	}
	if c.Target != nil && c.Target.Measure != "" {
		if _, ok := ds.Measure(c.Target.Measure); !ok {
			fel.addf("target", "Chart.%s: target ko'rsatkiçi %q yo'q", name, c.Target.Measure)
		}
	}
	for _, b := range c.Bars {
		if !measures[b] {
			fel.addf("bars", "Chart.%s: bars'da %q - diagramma ko'rsatkiçi emas", name, b)
		}
	}
	for _, f := range c.Filters {
		if _, ok := ds.Field(f.Field); !ok {
			fel.addf("filters", "Chart.%s: filtr ustuni %q Dataset.%s da yo'q", name, f.Field, ds.Name)
		}
	}
	keys := map[string]bool{}
	for _, d := range c.Dimensions {
		keys[d] = true
	}
	for _, m := range c.Measures {
		keys[m.Measure] = true
	}
	for _, s := range c.Sort {
		if !keys[s.Key] {
			fel.addf("sort", "Chart.%s: saralaş %q - ölçov yoki ko'rsatkiç emas", name, s.Key)
		}
	}
	if c.Trend != nil && ds.DateField == "" {
		fel.addf("trend", "Chart.%s: trend uçun Dataset.%s da date_field kerak", name, ds.Name)
	}
}

// ParseChartSpec — diagramma spetsifikatsiyasi (YAML yoki JSON) - sxemadagi kabi tekşiriladi (BI-2 oldindan köriş,
// BI-3 muharriri). Sxemaga qo'şilmaydi.
func ParseChartSpec(reg *SchemaRegistry, data []byte) (*ChartDef, error) {
	var errs SchemaErrors
	el := errorList{errs: &errs}
	var rc rawChart
	if err := yaml.Unmarshal(data, &rc); err != nil {
		return nil, SchemaErrors{{Msg: "diagramma: " + err.Error()}}
	}
	if rc.Name == "" {
		rc.Name = "Preview"
	}
	c := parseChart(el, rc)
	if c != nil {
		checkChart(el, reg, c)
	}
	if len(errs) > 0 {
		return nil, sortErrors(errs)
	}
	return c, nil
}
