package metadata

import (
	"fmt"
	"strings"
)

// ReportDef — hisobot (2026-09-18, 1C "Отчёты" tengdoshi, eng kichik skop).
//
// Hisobot — bazada SAQLANMAYDIGAN, faqat o'qiydigan ta'rif: mavjud bitta
// manbadan (registr, spravochnik, hujjat sarlavhasi, ma'lumot registri,
// buxgalteriya registri — provodkalar)
// ustunlarni tanlaydi, ixtiyoriy guruhlaydi, decimal/int maydonlarni
// yig'adi, tartiblaydi va shartli formatlash qoidalarini belgilaydi.
// Storage'ga ta'siri YO'Q (jadval/ustun yaratilmaydi) — `reports/` papkasi
// bo'lmasa, hech narsa o'zgarmaydi (pay-as-you-go).
//
// Skop (ataylab kichik): bitta manba, faqat teng (=) filtr (foydalanuvchi
// hisobotni ochganda beradi), guruhlash — manba maydonlari bo'yicha.
// Hali YO'Q: bir nechta manbani birlashtirish (JOIN), o'z hisoblangan
// maydonlari, davr bo'yicha guruhlash (kun/oy), diagramma, dashbord.
type ReportDef struct {
	Name     string
	Title    string
	Synonyms LocalizedString

	// Source — "Register.Stock" ko'rinishidagi manba; SourceKind/SourceName
	// shundan ajratilgan (`register` | `catalog` | `document` |
	// `information_register`).
	Source     string
	SourceKind string
	SourceName string

	// Query — `query:` manbasi (2026-09-23): so'rov tili matni (docs/query_language.md).
	// Berilsa `source:` bo'lmaydi; ustunlar, guruhlash, jami va tartib til matnining
	// O'ZIDA yoziladi (SELECT / GROUP BY / TOTALS / ORDER BY), YAML'da faqat taqdimot
	// (`format:`, `chart:`) qoladi. Ustunlar va parametrlar sxema YUKLANGANDAN KEYIN
	// aniqlanadi — qarang report_query.go (ReportQueryFields).
	Query string

	// FilterForm — "Отбор" formasi joylaşuvi (0.35, nil - standart).
	FilterForm *ReportFilterForm

	// Period — FAQAT `RegisterTurnover.<Registr>` manbasi uchun (2026-09-19): aylanma davri
	// (day | week | month | quarter | year). Boshqa manbada bo'sh bo'lishi shart.
	Period string
	// Balances — FAQAT RegisterTurnover manbasi (2026-09-19): har davr uchun boshlang'ich va
	// oxirgi qoldiq maydonlari (`<res>_opening`, `<res>_closing`) ham qo'shiladi.
	Balances bool
	// FillGaps — FAQAT RegisterTurnover manbasi: harakatsiz davr qatorlari ham chiqadi (1C
	// МетодДополнения); From/To berilganda ishlaydi (storage.RegisterPeriodTurnoverQuery.FillGaps).
	FillGaps bool

	// Columns — ko'rsatiladigan ustunlar (tartib bilan). Bo'sh bo'lsa:
	// guruhlanmagan hisobotda manbaning barcha maydonlari; guruhlangan
	// hisobotda GroupBy + Totals.
	Columns []string
	// GroupBy — guruhlash maydonlari. Bo'lsa, hisobot guruhlangan: har
	// noyob kombinatsiya uchun BITTA qator, Totals yig'iladi, ustunlar
	// faqat GroupBy/Totals'dan bo'lishi mumkin.
	GroupBy []string
	// GroupBucket — timestamp maydonini davr bo'yicha guruhlash: maydon nomi ->
	// day | month | year (YAML'da `group_by: [period:month]`). Bo'lmagan
	// maydon o'z qiymati bilan guruhlanadi.
	GroupBucket map[string]string
	// Totals — yig'iladigan decimal/int maydonlar (guruh yig'indisi va
	// umumiy jami qatori uchun).
	Totals []string
	Sort   []ReportSort
	Format []ReportFormatRule
	// ColumnSynonyms — ustun sarlavhasi tillar bo'yicha (2026-09-24): ustun nomi ->
	// nom. Asosan `query:` hisoboti uchun (u yerda ustun nomi `AS` bilan beriladi va
	// hech qanday maydon sinonimini meros olmaydi), lekin manbali hisobotda ham
	// maydon sinonimini almashtirish uchun ishlatilishi mumkin.
	ColumnSynonyms map[string]LocalizedString
	// ParamSynonyms - `query:` hisobotining &Parametrlari filtr formasidagi nomi (2026-12-16):
	// parametr nomi -> nom. Kalit so'rovda ishlatilgan parametr bo'lishi shart.
	ParamSynonyms map[string]LocalizedString
	// Chart — ixtiyoriy diagramma (2026-09-18): hisobot natijasi ustida sof
	// taqdimot, storage'ga ta'siri yo'q. nil — diagramma yo'q.
	Chart *ReportChart
	// Drill — ustunni bosganda ochiladigan jurnal yoki hisobot (0.30, analysis.go).
	Drill []ReportDrill
	// Calculated — hisoblanadigan ko'rsatkichlar (2026-12-01, report_calc.go).
	Calculated []ReportCalc
	// Pivot — svodnaya jadval (2026-12-01): guruhlash maydonlaridan biri (PivotField) ustunlarga yoyiladi,
	// kataklarda bitta ko'rsatkich (PivotValue, totals'dan) — masalan tovarlar x oylar.
	PivotField string
	PivotValue string

	fields map[string]FieldDef // manba maydonlari (Link'dan keyin)
	order  []string            // manba maydonlari e'lon qilingan tartibda
	dims   []string            // RegisterTurnover: registr ölçovlari (Filterable)

	queryParams []FieldDef // `query:` hisobotining &Parametrlari (filtr formasi uchun)
}

