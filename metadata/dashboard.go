package metadata

import (
	"fmt"
	"strings"
)

// DashboardDef — dashbord (2026-09-18, 1C "Рабочий стол"/vidjetlar tengdoshi,
// eng kichik skop): hisobotlarga havola qiluvchi vidjetlar ro'yxati.
// Bazada saqlanmaydi, hisoblash mantig'i YO'Q — har vidjet mavjud hisobotni
// (Report) chaqiradi va uni ko'rsatadi: jadval, diagramma yoki bitta jami
// qiymat. `dashboards/` papkasi bo'lmasa hech narsa o'zgarmaydi
// (pay-as-you-go).
type DashboardDef struct {
	Name     string
	Title    string
	Synonyms LocalizedString
	Widgets  []DashboardWidget
	// Refresh — avtomatik yangilash davri, soniya (2026-12-01; OneBase refresh_on). 0 — yo'q.
	Refresh int
	// Period — dashbord davri (0.30, analysis.go): nil - davr tanlovi yo'q.
	Period *DashboardPeriod
	// BI-3 (dashboard_bi3.go): katalog papkasi va slayserlar (dataset ustuni böyiça umumiy filtr).
	Folder  string
	Filters []DashFilter
}

// DashboardWidget — bitta vidjet.
type DashboardWidget struct {
	Report string
	Title  string
	// View — `table` (standart) | `chart` (hisobotda chart: bo'lishi shart) |
	// `total` (Value — hisobotning totals maydoni).
	View  string
	Value string
	// Actions - `view: actions` (2026-12-01; OneBase "страницы": tugmalar): tez havolalar; `view: setup` (O175) - birinçi qadamlar.
	Actions []DashboardAction
	// 0.30 (analysis.go): `view: kpi` - qiymat, soliştiriş (Compare), kiçik trend, rang (Good, WarnAt);
	// `view: trend` - oxirgi N davr grafigi. Drill - bosilganda ochiladi (bo'sh - vidjet hisoboti).
	Compare              []string
	Trend                *KPITrend
	Good                 string // up (standart) | down
	WarnAt               *KPIWarn
	Drill                string
	DrillKind, DrillName string
	// BI-0 (0.30): hisobot o'rniga dataset. kpi/trend - Value ko'rsatkiç nomi; chart/table - Dimensions va Measures,
	// ChartType: bar | line | area | pie.
	Dataset    string
	Dimensions []string
	Measures   []string
	ChartType  string
	// Chart — BI-2: alohida diagramma (kind: chart); vidjet faqat uni joylaydi.
	Chart string
	// Layout — BI-3: 12 ustunli to'rdagi joyi (nil - avtomatik joylaşuv).
	Layout *WidgetLayout
}

// DashboardAction — tugma: `open: Document.Sale` (yangi hujjat formasi), `Report.X`, `Catalog.X`,
// `Journal.X`, `Register.X`, `InformationRegister.X`, `Processor.X` (ishlov formasi), `Task.X`.
type DashboardAction struct {
	Open     string
	Kind     string // document | report | catalog | journal | register | info_register | processor | task | users (faqat view: setup)
	Name     string
	Synonyms LocalizedString
}

type rawDashAction struct {
	Open     string            `yaml:"open"`
	Synonyms map[string]string `yaml:"synonyms"`
}

var dashActionKinds = map[string]string{
	"Document": "document", "Report": "report", "Catalog": "catalog", "Journal": "journal",
	"Register": "register", "InformationRegister": "info_register", "Processor": "processor", "Task": "task",
}

// setupActionKinds - `view: setup` qadami: bajarilgani yozuv borligidan bilinadigan obyektlar.
var setupActionKinds = map[string]bool{"document": true, "catalog": true, "info_register": true}

// SetupUsers - `view: setup` qadami: foydalanuvçi va parol (kiriş yoqilgan bölsa bajarilgan).
const SetupUsers = "Users"

type rawDashboard struct {
	Kind     string            `yaml:"kind"`
	Name     string            `yaml:"name"`
	Title    string            `yaml:"title"`
	Synonyms map[string]string `yaml:"synonyms"`
	Widgets  []rawDashWidget   `yaml:"widgets"`
	Refresh  int               `yaml:"refresh"`
	Params   []rawDashParam    `yaml:"params"`
	Folder   string            `yaml:"folder"`
	Filters  []rawDashFilter   `yaml:"filters"`
}

