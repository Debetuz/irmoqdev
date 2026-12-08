package metadata

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// BI-3 (0.30, docs/bi.md): dashbord slayserlari (filters), vidjet joyi to'rda (layout) va bazada saqlanadigan
// dashbord spetsifikatsiyasini tekşiriş (ParseDashboardSpec).

// DashFilter — slayser: dataset ustuni nomi böyiça umumiy filtr. Qiymatlar şu ustunli dataset'dan (DISTINCT),
// tanlov şu ustuni bor har diagramma va dataset vidjetiga `in` sifatida beriladi, ustuni yo'q vidjetga ta'sir qilmaydi.
type DashFilter struct {
	Field    string
	Synonyms LocalizedString
}

type rawDashFilter struct {
	Field    string            `yaml:"field"`
	Synonyms map[string]string `yaml:"synonyms"`
}

// WidgetLayout — 12 ustunli to'rda: X 0..11, W 1..12 (X+W <= 12), Y >= 0, H 1..24 (qator birligi UI'da).
type WidgetLayout struct {
	X int `yaml:"x" json:"x"`
	Y int `yaml:"y" json:"y"`
	W int `yaml:"w" json:"w"`
	H int `yaml:"h" json:"h"`
}

func parseDashFilters(el errorList, name string, raw []rawDashFilter) []DashFilter {
	var out []DashFilter
	seen := map[string]bool{}
	for i, f := range raw {
		p := fmt.Sprintf("filters[%d]", i)
		if !identRe.MatchString(f.Field) {
			el.addf(p+".field", "Dashboard.%s: filtr maydoni %q - dataset ustuni nomi", name, f.Field)
			continue
		}
		if seen[f.Field] {
			el.addf(p+".field", "Dashboard.%s: %q filtri takrorlangan", name, f.Field)
			continue
		}
		seen[f.Field] = true
		out = append(out, DashFilter{Field: f.Field, Synonyms: parseSynonyms(el, p+".synonyms", "Dashboard."+name, f.Synonyms)})
	}
	return out
}

func parseWidgetLayouts(el errorList, d *DashboardDef, raw []rawDashWidget) {
	with := 0
	for i, w := range raw {
		if w.Layout == nil || i >= len(d.Widgets) {
			continue
		}
		with++
		l := *w.Layout
		if l.X < 0 || l.X > 11 || l.W < 1 || l.W > 12 || l.X+l.W > 12 || l.Y < 0 || l.Y > 1000 || l.H < 1 || l.H > 24 {
			el.addf(fmt.Sprintf("widgets[%d].layout", i), "Dashboard.%s: layout {x: %d, y: %d, w: %d, h: %d} - x 0..11, w 1..12, x+w <= 12, y >= 0, h 1..24",
				d.Name, l.X, l.Y, l.W, l.H)
			continue
		}
		d.Widgets[i].Layout = &l
	}
	if with > 0 && with != len(raw) {
		el.addf("widgets", "Dashboard.%s: layout biror vidjetda bo'lsa - hammasida bo'lishi kerak", d.Name)
	}
}

// checkDashFilters — har slayser maydoni kamida bitta vidjet dataset'ida (diagramma yoki dataset vidjeti) ustun
// sifatida bor va tenglik bilan soliştiriladigan turda.
func checkDashFilters(el errorList, reg *SchemaRegistry, d *DashboardDef, chartOf func(string) *ChartDef) {
	for i, f := range d.Filters {
		found := false
		for _, w := range d.Widgets {
			ds := w.Dataset
			if c := chartOf(w.Chart); w.Chart != "" && c != nil {
				ds = c.Dataset
			}
			def, ok := reg.Datasets[ds]
			if !ok {
				continue
			}
			col, ok := def.Field(f.Field)
			if !ok {
				continue
			}
			switch col.Type {
			case TypeString, TypeRef, TypeEnum, TypeInt64, TypeBool, TypeUUID:
				found = true
			default:
				el.addf(fmt.Sprintf("filters[%d].field", i), "Dashboard.%s: %q - %s turi slayserda yo'q (matn, havola, enum, butun son, bool)", d.Name, f.Field, col.Type)
				found = true
			}
		}
		if !found {
			el.addf(fmt.Sprintf("filters[%d].field", i), "Dashboard.%s: %q ustuni birorta vidjet dataset'ida yo'q", d.Name, f.Field)
		}
	}
}

// ParseDashboardSpec — bazadagi dashbord spetsifikatsiyasi (YAML yoki JSON) sxemadagi kabi tekşiriladi. chartOf -
// diagramma nomi böyiça (sxemadagi yoki bazadagi); nil - yo'q.
func ParseDashboardSpec(reg *SchemaRegistry, data []byte, chartOf func(string) *ChartDef) (*DashboardDef, error) {
	var errs SchemaErrors
	el := errorList{errs: &errs}
	var rd rawDashboard
	if err := yaml.Unmarshal(data, &rd); err != nil {
		return nil, SchemaErrors{{Msg: "dashbord: " + err.Error()}}
	}
	if rd.Name == "" {
		rd.Name = "Preview"
	}
	d := parseDashboard(el, rd)
	if d != nil {
		linkDashboard(el, reg, d)
		for i, w := range d.Widgets {
			p := fmt.Sprintf("widgets[%d]", i)
			if w.Chart != "" && chartOf(w.Chart) == nil {
				el.addf(p+".chart", "Dashboard.%s: Chart.%s topilmadi", d.Name, w.Chart)
			}
			if w.Chart != "" && w.DrillKind != "" {
				_, okJ := reg.Journals[w.DrillName]
				_, okR := reg.Reports[w.DrillName]
				if (w.DrillKind == "journal" && !okJ) || (w.DrillKind == "report" && !okR) {
					el.addf(p+".drill", "Dashboard.%s: %s topilmadi", d.Name, w.Drill)
				}
			}
			if w.Dataset != "" {
				if _, ok := reg.Datasets[w.Dataset]; !ok {
					el.addf(p+".dataset", "Dashboard.%s: Dataset.%s topilmadi", d.Name, w.Dataset)
				}
			}
		}
		checkDashFilters(el, reg, d, chartOf)
	}
	if len(errs) > 0 {
		return nil, sortErrors(errs)
	}
	return d, nil
}