// ReportChart - hisobot diagrammasi. Turlar: `bar` (gorizontal ustunlar),
// `line` (chiziq), `pie` (halqa); Label - belgi ustuni, Value - son ustuni
// (ikkalasi ham hisobotning ko'rsatiladigan ustunlaridan). Pie'da manfiy
// yoki nol qiymatli bo'laklar UI'da chizilmaydi (legendada xira qoladi).
type ReportChart struct {
	Type  string
	Label string
	Value string
	// 0.30: bir nechta qator (Value o'rniga), ustma-ust ustunlar, Y o'qi yozuvi.
	Series  []ChartSeries
	Stacked bool
	YLabel  string
}

// ReportSort — bitta tartiblash kaliti.
type ReportSort struct {
	Field string
	Desc  bool
}

// ReportFormatRule — shartli formatlash: Field qiymati Op Value bo'lsa,
// Style qo'llanadi. Taqqoslash decimal/int uchun ANIQ (decimal), matn va
// boshqalar uchun faqat eq/ne.
type ReportFormatRule struct {
	Field string
	Op    string // eq | ne | lt | le | gt | ge
	Value string
	Style string // ok | warn | danger | muted
}

var reportFormatOps = map[string]bool{"eq": true, "ne": true, "lt": true, "le": true, "gt": true, "ge": true}
var reportFormatStyles = map[string]bool{"ok": true, "warn": true, "danger": true, "muted": true}

// Field — manba maydonini nomi bo'yicha topadi (Link'dan keyin).
func (r *ReportDef) Field(name string) (FieldDef, bool) {
	f, ok := r.fields[name]
	return f, ok
}

// ReportPeriodField - registr manbasidagi implicit davr ustuni.
func ReportPeriodField() FieldDef {
	return FieldDef{Name: "period", Type: TypeTimestamp, Synonyms: LocalizedString{"en": "Period", "ru": "Период", "uz-Cyrl": "Давр", "uz-Latn": "Davr"}}
}

// ReportMovementField - registr manbasidagi implicit yöʼnaliş ustuni.
func ReportMovementField() FieldDef {
	return FieldDef{Name: MovementKindColumn, Type: TypeEnum, Values: MovementKinds,
		Synonyms: LocalizedString{"en": "Movement kind", "ru": "Вид движения", "uz-Cyrl": "Ҳаракат тури", "uz-Latn": "Harakat turi"},
		ValueSynonyms: map[string]LocalizedString{
			MovementReceipt: {"en": "Receipt", "ru": "Приход", "uz-Cyrl": "Кирим", "uz-Latn": "Kirim"},
			MovementExpense: {"en": "Expense", "ru": "Расход", "uz-Cyrl": "Чиқим", "uz-Latn": "Çiqim"},
		}}
}

// GroupByRaw — group_by YAML'dagidek: davr bo'yicha guruhlanganlar `nom:bucket`.
func (r *ReportDef) GroupByRaw() []string {
	out := make([]string, len(r.GroupBy))
	for i, g := range r.GroupBy {
		if b := r.GroupBucket[g]; b != "" {
			out[i] = g + ":" + b
		} else {
			out[i] = g
		}
	}
	return out
}

