package metadata

import (
	"fmt"
	"maps"
)

// `query:` manbali hisobot (2026-09-23) — hisobot manbasi sifatida so'rov tili
// matni (docs/query_language.md). `source:` manbalaridan farqi:
//
//   - ustunlar, guruhlash, jami va tartib til matnining O'ZIDA yoziladi
//     (SELECT / GROUP BY / TOTALS / ORDER BY), shuning uchun YAML'dagi
//     `columns`/`group_by`/`totals`/`sort`/`period`/`balances`/`fill_gaps`
//     TAQIQLANADI (ikkita joyda ikki xil guruhlash — chalkashlik);
//   - filtr formasi so'rovning `&Parametr`laridan quriladi (manba maydonlari
//     bo'yicha teng-filtr emas);
//   - YAML'da faqat taqdimot qoladi: `format:` (shartli formatlash) va `chart:`.
//
// Ustunlar Parse/Link bosqichida aniqlanmaydi: so'rov matnini tahlil qilish
// sxemaning FINALIZE'dan keyingi lookup map'lariga tayanadi va `query` paketini
// talab qiladi — metadata uni import qila olmaydi (query metadata'ga bog'liq,
// aylanma bog'liqlik bo'lardi). Shuning uchun hook: ReportQueryFields.

// ReportQuerySchema — so'rov matnidan chiqadigan ustunlar va parametrlar.
type ReportQuerySchema struct {
	Fields []FieldDef // natija ustunlari, tartib bilan
	Params []FieldDef // &Parametrlar (filtr formasi uchun), tartib bilan
}

// ReportQueryFields — so'rov matnini sxema bo'yicha tekshirib, ustunlari va
// parametrlarini qaytaradi. `query` paketi init()da o'rnatadi (qarang
// query/report.go). O'rnatilmagan bo'lsa — `query:` manbali hisobot yuklashda
// ANIQ xato bilan rad etiladi (jim e'tiborsiz qoldirilmaydi).
var ReportQueryFields func(src string, reg *SchemaRegistry) (*ReportQuerySchema, error)

// QueryParams — `query:` hisobotining parametrlari (&Nom), tartib bilan; boshqa
// hisobotlarda bo'sh.
func (r *ReportDef) QueryParams() []FieldDef { return r.queryParams }

// checkQueryReport — `query:` berilganda taqiqlangan kalitlar (Parse bosqichi).
func checkQueryReport(el errorList, rr rawReport, r *ReportDef) {
	if rr.Source != "" {
		el.addf("query", "Report.%s: query va source bir vaqtda berilmaydi — so'rov o'z manbasini o'zi tanlaydi (FROM)", rr.Name)
	}
	forbidden := []struct {
		path, key string
		empty     bool
	}{
		{"columns", "columns", len(rr.Columns) == 0},
		{"group_by", "group_by", len(rr.GroupBy) == 0},
		{"totals", "totals", len(rr.Totals) == 0},
		{"sort", "sort", len(rr.Sort) == 0},
		{"period", "period", rr.Period == ""},
		{"balances", "balances", !rr.Balances},
		{"fill_gaps", "fill_gaps", !rr.FillGaps},
	}
	for _, f := range forbidden {
		if !f.empty {
			el.addf(f.path, "Report.%s: query manbasida %s ishlatilmaydi — buni so'rov matnining o'zida yozing (SELECT / GROUP BY / TOTALS / ORDER BY)", rr.Name, f.key)
		}
	}
}

// resolveQueryReports — Finalize'dan KEYINGI bosqich: har `query:` hisobotining
// so'rov matni tahlil qilinadi, natija ustunlari hisobot maydonlariga aylanadi
// va taqdimot (format/chart) shu ustunlarga qarab tekshiriladi.
func resolveQueryReports(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Reports) {
		if r := reg.Reports[name]; r.Query != "" {
			resolveQueryReport(el.withFile(fileOf["Report."+name]), reg, r)
		}
	}
}

// resolveQueryReport - bitta `query:` hisoboti. false - ustunlari aniqlanmadi.
func resolveQueryReport(el errorList, reg *SchemaRegistry, r *ReportDef) bool {
	if ReportQueryFields == nil {
		el.addf("query", "Report.%s: query manbali hisobot uchun so'rov tili ulanmagan (dastur `query` paketini import qilishi kerak)", r.Name)
		return false
	}
	sch, err := ReportQueryFields(r.Query, reg)
	if err != nil {
		el.addf("query", "Report.%s: %v", r.Name, err)
		return false
	}
	r.fields = indexFields(sch.Fields)
	r.order = r.order[:0]
	for _, f := range sch.Fields {
		r.order = append(r.order, f.Name)
	}
	r.queryParams = sch.Params
	applyParamSynonyms(el, r)
	if len(sch.Fields) == 0 {
		el.addf("query", "Report.%s: so'rov birorta ustun qaytarmaydi", r.Name)
		return false
	}
	checkReportPresentation(el, r)
	return true
}

