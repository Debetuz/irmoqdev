package metadata

import (
	"fmt"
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
	Name     string
	Title    string
	Synonyms LocalizedString
	Folder   string
	Source   string // query (jonli) | onec | http | excel | script (nusxa, BI-1)
	Query    string
	// BI-1 (nusxa manbalari): e'lon qilingan ustunlar, har birining manbadagi nomi (From) va 1C havolasini IRMOQ
	// elementiga aylantiriş (Lookup: maʼlumotnoma onec kaliti böyiça).
	Columns   []DatasetColumn
	OneC      *DatasetOneC
	HTTP      *DatasetHTTP
	Refresh   string // cron (reglament böyiça yangilaş); bo'ş - qo'lda yoki skriptdan
	Cron      *CronSpec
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

// DatasetColumn — nusxa ustuni manbasi.
type DatasetColumn struct {
	Field  string
	From   string // manbadagi nom: 1C xossasi (Контрагент_Key), JSON yöli (customer.id), Excel sarlavhasi
	Lookup bool   // `lookup: onec` - 1C GUID -> IRMOQ elementi (ref maydon, maʼlumotnomada onec: kaliti bilan)
}

// DatasetOneC — `onec:` manba: 1C OData obyekti (OData nomi), filtr.
type DatasetOneC struct {
	Source  string
	Object  string
	Filter  string
	OrderBy string // sahifalaş tartibi; standart Ref_Key (registrlarda masalan "Recorder_Key,LineNumber")
}

// DatasetHTTP — `http:` manba: nomli taşqi manzil (app.yaml http_endpoints), yöl va qatorlar massivi yöli.
type DatasetHTTP struct {
	Endpoint string
	Path     string
	Rows     string // JSON yöli: "data.items"; bo'ş - javobning o'zi massiv
}

// Snapshot — maʼlumot nusxada (jadval bi_<nom>), so'rov tilida `Dataset.X`.
func (d *DatasetDef) Snapshot() bool { return d.Source != "query" }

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
	Fields         []rawDatasetField            `yaml:"fields"`
	OneC           *rawDatasetOneC              `yaml:"onec"`
	HTTP           *rawDatasetHTTP              `yaml:"http"`
	Refresh        string                       `yaml:"refresh"`
}

type rawDatasetField struct {
	rawField `yaml:",inline"`
	From     string `yaml:"from"`
	Lookup   string `yaml:"lookup"`
}

type rawDatasetOneC struct {
	Source  string `yaml:"source"`
	Object  string `yaml:"object"`
	Filter  string `yaml:"filter"`
	OrderBy string `yaml:"order_by"`
}

type rawDatasetHTTP struct {
	Endpoint string `yaml:"endpoint"`
	Path     string `yaml:"path"`
	Rows     string `yaml:"rows"`
}