// Grouped — hisobot guruhlanganmi.
func (r *ReportDef) Grouped() bool { return len(r.GroupBy) > 0 }

// EffectiveColumns — ustunlar ro'yxati, standart qiymatlar bilan (manba
// maydonlari tartibi `order` orqali beriladi).
func (r *ReportDef) EffectiveColumns() []string {
	if len(r.Columns) > 0 {
		return r.Columns
	}
	var out []string
	if r.Grouped() {
		out = append(append([]string{}, r.GroupBy...), r.Totals...)
	} else {
		out = r.sourceOrder()
	}
	for _, c := range r.Calculated {
		out = append(out, c.Name)
	}
	return out
}

func (r *ReportDef) sourceOrder() []string { return append([]string{}, r.order...) }

// EffectiveSourceFields — manba maydonlari (implicit period bilan) e'lon
// tartibida; filtr va standart ustunlar uchun.
func (r *ReportDef) EffectiveSourceFields() []string { return r.sourceOrder() }

type rawReport struct {
	Kind           string                       `yaml:"kind"`
	Name           string                       `yaml:"name"`
	Title          string                       `yaml:"title"`
	Synonyms       map[string]string            `yaml:"synonyms"`
	Source         string                       `yaml:"source"`
	Query          string                       `yaml:"query"`
	Period         string                       `yaml:"period"`
	Balances       bool                         `yaml:"balances"`
	FillGaps       bool                         `yaml:"fill_gaps"`
	Columns        []string                     `yaml:"columns"`
	GroupBy        []string                     `yaml:"group_by"`
	Totals         []string                     `yaml:"totals"`
	Sort           []rawReportSort              `yaml:"sort"`
	ColumnSynonyms map[string]map[string]string `yaml:"column_synonyms"`
	ParamSynonyms  map[string]map[string]string `yaml:"param_synonyms"`
	Format         []rawReportFormat            `yaml:"format"`
	Chart          *rawReportChart              `yaml:"chart"`
	Calculated     []rawReportCalc              `yaml:"calculated"`
	Pivot          *rawReportPivot              `yaml:"pivot"`
	Drill          rawReportDrills              `yaml:"drill"`
	FilterForm     *rawReportFilterForm         `yaml:"filter_form"`
}

// rawReportFilterForm — hisobot "Отбор" formasi (0.35): ustunlar soni, filtrlar tartibi va yaşirinlari.
type rawReportFilterForm struct {
	Columns int      `yaml:"columns"`
	Order   []string `yaml:"order"`
	Hidden  []string `yaml:"hidden"`
}

// ReportFilterForm — "Отбор" formasi joylaşuvi (faqat taqdimot). Nomlar - hisobot filtr maydonlari (sana oralig'i
// - maydon nomi bilan, "dan/gaça" juftligi birga). Columns 0 - avtomatik (4 tadan köp filtr - 2 ustun).
type ReportFilterForm struct {
	Columns int
	Order   []string
	Hidden  []string
}

type rawReportPivot struct {
	Field string `yaml:"field"`
	Value string `yaml:"value"`
}

type rawReportChart struct {
	Type    string           `yaml:"type"`
	Label   string           `yaml:"label"`
	Value   string           `yaml:"value"`
	Series  []rawChartSeries `yaml:"series"`
	Stacked bool             `yaml:"stacked"`
	YLabel  string           `yaml:"y_label"`
}

type rawReportSort struct {
	Field string `yaml:"field"`
	Desc  bool   `yaml:"desc"`
}

type rawReportFormat struct {
	Field string `yaml:"field"`
	Op    string `yaml:"op"`
	Value string `yaml:"value"`
	Style string `yaml:"style"`
}