// ParseReportSpec - hisobot fayli matni sxema yuklagandagidek tekşiriladi (Konfigurator «Köriş», O120), lekin reg'ga qöşilmaydi.
// Xato bölsa ham ustunlari aniqlangan hisobot qaytadi: sörovdan yöqolgan ustunga qöyilgan qoida ustunlar röyxatini yopmaydi.
func ParseReportSpec(reg *SchemaRegistry, data []byte) (*ReportDef, error) {
	return parseReportSpec(reg, data, true)
}

// ParseReportSpecAlone - ParseReportSpec, lekin boşqa hisobotlarning şunga havolasi (drill) tekşirilmaydi: hisobotni işga tuşirişga
// ular kerak emas.
func ParseReportSpecAlone(reg *SchemaRegistry, data []byte) (*ReportDef, error) {
	return parseReportSpec(reg, data, false)
}

func parseReportSpec(reg *SchemaRegistry, data []byte, incoming bool) (*ReportDef, error) {
	var errs SchemaErrors
	el := errorList{errs: &errs}
	rr := rawReport{}
	if !strictUnmarshal(el, data, &rr) {
		return nil, sortErrors(errs)
	}
	r := parseReport(el, rr)
	if r == nil {
		return nil, sortErrors(errs)
	}
	own := *reg
	own.Reports = maps.Clone(reg.Reports) // drill saqlaşdagidek tekşiriladi: nişonlarning nişonlari ham kerak
	if own.Reports == nil {
		own.Reports = map[string]*ReportDef{}
	}
	own.Reports[r.Name] = r
	var known bool
	if r.Query != "" {
		known = resolveQueryReport(el, &own, r)
	} else {
		linkReport(el, &own, r)
		known = len(r.fields) > 0
	}
	if !known {
		return nil, sortErrors(errs)
	}
	if incoming {
		checkReportDrills(el, &own, map[string]string{})
	} else {
		checkReportDrill(el, &own, r.Name)
	}
	if len(errs) > 0 {
		return r, sortErrors(errs)
	}
	return r, nil
}

// applyParamSynonyms - param_synonyms kalitlari so'rov parametrlariga mos bo'lishi shart;
// berilgan tillar parametr nomiga qöyiladi (filtr formasida shu nom ko'rinadi).
func applyParamSynonyms(el errorList, r *ReportDef) {
	for _, name := range sortedKeys(r.ParamSynonyms) {
		found := false
		for i := range r.queryParams {
			if r.queryParams[i].Name == name {
				r.queryParams[i].Synonyms = MergeSynonyms(r.queryParams[i].Synonyms, r.ParamSynonyms[name])
				found = true
			}
		}
		if !found {
			el.addf("param_synonyms."+name, "Report.%s: param_synonyms'da %q - so'rovda bunday &parametr yo'q", r.Name, name)
		}
	}
}

// checkReportPresentation — taqdimot qoidalari (shartli formatlash va
// diagramma) hisobot ustunlariga mos ekanini tekshiradi. Manbali hisobotda
// Link bosqichida, `query:` hisobotida — so'rov ustunlari aniqlangandan keyin
// chaqiriladi (ikkalasi ham r.fields/EffectiveColumns ustida ishlaydi).
func checkReportPresentation(el errorList, r *ReportDef) {
	// Ustun sarlavhalari (2026-09-24): kalit hisobot maydoni bo'lishi shart;
	// berilgan tillar maydon sinonimi ustiga qöyiladi (UI `lbl()` shuni ko'rsatadi).
	for _, name := range sortedKeys(r.ColumnSynonyms) {
		f, ok := r.fields[name]
		if !ok {
			el.addf("column_synonyms."+name, "Report.%s: column_synonyms'da %q — bunday ustun yo'q", r.Name, name)
			continue
		}
		f.Synonyms = MergeSynonyms(f.Synonyms, r.ColumnSynonyms[name])
		r.fields[name] = f
	}
	for i, f := range r.Format {
		fd, ok := r.fields[f.Field]
		if !ok {
			el.addf(fmt.Sprintf("format[%d].field", i), "Report.%s: format maydoni %q manbada yo'q", r.Name, f.Field)
			continue
		}
		if !fd.Type.IsNumeric() && f.Op != "eq" && f.Op != "ne" {
			el.addf(fmt.Sprintf("format[%d].op", i), "Report.%s: %q maydoni son emas — faqat eq/ne mumkin", r.Name, f.Field)
			continue
		}
		if msg := formatValueProblem(fd, f.Value); msg != "" {
			el.addf(fmt.Sprintf("format[%d].value", i), "Report.%s: format maydoni %q: %s", r.Name, f.Field, msg)
		}
	}
	if r.Chart != nil {
		cols := map[string]bool{}
		for _, c := range r.EffectiveColumns() {
			cols[c] = true
		}
		if !cols[r.Chart.Label] {
			el.addf("chart.label", "Report.%s: chart.label %q hisobot ustunlarida yo'q", r.Name, r.Chart.Label)
		}
		for _, v := range r.Chart.Values() {
			if !cols[v] {
				el.addf("chart.value", "Report.%s: chart.value %q hisobot ustunlarida yo'q", r.Name, v)
			} else if fd := r.fields[v]; !fd.Type.IsNumeric() {
				el.addf("chart.value", "Report.%s: chart.value %q son bo'lishi kerak (turi: %s)", r.Name, v, fd.Type)
			}
		}
	}
}
