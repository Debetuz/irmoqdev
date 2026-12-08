package metadata

import (
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// DatasetDef — BI maʼlumot tüplami (0.30, BI-0; docs/bi.md): dashbord diagrammalari uchun manba va unga tegişli
// nomli ölçovlar (measures). BI-0'da faqat `source: query` (so'rov tili, jonli, faqat öqiş). Diagramma
// "ölçovlar (dimensions) x ko'rsatkichlar (measures) x filtrlar" spetsifikatsiyasi bilan so'raydi, SQL'ni server
// tuzadi (bi paketi). Ölçov bir marta yoziladi va har diagrammada joriy filtrga qarab hisoblanadi.
type DatasetDef struct {
	Name      string
	Title     string
	Synonyms  LocalizedString
	Folder    string
	Source    string // "query"
	Query     string
	DateField string // vaqt funksiyalari (PREV_YEAR, YTD) va dashbord davri uchun asosiy sana ustuni
	Measures  []MeasureDef
	// ColumnSynonyms — ustun sarlavhalari (so'rov ustuni maydon sinonimini meros olmaydi; hisobotlardagidek).
	ColumnSynonyms map[string]LocalizedString

	fields      []FieldDef // so'rov natijasi ustunlari (sxema yuklangandan keyin)
	queryParams []FieldDef
}

// MeasureDef — nomli ko'rsatkich. Expr: agregat ifoda (`SUM(revenue)`, `SHARE(SUM(revenue))`), vaqt funksiyasi
// (`PREV_YEAR(revenue)`) yoki boşqa ko'rsatkichlar ustida arifmetika (`revenue - revenue_py`).
type MeasureDef struct {
	Name     string
	Expr     string
	Scale    *int   // hosila ko'rsatkich natijasi kasr xonalari (standart 2)
	Format   string // "" | money | percent | thousands
	Synonyms LocalizedString
}

// Fields — dataset ustunlari (so'rov natijasi), tartib bilan.
func (d *DatasetDef) Fields() []FieldDef { return d.fields }

// Field — nom böyiça ustun.
func (d *DatasetDef) Field(name string) (FieldDef, bool) {
	for _, f := range d.fields {
		if f.Name == name {
			return f, true
		}
	}
	return FieldDef{}, false
}

// Params — dataset so'rovining &Parametrlari.
func (d *DatasetDef) Params() []FieldDef { return d.queryParams }

// Measure — nom böyiça ko'rsatkich.
func (d *DatasetDef) Measure(name string) (*MeasureDef, bool) {
	for i := range d.Measures {
		if d.Measures[i].Name == name {
			return &d.Measures[i], true
		}
	}
	return nil, false
}

// DatasetCheck — ko'rsatkichlarni tekşirish (bi paketi init()da o'rnatadi; o'rnatilmagan bo'lsa ko'rsatkichlar
// faqat sintaksis böyiça emas, umuman tekşirilmaydi - bi'ni ulamagan dastur ularni bajarmaydi ham).
var DatasetCheck func(reg *SchemaRegistry, d *DatasetDef) error

var measureNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var measureFormats = map[string]bool{"": true, "money": true, "percent": true, "thousands": true}

type rawDataset struct {
	Kind           string                       `yaml:"kind"`
	Name           string                       `yaml:"name"`
	Title          string                       `yaml:"title"`
	Synonyms       map[string]string            `yaml:"synonyms"`
	Folder         string                       `yaml:"folder"`
	Source         string                       `yaml:"source"`
	Query          string                       `yaml:"query"`
	DateField      string                       `yaml:"date_field"`
	Measures       yaml.Node                    `yaml:"measures"`
	ColumnSynonyms map[string]map[string]string `yaml:"column_synonyms"`
}

type rawMeasure struct {
	Expr     string            `yaml:"expr"`
	Scale    *int              `yaml:"scale"`
	Format   string            `yaml:"format"`
	Synonyms map[string]string `yaml:"synonyms"`
}

func parseDataset(el errorList, rd rawDataset) *DatasetDef {
	if !checkObjectName(el, "name", "Dataset", rd.Name) {
		return nil
	}
	d := &DatasetDef{Name: rd.Name, Title: rd.Title, Synonyms: parseSynonyms(el, "synonyms", "Dataset."+rd.Name, rd.Synonyms),
		Folder: strings.TrimSpace(rd.Folder), Source: rd.Source, Query: rd.Query, DateField: rd.DateField}
	if d.Source == "" {
		d.Source = "query"
	}
	if len(rd.ColumnSynonyms) > 0 {
		d.ColumnSynonyms = map[string]LocalizedString{}
		for c, syn := range rd.ColumnSynonyms {
			d.ColumnSynonyms[c] = parseSynonyms(el, "column_synonyms."+c, "Dataset."+rd.Name, syn)
		}
	}
	if d.Source != "query" {
		el.addf("source", "Dataset.%s: source %q — hozirça faqat query (onec, excel, http - keyingi bosqiçda)", rd.Name, rd.Source)
	}
	if strings.TrimSpace(d.Query) == "" {
		el.addf("query", "Dataset.%s: query (so'rov matni) majburiy", rd.Name)
	}
	n := &rd.Measures
	if n.Kind != 0 && n.Kind != yaml.MappingNode {
		el.addf("measures", "Dataset.%s: measures - xarita {nom: {expr: ...}}", rd.Name)
		return d
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		name := n.Content[i].Value
		var rm rawMeasure
		if n.Content[i+1].Kind == yaml.ScalarNode {
			rm.Expr = n.Content[i+1].Value // qisqa yozuv: `revenue: SUM(amount)`
		} else if err := n.Content[i+1].Decode(&rm); err != nil {
			el.addf("measures."+name, "Dataset.%s: %v", rd.Name, err)
			continue
		}
		p := "measures." + name
		switch {
		case !measureNameRe.MatchString(name):
			el.addf(p, "Dataset.%s: ko'rsatkiç nomi %q - lotin harfi, raqam, _", rd.Name, name)
			continue
		case seen[strings.ToLower(name)]:
			el.addf(p, "Dataset.%s: ko'rsatkiç %q takrorlandi", rd.Name, name)
			continue
		case strings.TrimSpace(rm.Expr) == "":
			el.addf(p+".expr", "Dataset.%s: %s.expr majburiy", rd.Name, name)
			continue
		case !measureFormats[rm.Format]:
			el.addf(p+".format", "Dataset.%s: format %q noma'lum (money, percent, thousands)", rd.Name, rm.Format)
		case rm.Scale != nil && (*rm.Scale < 0 || *rm.Scale > 10):
			el.addf(p+".scale", "Dataset.%s: scale 0..10", rd.Name)
		}
		seen[strings.ToLower(name)] = true
		d.Measures = append(d.Measures, MeasureDef{Name: name, Expr: strings.TrimSpace(rm.Expr), Scale: rm.Scale, Format: rm.Format,
			Synonyms: parseSynonyms(el, p+".synonyms", "Dataset."+rd.Name, rm.Synonyms)})
	}
	return d
}

// resolveDatasets — so'rov ustunlari (ReportQueryFields hook), date_field va ko'rsatkichlar (DatasetCheck hook).
func resolveDatasets(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Datasets) {
		d := reg.Datasets[name]
		fel := el.withFile(fileOf["Dataset."+name])
		if ReportQueryFields == nil {
			fel.addf("query", "Dataset.%s: so'rov tili ulanmagan (dastur `query` paketini import qilishi kerak)", name)
			continue
		}
		sch, err := ReportQueryFields(d.Query, reg)
		if err != nil {
			fel.addf("query", "Dataset.%s: %v", name, err)
			continue
		}
		d.fields, d.queryParams = sch.Fields, sch.Params
		for _, c := range sortedKeys(d.ColumnSynonyms) {
			found := false
			for i := range d.fields {
				if d.fields[i].Name == c {
					d.fields[i].Synonyms, found = d.ColumnSynonyms[c], true
				}
			}
			if !found {
				fel.addf("column_synonyms."+c, "Dataset.%s: %q ustuni yo'q", name, c)
			}
		}
		if d.DateField != "" {
			if f, ok := d.Field(d.DateField); !ok || f.Type != TypeTimestamp {
				fel.addf("date_field", "Dataset.%s: date_field %q - so'rov natijasining sana (timestamp) ustuni bo'lishi kerak", name, d.DateField)
			}
		}
		for _, m := range d.Measures {
			if _, clash := d.Field(m.Name); clash {
				fel.addf("measures."+m.Name, "Dataset.%s: ko'rsatkiç nomi %q ustun nomi bilan bir xil", name, m.Name)
			}
		}
		if DatasetCheck != nil {
			if err := DatasetCheck(reg, d); err != nil {
				fel.addf("measures", "Dataset.%s: %v", name, err)
			}
		}
	}
}