// parseReport — faqat sintaksis darajasi (manba nomi formati); maydon
// nomlari manba ma'lum bo'lgach, Link bosqichida tekshiriladi.
func parseReport(el errorList, rr rawReport) *ReportDef {
	if !checkObjectName(el, "name", "Report", rr.Name) {
		return nil
	}
	r := &ReportDef{
		Name: rr.Name, Title: rr.Title, Source: rr.Source, Period: rr.Period, Balances: rr.Balances, FillGaps: rr.FillGaps,
		Synonyms: parseSynonyms(el, "synonyms", "Report."+rr.Name, rr.Synonyms),
		Columns:  rr.Columns, Totals: rr.Totals,
	}
	r.Calculated = parseReportCalcs(el, rr.Name, rr.Calculated)
	if ff := rr.FilterForm; ff != nil {
		if ff.Columns < 0 || ff.Columns > 4 {
			el.addf("filter_form.columns", "Report.%s: filter_form.columns %d - 0..4 (0 - avtomatik)", rr.Name, ff.Columns)
		}
		for _, part := range []struct {
			key  string
			list []string
		}{{"order", ff.Order}, {"hidden", ff.Hidden}} {
			seen := map[string]bool{}
			for i, n := range part.list {
				if !identRe.MatchString(n) || seen[n] {
					el.addf(fmt.Sprintf("filter_form.%s[%d]", part.key, i), "Report.%s: filtr nomi %q noto'g'ri yoki takrorlangan", rr.Name, n)
				}
				seen[n] = true
			}
		}
		r.FilterForm = &ReportFilterForm{Columns: ff.Columns, Order: ff.Order, Hidden: ff.Hidden}
	}
	if rr.Pivot != nil {
		r.PivotField, r.PivotValue = strings.TrimSpace(rr.Pivot.Field), strings.TrimSpace(rr.Pivot.Value)
	}
	if len(rr.Calculated) > 0 && strings.TrimSpace(rr.Query) != "" {
		el.addf("calculated", "Report.%s: so'rov tilidagi hisobotda calculated yo'q — ifodani SELECT'ga yozing", rr.Name)
	}
	for i, g := range rr.GroupBy {
		name, bucket, hasBucket := strings.Cut(g, ":")
		if hasBucket && bucket != "day" && bucket != "month" && bucket != "year" {
			el.addf(fmt.Sprintf("group_by[%d]", i), "Report.%s: group_by[%d] davr %q noma'lum (day | month | year)", rr.Name, i, bucket)
		}
		r.GroupBy = append(r.GroupBy, name)
		if hasBucket {
			if r.GroupBucket == nil {
				r.GroupBucket = map[string]string{}
			}
			r.GroupBucket[name] = bucket
		}
	}
	r.Query = strings.TrimSpace(rr.Query)
	if r.Query != "" {
		checkQueryReport(el, rr, r)
	} else {
		kind, name, ok := strings.Cut(rr.Source, ".")
		if !ok || name == "" {
			el.addf("source", "Report.%s: source \"Tur.Nom\" ko'rinishida bo'lishi kerak (masalan Register.Stock), berilgani: %q", rr.Name, rr.Source)
		} else {
			switch strings.ToLower(kind) {
			case "register":
				r.SourceKind = "register"
			case "catalog":
				r.SourceKind = "catalog"
			case "document":
				r.SourceKind = "document"
			case "informationregister", "information_register":
				r.SourceKind = "information_register"
			case "accountingregister", "accounting_register":
				r.SourceKind = "accounting_register"
			case "registerturnover", "register_turnover":
				r.SourceKind = "register_turnover"
			default:
				el.addf("source", "Report.%s: noma'lum manba turi %q (Register | RegisterTurnover | Catalog | Document | InformationRegister | AccountingRegister)", rr.Name, kind)
			}
			r.SourceName = name
		}
		switch {
		case r.SourceKind == "register_turnover" && !ReportTurnoverPeriods[rr.Period]:
			el.addf("period", "Report.%s: RegisterTurnover manbasi uchun period majburiy: day | week | month | quarter | year (berilgani: %q)", rr.Name, rr.Period)
		case r.SourceKind != "register_turnover" && rr.Period != "":
			el.addf("period", "Report.%s: period faqat RegisterTurnover manbasi uchun", rr.Name)
		}
		if r.SourceKind != "register_turnover" && (rr.Balances || rr.FillGaps) {
			el.addf("balances", "Report.%s: balances va fill_gaps faqat RegisterTurnover manbasi uchun", rr.Name)
		}
	}
	// Ustun sarlavhalari: kalitlar (ustun nomlari) KEYIN tekshiriladi —
	// `query:` hisobotida ustunlar finalize'dan keyin ma'lum bo'ladi.
	r.ColumnSynonyms = parseValueSynonyms(el, "column_synonyms", "Report."+rr.Name, "ustun", rr.ColumnSynonyms, nil)
	r.ParamSynonyms = parseValueSynonyms(el, "param_synonyms", "Report."+rr.Name, "parametr", rr.ParamSynonyms, nil)
	if len(r.ParamSynonyms) > 0 && rr.Query == "" {
		el.addf("param_synonyms", "Report.%s: param_synonyms faqat query: hisobotida (parametrlar so'rovdan olinadi)", rr.Name)
	}
	for i, s := range rr.Sort {
		if s.Field == "" {
			el.addf(fmt.Sprintf("sort[%d].field", i), "Report.%s: sort[%d].field bo'sh", rr.Name, i)
			continue
		}
		r.Sort = append(r.Sort, ReportSort{Field: s.Field, Desc: s.Desc})
	}
	for i, f := range rr.Format {
		p := fmt.Sprintf("format[%d]", i)
		switch {
		case f.Field == "":
			el.addf(p+".field", "Report.%s: format[%d].field bo'sh", rr.Name, i)
		case !reportFormatOps[f.Op]:
			el.addf(p+".op", "Report.%s: format[%d].op %q noma'lum (eq, ne, lt, le, gt, ge)", rr.Name, i, f.Op)
		case !reportFormatStyles[f.Style]:
			el.addf(p+".style", "Report.%s: format[%d].style %q noma'lum (ok, warn, danger, muted)", rr.Name, i, f.Style)
		default:
			r.Format = append(r.Format, ReportFormatRule{Field: f.Field, Op: f.Op, Value: f.Value, Style: f.Style})
		}
	}
	if rr.Chart != nil {
		r.Chart = parseReportChart(el, rr.Name, rr.Chart)
	}
	r.Drill = parseReportDrills(el, rr.Name, rr.Drill)
	return r
}