type rawDashWidget struct {
	Report     string            `yaml:"report"`
	Title      string            `yaml:"title"`
	View       string            `yaml:"view"`
	Value      string            `yaml:"value"`
	Actions    []rawDashAction   `yaml:"actions"`
	Compare    []string          `yaml:"compare"`
	Trend      *rawKPITrend      `yaml:"trend"`
	Good       string            `yaml:"good"`
	WarnAt     map[string]string `yaml:"warn_at"`
	Drill      string            `yaml:"drill"`
	Dataset    string            `yaml:"dataset"`
	Dimensions []string          `yaml:"dimensions"`
	Measures   []string          `yaml:"measures"`
	ChartType  string            `yaml:"chart_type"`
	Chart      string            `yaml:"chart"`
	Layout     *WidgetLayout     `yaml:"layout"`
}

func parseDashboard(el errorList, rd rawDashboard) *DashboardDef {
	if !checkObjectName(el, "name", "Dashboard", rd.Name) {
		return nil
	}
	d := &DashboardDef{Name: rd.Name, Title: rd.Title, Synonyms: parseSynonyms(el, "synonyms", "Dashboard."+rd.Name, rd.Synonyms), Refresh: rd.Refresh}
	if rd.Refresh != 0 && (rd.Refresh < 10 || rd.Refresh > 3600) {
		el.addf("refresh", "Dashboard.%s: refresh %d — 10..3600 soniya (0 — yangilanmaydi)", rd.Name, rd.Refresh)
	}
	if len(rd.Widgets) == 0 {
		el.addf("widgets", "Dashboard.%s: kamida bitta vidjet bo'lishi kerak", rd.Name)
	}
	d.Period = parseDashParams(el, rd.Name, rd.Params)
	d.Folder = strings.TrimSpace(rd.Folder)
	d.Filters = parseDashFilters(el, rd.Name, rd.Filters)
	for i, w := range rd.Widgets {
		p := fmt.Sprintf("widgets[%d]", i)
		if w.Chart != "" {
			// BI-2: alohida diagramma - vidjet faqat uni joylaydi (turi, ko'rsatkiçlari - diagrammaning o'zida).
			if w.Report != "" || w.Dataset != "" || w.View != "" || w.Value != "" || len(w.Compare) > 0 || w.Trend != nil ||
				w.Good != "" || len(w.WarnAt) > 0 || len(w.Dimensions) > 0 || len(w.Measures) > 0 || w.ChartType != "" || len(w.Actions) > 0 {
				el.addf(p+".chart", "Dashboard.%s: chart vidjetida faqat chart, title va drill yoziladi - qolgani diagrammaning o'zida", rd.Name)
			}
			dw := DashboardWidget{Chart: w.Chart, Title: w.Title, View: "bichart"}
			if w.Drill != "" {
				if k, n, ok := parseDrillTarget(w.Drill); ok {
					dw.Drill, dw.DrillKind, dw.DrillName = w.Drill, k, n
				} else {
					el.addf(p+".drill", "Dashboard.%s: drill %q — Report.X yoki Journal.X", rd.Name, w.Drill)
				}
			}
			d.Widgets = append(d.Widgets, dw)
			continue
		}
		view := w.View
		if view == "" {
			view = "table"
		}
		switch view {
		case "table", "chart", "total", "actions", "setup", "kpi", "trend":
		default:
			el.addf(p+".view", "Dashboard.%s: %s.view %q noma'lum (table | chart | total | kpi | trend | actions | setup)", rd.Name, p, w.View)
		}
		dw := DashboardWidget{Report: w.Report, Title: w.Title, View: view, Value: w.Value}
		isKPI := view == "kpi" || view == "trend"
		if !isKPI && (len(w.Compare) > 0 || w.Trend != nil || w.Good != "" || len(w.WarnAt) > 0) {
			el.addf(p, "Dashboard.%s: compare, trend, good, warn_at faqat view: kpi yoki trend da", rd.Name)
		}
		if isKPI {
			if w.Value == "" {
				el.addf(p+".value", "Dashboard.%s: view: %s uchun value (hisobot son ustuni) majburiy", rd.Name, view)
			}
			for _, c := range w.Compare {
				if !kpiCompares[c] {
					el.addf(p+".compare", "Dashboard.%s: compare %q noma'lum (previous_period, previous_year)", rd.Name, c)
				}
			}
			if view == "trend" && len(w.Compare) > 0 {
				el.addf(p+".compare", "Dashboard.%s: compare faqat view: kpi da", rd.Name)
			}
			dw.Compare = w.Compare
			dw.Trend = parseKPITrend(el, p, rd.Name, w.Trend, view == "trend")
			dw.Good = w.Good
			if dw.Good == "" {
				dw.Good = "up"
			}
			if dw.Good != "up" && dw.Good != "down" {
				el.addf(p+".good", "Dashboard.%s: good %q noma'lum (up yoki down)", rd.Name, w.Good)
			}
			dw.WarnAt = parseKPIWarn(el, p, rd.Name, w.WarnAt)
		}
		if w.Drill != "" {
			if view == "actions" || view == "setup" {
				el.addf(p+".drill", "Dashboard.%s: view: %s da drill bo'lmaydi", rd.Name, view)
			} else if k, n, ok := parseDrillTarget(w.Drill); ok {
				dw.Drill, dw.DrillKind, dw.DrillName = w.Drill, k, n
			} else {
				el.addf(p+".drill", "Dashboard.%s: drill %q — Report.X yoki Journal.X", rd.Name, w.Drill)
			}
		}
		if view == "actions" || view == "setup" {
			if w.Report != "" {
				el.addf(p+".report", "Dashboard.%s: view: %s'da report bo'lmaydi", rd.Name, view)
			}
			if len(w.Actions) == 0 {
				el.addf(p+".actions", "Dashboard.%s: view: %s uchun kamida bitta tugma kerak", rd.Name, view)
			}
			for j, a := range w.Actions {
				ap := fmt.Sprintf("%s.actions[%d]", p, j)
				if view == "setup" && strings.TrimSpace(a.Open) == SetupUsers {
					dw.Actions = append(dw.Actions, DashboardAction{Open: SetupUsers, Kind: "users", Synonyms: parseSynonyms(el, ap+".synonyms", "Dashboard."+rd.Name, a.Synonyms)})
					continue
				}
				kind, name, ok := strings.Cut(strings.TrimSpace(a.Open), ".")
				k, known := dashActionKinds[kind]
				if view == "setup" && !setupActionKinds[k] {
					el.addf(ap+".open", "Dashboard.%s: view: setup qadami %q - Document.X | Catalog.X | InformationRegister.X | Users", rd.Name, a.Open)
					continue
				}
				if !ok || !known || name == "" {
					el.addf(ap+".open", "Dashboard.%s: open %q — Document.X | Report.X | Catalog.X | Journal.X | Register.X | InformationRegister.X | Processor.X | Task.X", rd.Name, a.Open)
					continue
				}
				dw.Actions = append(dw.Actions, DashboardAction{Open: a.Open, Kind: k, Name: name, Synonyms: parseSynonyms(el, ap+".synonyms", "Dashboard."+rd.Name, a.Synonyms)})
			}
		} else if w.Report == "" && w.Dataset == "" {
			el.addf(p+".report", "Dashboard.%s: %s.report bo'sh", rd.Name, p)
		}
		if w.Dataset != "" {
			if w.Report != "" {
				el.addf(p+".dataset", "Dashboard.%s: report va dataset birga yozilmaydi", rd.Name)
			}
			if view == "total" || view == "actions" || view == "setup" {
				el.addf(p+".view", "Dashboard.%s: dataset bilan view: kpi, trend, chart yoki table", rd.Name)
			}
			if (view == "chart" || view == "table") && len(w.Measures) == 0 {
				el.addf(p+".measures", "Dashboard.%s: dataset vidjetida measures (ko'rsatkiçlar) majburiy", rd.Name)
			}
			ct := w.ChartType
			if ct == "" {
				ct = "bar"
			}
			if ct != "bar" && ct != "line" && ct != "area" && ct != "pie" {
				el.addf(p+".chart_type", "Dashboard.%s: chart_type %q noma'lum (bar, line, area, pie)", rd.Name, w.ChartType)
			}
			dw.Dataset, dw.Dimensions, dw.Measures, dw.ChartType = w.Dataset, w.Dimensions, w.Measures, ct
		} else if len(w.Dimensions) > 0 || len(w.Measures) > 0 || w.ChartType != "" {
			el.addf(p+".dataset", "Dashboard.%s: dimensions, measures, chart_type faqat dataset bilan", rd.Name)
		}
		d.Widgets = append(d.Widgets, dw)
	}
	parseWidgetLayouts(el, d, rd.Widgets)
	return d
}