// checkDashboardDatasets — dataset vidjetlari: dataset, ko'rsatkiçlar va ölçovlar (dataset ustunlari ma'lum bo'lgandan keyin).
func checkDashboardDatasets(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Dashboards) {
		d := reg.Dashboards[name]
		fel := el.withFile(fileOf["Dashboard."+name])
		for i, w := range d.Widgets {
			if w.Dataset == "" {
				continue
			}
			p := "widgets[" + strconv.Itoa(i) + "]"
			ds, ok := reg.Datasets[w.Dataset]
			if !ok {
				fel.addf(p+".dataset", "Dashboard.%s: Dataset.%s topilmadi", name, w.Dataset)
				continue
			}
			ms := w.Measures
			if w.View == "kpi" || w.View == "trend" {
				ms = []string{w.Value}
				if w.Trend != nil && ds.DateField == "" {
					fel.addf(p+".trend", "Dashboard.%s: trend uçun Dataset.%s da date_field kerak", name, ds.Name)
				}
			}
			for _, m := range ms {
				if _, ok := ds.Measure(m); !ok {
					fel.addf(p+".measures", "Dashboard.%s: Dataset.%s da %q ko'rsatkiçi yo'q", name, ds.Name, m)
				}
			}
			for _, dm := range w.Dimensions {
				col, bucket, _ := strings.Cut(dm, ":")
				f, ok := ds.Field(col)
				if !ok || (bucket != "" && f.Type != TypeTimestamp) {
					fel.addf(p+".dimensions", "Dashboard.%s: ölçov %q Dataset.%s ustuni (yoki sana:bo'lak) emas", name, dm, ds.Name)
				}
			}
		}
	}
}