// linkReport — manbani hal qiladi va barcha maydon nomlarini tekshiradi.
func linkReport(el errorList, reg *SchemaRegistry, r *ReportDef) {
	if r.Query != "" {
		return // ustunlar finalize'dan keyin aniqlanadi — report_query.go
	}
	var fields []FieldDef
	implicitPeriod := false
	switch r.SourceKind {
	case "register":
		src, ok := reg.Registers[r.SourceName]
		if !ok {
			el.addf("source", "Report.%s: Register.%s topilmadi", r.Name, r.SourceName)
			return
		}
		fields = append(append(append(fields, src.Dimensions...), src.Resources...), src.Attributes...)
		implicitPeriod = true
	case "register_turnover":
		src, ok := reg.Registers[r.SourceName]
		if !ok {
			el.addf("source", "Report.%s: Register.%s topilmadi", r.Name, r.SourceName)
			return
		}
		if src.Kind != KindBalance {
			el.addf("source", "Report.%s: RegisterTurnover faqat balance turidagi registr uchun (%s: %s)", r.Name, src.Name, src.Kind)
			return
		}
		fields = TurnoverReportFields(src, r.Balances)
		for _, d := range src.Dimensions {
			r.dims = append(r.dims, d.Name)
		}
	case "catalog":
		src, ok := reg.Catalogs[r.SourceName]
		if !ok {
			el.addf("source", "Report.%s: Catalog.%s topilmadi", r.Name, r.SourceName)
			return
		}
		fields = append(fields, src.Attributes...)
	case "document":
		src, ok := reg.Documents[r.SourceName]
		if !ok {
			el.addf("source", "Report.%s: Document.%s topilmadi", r.Name, r.SourceName)
			return
		}
		fields = append(fields, src.HeaderFields...)
	case "information_register":
		src, ok := reg.InformationRegisters[r.SourceName]
		if !ok {
			el.addf("source", "Report.%s: InformationRegister.%s topilmadi", r.Name, r.SourceName)
			return
		}
		fields = append(append(fields, src.Dimensions...), src.Fields...)
		implicitPeriod = src.Periodic
	case "accounting_register":
		src, ok := reg.AccountingRegisters[r.SourceName]
		if !ok {
			el.addf("source", "Report.%s: AccountingRegister.%s topilmadi", r.Name, r.SourceName)
			return
		}
		// Provodka registri: debit/kredit hisoblari hisoblar rejasiga havola
		// (UI kod+nom bilan ko'rsatadi). Subkonto ustunlari (JSON) hisobotga
		// kirmaydi. Hisoblar rejasi nom bo'yicha olinadi: AccountingRegister.chart
		// pointer'i hisobotlar Link qilingandan KEYIN hal qilinadi (nil bo'lardi).
		chart, ok := reg.ChartsOfAccounts[src.ChartName]
		if !ok {
			return // hisoblar rejasi topilmasligini AccountingRegister'ning o'z Link'i xabar qiladi
		}
		acc := func(name string) FieldDef {
			return FieldDef{Name: name, Type: TypeRef, RefTarget: "ChartOfAccounts." + src.ChartName, resolved: chart}
		}
		fields = append(append(append(fields, acc("debit_account"), acc("credit_account")), src.Resources...), src.Attributes...)
		implicitPeriod = true
	default:
		return // parseReport allaqachon xabar bergan
	}
	r.fields = indexFields(fields)
	for _, f := range fields {
		r.order = append(r.order, f.Name)
	}
	if implicitPeriod {
		r.fields["period"] = ReportPeriodField()
		r.order = append(r.order, "period")
	}
	if r.SourceKind == "register" {
		// Yo'nalish (2026-09-19): registr manbasida implicit maydon; resurslar
		// hisobotda yo'nalish bo'yicha ISHORALANGAN ko'rinadi (expense = manfiy).
		r.fields[MovementKindColumn] = ReportMovementField()
		r.order = append(r.order, MovementKindColumn)
	}
	linkReportCalcs(el, r)

	check := func(path, what string, names []string, ok func(FieldDef) bool, hint string) {
		seen := map[string]bool{}
		for i, n := range names {
			p := fmt.Sprintf("%s[%d]", path, i)
			f, exists := r.fields[n]
			switch {
			case !exists:
				el.addf(p, "Report.%s: %s %q manbada (%s) yo'q", r.Name, what, n, r.Source)
			case seen[n]:
				el.addf(p, "Report.%s: %s %q takrorlangan", r.Name, what, n)
			case ok != nil && !ok(f):
				el.addf(p, "Report.%s: %s %q %s bo'lishi kerak (turi: %s)", r.Name, what, n, hint, f.Type)
			}
			seen[n] = true
		}
	}
	check("columns", "ustun", r.Columns, nil, "")
	check("group_by", "group_by maydoni", r.GroupBy, func(f FieldDef) bool { return f.Type != TypeDecimal }, "diskret (decimal emas)")
	for _, g := range r.GroupBy {
		if f, ok := r.fields[g]; ok && r.GroupBucket[g] != "" && f.Type != TypeTimestamp {
			el.addf("group_by", "Report.%s: %q davr (%s) bo'yicha guruhlanmaydi — timestamp emas (turi: %s)", r.Name, g, r.GroupBucket[g], f.Type)
		}
	}
	check("totals", "totals maydoni", r.Totals, func(f FieldDef) bool { return f.Type.IsNumeric() }, "son (int | decimal)")
	if r.SourceKind == "register_turnover" && r.Grouped() {
		// opening/closing yig'indisi davrlar bo'yicha yig'ilmaydi (boshlang'ich = birinchi davr, oxirgi = so'nggi davr) —
		// buning uchun davr guruhlash kalitida bo'lishi shart.
		hasPeriod := false
		for _, g := range r.GroupBy {
			hasPeriod = hasPeriod || g == "period"
		}
		for _, n := range r.Totals {
			if (strings.HasSuffix(n, "_opening") || strings.HasSuffix(n, "_closing")) && !hasPeriod {
				el.addf("totals", "Report.%s: totals maydoni %q davr bo'yicha yig'ilmaydi — group_by ga period kiriting", r.Name, n)
			}
		}
	}

	if !r.Grouped() && len(r.Totals) == 0 && len(r.Columns) == 0 && len(r.fields) == 0 {
		el.addf("columns", "Report.%s: manbada maydon yo'q", r.Name)
	}
	if r.Grouped() {
		if len(r.Totals) == 0 {
			el.addf("totals", "Report.%s: group_by berilgan, lekin totals bo'sh (nimani yig'ish kerak?)", r.Name)
		}
		allowed := map[string]bool{}
		for _, n := range r.GroupBy {
			allowed[n] = true
		}
		for _, n := range r.Totals {
			allowed[n] = true
		}
		for _, c := range r.Calculated {
			allowed[c.Name] = true
		}
		for i, c := range r.Columns {
			if !allowed[c] {
				el.addf(fmt.Sprintf("columns[%d]", i), "Report.%s: guruhlangan hisobotda ustun %q group_by yoki totals'da bo'lishi kerak", r.Name, c)
			}
		}
	}
	for i, s := range r.Sort {
		if _, ok := r.fields[s.Field]; !ok {
			el.addf(fmt.Sprintf("sort[%d].field", i), "Report.%s: sort maydoni %q manbada yo'q", r.Name, s.Field)
		}
	}
	if r.PivotField != "" || r.PivotValue != "" {
		if err := r.checkPivot(r.PivotField, r.PivotValue); err != nil {
			el.addf("pivot", "Report.%s: %v", r.Name, err)
		}
	}
	checkReportPresentation(el, r)
}