// linkDashboard — vidjetlar havola qilgan hisobotlarni va view talablarini
// tekshiradi.
func linkDashboard(el errorList, reg *SchemaRegistry, d *DashboardDef) {
	for i, w := range d.Widgets {
		p := fmt.Sprintf("widgets[%d]", i)
		if w.View == "actions" || w.View == "setup" {
			for j, a := range w.Actions {
				var found bool
				switch a.Kind {
				case "users":
					found = true
				case "document":
					_, found = reg.Documents[a.Name]
				case "report":
					_, found = reg.Reports[a.Name]
				case "catalog":
					_, found = reg.Catalogs[a.Name]
				case "journal":
					_, found = reg.Journals[a.Name]
				case "register":
					_, found = reg.Registers[a.Name]
				case "info_register":
					_, found = reg.InformationRegisters[a.Name]
				case "processor":
					_, found = reg.Processors[a.Name]
				case "task":
					_, found = reg.Tasks[a.Name]
				}
				if !found {
					el.addf(fmt.Sprintf("%s.actions[%d].open", p, j), "Dashboard.%s: %s topilmadi", d.Name, a.Open)
				}
			}
			continue
		}
		rep, ok := reg.Reports[w.Report]
		if !ok {
			if w.Report != "" {
				el.addf(p+".report", "Dashboard.%s: Report.%s topilmadi", d.Name, w.Report)
			}
			continue
		}
		if w.DrillKind != "" {
			_, okJ := reg.Journals[w.DrillName]
			_, okR := reg.Reports[w.DrillName]
			if (w.DrillKind == "journal" && !okJ) || (w.DrillKind == "report" && !okR) {
				el.addf(p+".drill", "Dashboard.%s: %s topilmadi", d.Name, w.Drill)
			}
		}
		switch w.View {
		case "chart":
			if rep.Chart == nil {
				el.addf(p+".view", "Dashboard.%s: Report.%s'da chart: yo'q — view: chart mumkin emas", d.Name, w.Report)
			}
		case "total", "kpi", "trend":
			if rep.Query != "" {
				// so'rov hisoboti (2026-12-01): ustunlar keyinroq (resolveQueryReports) ma'lum
				// bo'ladi — checkDashboardQueryTotals tekshiradi; qiymat — birinchi qatordan.
				continue
			}
			found := false
			for _, t := range rep.Totals {
				if t == w.Value {
					found = true
				}
			}
			if !found {
				el.addf(p+".value", "Dashboard.%s: %q Report.%s totals'ida yo'q (view: %s uchun value majburiy)", d.Name, w.Value, w.Report, w.View)
			}
		}
	}
}

// checkDashboardQueryTotals — `view: total` so'rov hisobotida (2026-12-01): `value`
// so'rov natijasining son ustuni bo'lishi shart (KPI — birinchi qator qiymati).
func checkDashboardQueryTotals(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Dashboards) {
		d := reg.Dashboards[name]
		for i, w := range d.Widgets {
			rep, ok := reg.Reports[w.Report]
			if !ok || (w.View != "total" && w.View != "kpi" && w.View != "trend") || rep.Query == "" {
				continue
			}
			f, ok := rep.fields[w.Value]
			if !ok || !f.Type.IsNumeric() {
				el.withFile(fileOf["Dashboard."+name]).addf(fmt.Sprintf("widgets[%d].value", i),
					"Dashboard.%s: %q Report.%s so'rovining son ustuni emas", name, w.Value, w.Report)
			}
		}
	}
}