var datasetSources = map[string]bool{"query": true, "onec": true, "http": true, "excel": true, "script": true}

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
	if !datasetSources[d.Source] {
		el.addf("source", "Dataset.%s: source %q noma'lum (query, onec, http, excel, script)", rd.Name, rd.Source)
	}
	if d.Source == "query" {
		if strings.TrimSpace(d.Query) == "" {
			el.addf("query", "Dataset.%s: query (so'rov matni) majburiy", rd.Name)
		}
		if len(rd.Fields) > 0 || rd.OneC != nil || rd.HTTP != nil {
			el.addf("fields", "Dataset.%s: source: query'da ustunlar so'rovdan olinadi (fields, onec, http yozilmaydi)", rd.Name)
		}
	} else {
		if d.Query != "" {
			el.addf("query", "Dataset.%s: query faqat source: query'da", rd.Name)
		}
		if len(rd.Fields) == 0 {
			el.addf("fields", "Dataset.%s: nusxa manbasida fields (ustunlar) majburiy", rd.Name)
		}
		raws := make([]rawField, len(rd.Fields))
		for i, f := range rd.Fields {
			raws[i] = f.rawField
		}
		d.fields = parseFieldsOpt(el, "fields", raws, true)
		for i, f := range rd.Fields {
			p := fmt.Sprintf("fields[%d]", i)
			if f.Lookup != "" && f.Lookup != "onec" {
				el.addf(p+".lookup", "Dataset.%s: lookup %q - faqat onec", rd.Name, f.Lookup)
			}
			if f.Lookup == "onec" && (f.Type != "ref" || !strings.HasPrefix(f.Ref, "Catalog.")) {
				el.addf(p+".lookup", "Dataset.%s: lookup: onec faqat ref: Catalog.X maydonida", rd.Name)
			}
			if len(f.Refs) > 0 || (f.Type == "ref" && !strings.HasPrefix(f.Ref, "Catalog.") && !strings.HasPrefix(f.Ref, "Document.") && !strings.HasPrefix(f.Ref, "ChartOfAccounts.")) {
				el.addf(p+".ref", "Dataset.%s: nusxada havola faqat Catalog, Document yoki ChartOfAccounts'ga", rd.Name)
			}
			from := f.From
			if from == "" {
				from = f.Name
			}
			d.Columns = append(d.Columns, DatasetColumn{Field: f.Name, From: from, Lookup: f.Lookup == "onec"})
		}
		switch d.Source {
		case "onec":
			if rd.OneC == nil || rd.OneC.Source == "" || rd.OneC.Object == "" {
				el.addf("onec", "Dataset.%s: onec: {source, object} majburiy", rd.Name)
			} else {
				d.OneC = &DatasetOneC{Source: rd.OneC.Source, Object: rd.OneC.Object, Filter: rd.OneC.Filter, OrderBy: rd.OneC.OrderBy}
			}
		case "http":
			if rd.HTTP == nil || rd.HTTP.Endpoint == "" || !strings.HasPrefix(rd.HTTP.Path, "/") {
				el.addf("http", "Dataset.%s: http: {endpoint, path: /...} majburiy", rd.Name)
			} else {
				d.HTTP = &DatasetHTTP{Endpoint: rd.HTTP.Endpoint, Path: rd.HTTP.Path, Rows: rd.HTTP.Rows}
			}
		}
		if (rd.OneC != nil && d.Source != "onec") || (rd.HTTP != nil && d.Source != "http") {
			el.addf("source", "Dataset.%s: onec/http bo'limi source bilan mos emas", rd.Name)
		}
	}
	if d.Refresh = strings.TrimSpace(rd.Refresh); d.Refresh != "" {
		if d.Source == "query" || d.Source == "excel" || d.Source == "script" {
			el.addf("refresh", "Dataset.%s: refresh faqat onec va http manbasida (excel - fayl yuklaş, script - işlov)", rd.Name)
		} else if c, err := ParseCron(d.Refresh); err != nil {
			el.addf("refresh", "Dataset.%s: refresh: %v", rd.Name, err)
		} else {
			d.Cron = c
		}
	}
	n := &rd.Measures
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if n.Kind != 0 && n.Kind != yaml.MappingNode {
		el.addf("measures", "Dataset.%s: measures - xarita {nom: {expr: ...}}", rd.Name)
		return d
	}
	// yaml.Node da takror kalitni yaml.v3 tekşirmaydi, eachYAMLPair esa ikkinçisini taşlab ketadi: ular avval sanaladi.
	count := map[string]int{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		count[n.Content[i].Value]++
	}
	seen := map[string]bool{}
	eachYAMLPair(n, func(name string, v *yaml.Node) {
		if v.Kind == yaml.AliasNode {
			v = v.Alias
		}
		var rm rawMeasure
		if v.Kind == yaml.ScalarNode {
			rm.Expr = v.Value // qisqa yozuv: `revenue: SUM(amount)`
		} else if err := v.Decode(&rm); err != nil {
			el.addf("measures."+name, "Dataset.%s: %v", rd.Name, err)
			return
		}
		p := "measures." + name
		switch {
		case !measureNameRe.MatchString(name):
			el.addf(p, "Dataset.%s: ko'rsatkiç nomi %q - lotin harfi, raqam, _", rd.Name, name)
			return
		case seen[strings.ToLower(name)] || count[name] > 1:
			el.addf(p, "Dataset.%s: ko'rsatkiç %q takrorlandi", rd.Name, name)
			return
		case strings.TrimSpace(rm.Expr) == "":
			el.addf(p+".expr", "Dataset.%s: %s.expr majburiy", rd.Name, name)
			return
		case !measureFormats[rm.Format]:
			el.addf(p+".format", "Dataset.%s: format %q noma'lum (money, percent, thousands)", rd.Name, rm.Format)
		case rm.Scale != nil && (*rm.Scale < 0 || *rm.Scale > 10):
			el.addf(p+".scale", "Dataset.%s: scale 0..10", rd.Name)
		}
		seen[strings.ToLower(name)] = true
		d.Measures = append(d.Measures, MeasureDef{Name: name, Expr: strings.TrimSpace(rm.Expr), Scale: rm.Scale, Format: rm.Format,
			Synonyms: parseSynonyms(el, p+".synonyms", "Dataset."+rd.Name, rm.Synonyms)})
	})
	return d
}