// checkPivot — pivot maydoni guruhlashda, ko'rsatkich totals'da bo'lishi shart.
func (r *ReportDef) checkPivot(field, value string) error {
	if !r.Grouped() {
		return fmt.Errorf("pivot faqat guruhlangan hisobotda (group_by)")
	}
	inGroup := false
	for _, g := range r.GroupBy {
		inGroup = inGroup || g == field
	}
	if !inGroup {
		return fmt.Errorf("pivot maydoni %q group_by'da yo'q", field)
	}
	inTotals := false
	for _, t := range r.Totals {
		inTotals = inTotals || t == value
	}
	if !inTotals {
		return fmt.Errorf("pivot ko'rsatkichi %q totals'da yo'q", value)
	}
	return nil
}

// WithPivot — ish vaqtidagi pivot varianti (2026-12-01): nusxa qaytaradi; field bo'sh — pivotsiz.
// value bo'sh bo'lsa — birinchi yig'iladigan maydon.
func (r *ReportDef) WithPivot(field, value string) (*ReportDef, error) {
	c := *r
	c.PivotField, c.PivotValue = "", ""
	if field == "" {
		return &c, nil
	}
	if value == "" && len(r.Totals) > 0 {
		value = r.Totals[0]
	}
	if err := r.checkPivot(field, value); err != nil {
		return nil, err
	}
	c.PivotField, c.PivotValue = field, value
	return &c, nil
}

