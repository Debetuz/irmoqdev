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
}

// DashboardWidget — bitta vidjet.
type DashboardWidget struct {
	Report string
	Title  string
	// View — `table` (standart) | `chart` (hisobotda chart: bo'lishi shart) |
	// `total` (Value — hisobotning totals maydoni).
	View  string
	Value string
	// Actions — `view: actions` (2026-12-01; OneBase "страницы": tugmalar): tez havolalar.
	Actions []DashboardAction
}

// DashboardAction — tugma: `open: Document.Sale` (yangi hujjat formasi), `Report.X`, `Catalog.X`,
// `Journal.X`, `Register.X`, `InformationRegister.X`, `Processor.X` (ishlov formasi), `Task.X`.
type DashboardAction struct {
	Open     string
	Kind     string // document | report | catalog | journal | register | info_register | processor | task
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

type rawDashboard struct {
	Kind     string            `yaml:"kind"`
	Name     string            `yaml:"name"`
	Title    string            `yaml:"title"`
	Synonyms map[string]string `yaml:"synonyms"`
	Widgets  []rawDashWidget   `yaml:"widgets"`
	Refresh  int               `yaml:"refresh"`
}

type rawDashWidget struct {
	Report  string          `yaml:"report"`
	Title   string          `yaml:"title"`
	View    string          `yaml:"view"`
	Value   string          `yaml:"value"`
	Actions []rawDashAction `yaml:"actions"`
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
	for i, w := range rd.Widgets {
		p := fmt.Sprintf("widgets[%d]", i)
		view := w.View
		if view == "" {
			view = "table"
		}
		switch view {
		case "table", "chart", "total", "actions":
		default:
			el.addf(p+".view", "Dashboard.%s: %s.view %q noma'lum (table | chart | total | actions)", rd.Name, p, w.View)
		}
		dw := DashboardWidget{Report: w.Report, Title: w.Title, View: view, Value: w.Value}
		if view == "actions" {
			if w.Report != "" {
				el.addf(p+".report", "Dashboard.%s: view: actions'da report bo'lmaydi", rd.Name)
			}
			if len(w.Actions) == 0 {
				el.addf(p+".actions", "Dashboard.%s: view: actions uchun kamida bitta tugma kerak", rd.Name)
			}
			for j, a := range w.Actions {
				ap := fmt.Sprintf("%s.actions[%d]", p, j)
				kind, name, ok := strings.Cut(strings.TrimSpace(a.Open), ".")
				k, known := dashActionKinds[kind]
				if !ok || !known || name == "" {
					el.addf(ap+".open", "Dashboard.%s: open %q — Document.X | Report.X | Catalog.X | Journal.X | Register.X | InformationRegister.X | Processor.X | Task.X", rd.Name, a.Open)
					continue
				}
				dw.Actions = append(dw.Actions, DashboardAction{Open: a.Open, Kind: k, Name: name, Synonyms: parseSynonyms(el, ap+".synonyms", "Dashboard."+rd.Name, a.Synonyms)})
			}
		} else if w.Report == "" {
			el.addf(p+".report", "Dashboard.%s: %s.report bo'sh", rd.Name, p)
		}
		d.Widgets = append(d.Widgets, dw)
	}
	return d
}

// linkDashboard — vidjetlar havola qilgan hisobotlarni va view talablarini
// tekshiradi.
func linkDashboard(el errorList, reg *SchemaRegistry, d *DashboardDef) {
	for i, w := range d.Widgets {
		p := fmt.Sprintf("widgets[%d]", i)
		if w.View == "actions" {
			for j, a := range w.Actions {
				var found bool
				switch a.Kind {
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
		switch w.View {
		case "chart":
			if rep.Chart == nil {
				el.addf(p+".view", "Dashboard.%s: Report.%s'da chart: yo'q — view: chart mumkin emas", d.Name, w.Report)
			}
		case "total":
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
				el.addf(p+".value", "Dashboard.%s: %q Report.%s totals'ida yo'q (view: total uchun value majburiy)", d.Name, w.Value, w.Report)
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
			if !ok || w.View != "total" || rep.Query == "" {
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