// resolveDatasets — so'rov ustunlari (ReportQueryFields hook), date_field va ko'rsatkichlar (DatasetCheck hook).
func resolveDatasets(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Datasets) {
		d := reg.Datasets[name]
		fel := el.withFile(fileOf["Dataset."+name])
		if d.Snapshot() {
			resolveSnapshotDataset(fel, reg, d)
			continue
		}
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

// resolveSnapshotDataset — nusxa dataset: havolalar, date_field, manba (1C ulanişi, http manzil), lookup, ko'rsatkiçlar.
func resolveSnapshotDataset(fel errorList, reg *SchemaRegistry, d *DatasetDef) {
	for i := range d.fields {
		f := &d.fields[i]
		if f.Type != TypeRef || f.RefTarget == "" {
			continue
		}
		target, msg := resolveRef(reg, f.RefTarget)
		if msg != "" {
			fel.addf("fields."+f.Name, "Dataset.%s: %s", d.Name, msg)
			continue
		}
		f.resolved = target
	}
	for _, c := range d.Columns {
		if !c.Lookup {
			continue
		}
		f, _ := d.Field(c.Field)
		cat := reg.Catalogs[strings.TrimPrefix(f.RefTarget, "Catalog.")]
		if cat == nil || cat.OneC == nil || cat.OneC.Key == "" {
			fel.addf("fields."+c.Field, "Dataset.%s: lookup: onec - %s da onec: kaliti (key) yo'q", d.Name, f.RefTarget)
		}
	}
	if d.DateField != "" {
		if f, ok := d.Field(d.DateField); !ok || f.Type != TypeTimestamp {
			fel.addf("date_field", "Dataset.%s: date_field %q - sana (timestamp) ustuni bo'lishi kerak", d.Name, d.DateField)
		}
	}
	for _, c := range sortedKeys(d.ColumnSynonyms) {
		fel.addf("column_synonyms."+c, "Dataset.%s: nusxa manbasida sarlavha fields[].synonyms da yoziladi", d.Name)
	}
	if d.OneC != nil && reg.OneCSource(d.OneC.Source) == nil {
		fel.addf("onec.source", "Dataset.%s: 1C ulanişi %q app.yaml onec_sources da yo'q", d.Name, d.OneC.Source)
	}
	if d.HTTP != nil {
		if ep := reg.HTTPEndpoint(d.HTTP.Endpoint); ep == nil {
			fel.addf("http.endpoint", "Dataset.%s: %q app.yaml http_endpoints da yo'q", d.Name, d.HTTP.Endpoint)
		} else if ep.ChangesData {
			fel.addf("http.endpoint", "Dataset.%s: %q manziliga har sörov maʼlumotni özgartiradi (http_endpoints, changes_data) - dataset undan öqimaydi, öqiş uçun alohida nom eʼlon qiling", d.Name, d.HTTP.Endpoint)
		}
	}
	for _, m := range d.Measures {
		if _, clash := d.Field(m.Name); clash {
			fel.addf("measures."+m.Name, "Dataset.%s: ko'rsatkiç nomi %q ustun nomi bilan bir xil", d.Name, m.Name)
		}
	}
	if DatasetCheck != nil {
		if err := DatasetCheck(reg, d); err != nil {
			fel.addf("measures", "Dataset.%s: %v", d.Name, err)
		}
	}
}