// ReportTurnoverPeriods — `RegisterTurnover` hisobotida ruxsat etilgan davrlar (hujjat
// darajasi hisobotda yo'q: davr ustuni hujjat identifikatori bo'lib qolardi).
var ReportTurnoverPeriods = map[string]bool{"day": true, "week": true, "month": true, "quarter": true, "year": true}

// turnoverWords — kirim/chiqim/aylanma/boshlang'ich/oxirgi ustunlari nomi tillar bo'yicha.
var turnoverWords = map[string]map[string]string{
	"en":      {"receipt": "Receipt", "expense": "Expense", "turnover": "Turnover", "opening": "Opening balance", "closing": "Closing balance"},
	"ru":      {"receipt": "Приход", "expense": "Расход", "turnover": "Оборот", "opening": "Начальный остаток", "closing": "Конечный остаток"},
	"uz-Cyrl": {"receipt": "Кирим", "expense": "Чиқим", "turnover": "Айланма", "opening": "Бошланғич қолдиқ", "closing": "Охирги қолдиқ"},
	"uz-Latn": {"receipt": "Kirim", "expense": "Çiqim", "turnover": "Aylanma", "opening": "Boşlanğiç qoldiq", "closing": "Oxirgi qoldiq"},
}

// TurnoverReportFields — `RegisterTurnover.<Registr>` hisobot manbasining maydonlari
// (2026-09-19): `period` (matn: davr kaliti), registr o'lchovlari va har resurs uchun
// `<res>_receipt`, `<res>_expense`, `<res>_turnover` (balances bo'lsa yana `<res>_opening`,
// `<res>_closing`) — resurs turi/shkalasi bilan. Ustun nomlari "<resurs nomi> — Kirim" ko'rinishida
// sinonimlanadi (resursda sinonim bo'lsa). Konfigurator manba ro'yxati uchun balances=true (to'liq to'plam).
func TurnoverReportFields(src *RegisterDef, balances bool) []FieldDef {
	fields := []FieldDef{{Name: "period", Type: TypeString, Synonyms: LocalizedString{"en": "Period", "ru": "Период", "uz-Cyrl": "Давр", "uz-Latn": "Davr"}}}
	fields = append(fields, src.Dimensions...)
	suffixes := []string{"receipt", "expense", "turnover"}
	if balances {
		suffixes = append(suffixes, "opening", "closing")
	}
	for _, res := range src.Resources {
		for _, suffix := range suffixes {
			f := res
			f.Name = res.Name + "_" + suffix
			f.Synonyms = LocalizedString{}
			for lang, words := range turnoverWords {
				base := res.Synonyms.Get(lang)
				if base == "" {
					base = res.Name
				}
				f.Synonyms[lang] = base + " — " + words[suffix]
			}
			fields = append(fields, f)
		}
	}
	return fields
}

// Regroup — hisobotning ish vaqtidagi guruhlash varianti (2026-12-01, O8; OneBase runtime-report-settings):
// foydalanuvchi manba maydonlaridan guruhlash (`nom` yoki `nom:day|month|year`) va yig'iladigan maydonlarni
// tanlaydi. Asl hisobot o'zgarmaydi — nusxa qaytadi; qoidalar YAML'dagi bilan bir xil (decimal bo'yicha
// guruhlanmaydi, totals — son). Ustunlar standart (guruh + jami); tartib, shartli format va diagramma
// yangi ustunlarda bo'lmasa tashlanadi. `query:` hisobotida qo'llanmaydi (guruhlash so'rov matnida).
func (r *ReportDef) Regroup(groupBy, totals []string) (*ReportDef, error) {
	if r.Query != "" {
		return nil, fmt.Errorf("so'rov tilidagi hisobotda guruhlash so'rov matnida — o'zgartirib bo'lmaydi")
	}
	c := *r
	c.Columns, c.GroupBy, c.GroupBucket, c.Totals = nil, nil, nil, nil
	seen := map[string]bool{}
	for _, g := range groupBy {
		name, bucket, hasBucket := strings.Cut(strings.TrimSpace(g), ":")
		f, ok := r.fields[name]
		switch {
		case name == "":
			continue
		case !ok:
			return nil, fmt.Errorf("guruhlash maydoni %q manbada yo'q", name)
		case seen[name]:
			return nil, fmt.Errorf("guruhlash maydoni %q takrorlangan", name)
		case f.Type == TypeDecimal:
			return nil, fmt.Errorf("%q bo'yicha guruhlab bo'lmaydi (decimal)", name)
		case hasBucket && (bucket != "day" && bucket != "month" && bucket != "year"):
			return nil, fmt.Errorf("%q: davr %q noma'lum (day | month | year)", name, bucket)
		case hasBucket && f.Type != TypeTimestamp:
			return nil, fmt.Errorf("%q davr bo'yicha guruhlanmaydi — timestamp emas", name)
		}
		seen[name] = true
		c.GroupBy = append(c.GroupBy, name)
		if hasBucket {
			if c.GroupBucket == nil {
				c.GroupBucket = map[string]string{}
			}
			c.GroupBucket[name] = bucket
		}
	}
	hasPeriod := seen["period"]
	for _, n := range totals {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		f, ok := r.fields[n]
		switch {
		case !ok:
			return nil, fmt.Errorf("yig'iladigan maydon %q manbada yo'q", n)
		case !f.Type.IsNumeric():
			return nil, fmt.Errorf("yig'iladigan maydon %q son emas", n)
		case seen[n]:
			return nil, fmt.Errorf("%q ham guruhlash, ham yig'iladigan bo'lmaydi", n)
		case r.SourceKind == "register_turnover" && len(c.GroupBy) > 0 && !hasPeriod &&
			(strings.HasSuffix(n, "_opening") || strings.HasSuffix(n, "_closing")):
			return nil, fmt.Errorf("%q davr bo'yicha yig'ilmaydi — guruhlashga period kiriting", n)
		}
		seen[n] = true
		c.Totals = append(c.Totals, n)
	}
	if len(c.GroupBy) > 0 && len(c.Totals) == 0 {
		return nil, fmt.Errorf("guruhlangan hisobotda kamida bitta yig'iladigan maydon kerak")
	}
	// Hisoblanadigan ko'rsatkich — barcha manbalari yangi variantda bor bo'lsagina qoladi.
	c.Calculated = nil
	have := map[string]bool{}
	for _, t := range c.Totals {
		have[t] = true
	}
	calcNames := map[string]bool{}
	for _, rc := range r.Calculated {
		calcNames[rc.Name] = true
	}
	for _, rc := range r.Calculated {
		ok := true
		for _, d := range rc.deps {
			f, isField := r.fields[d]
			if len(c.GroupBy) > 0 {
				ok = ok && have[d]
			} else {
				ok = ok && (have[d] || (isField && !calcNames[d] && f.Type.IsNumeric()))
			}
		}
		if ok {
			c.Calculated = append(c.Calculated, rc)
			have[rc.Name] = true
		}
	}
	cols := map[string]bool{}
	for _, n := range c.EffectiveColumns() {
		cols[n] = true
	}
	c.Sort = nil
	for _, s := range r.Sort {
		if cols[s.Field] {
			c.Sort = append(c.Sort, s)
		}
	}
	c.Format = nil
	for _, f := range r.Format {
		if cols[f.Field] {
			c.Format = append(c.Format, f)
		}
	}
	if r.Chart != nil {
		ok := cols[r.Chart.Label]
		for _, v := range r.Chart.Values() {
			ok = ok && cols[v]
		}
		if !ok {
			c.Chart = nil
		}
	}
	if c.PivotField != "" && c.checkPivot(c.PivotField, c.PivotValue) != nil {
		c.PivotField, c.PivotValue = "", "" // yangi variantda pivot ma'nosiz
	}
	return &c, nil
}
