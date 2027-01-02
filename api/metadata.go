package api

import (
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"

	"github.com/Debetuz/irmoqdev/version"
)

// GET /api/v1/metadata (2026-09-14) — sxemaning TO'LIQ maydon ta'riflari:
// o'rnatilgan veb-interfeys (ui/) formalar va jadvallarni shu javobdan
// avtomatik quradi. /api/v1/schema (faqat nomlar) o'zgarmadi — mavjud
// mijozlar buzilmaydi. Barcha ro'yxatlar nom bo'yicha tartiblangan
// (deterministik javob). API qamrab olmagan kind: turlari bu yerda ham yo'q.

// fieldJSON — bitta metadata.FieldDef'ning JSON ko'rinishi. RefKind/RefName —
// Link'da hal qilingan havola ("catalog"/"document"/"chart_of_characteristics").
type fieldJSON struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Length    int      `json:"length,omitempty"`
	Precision int      `json:"precision,omitempty"`
	Scale     int      `json:"scale,omitempty"`
	RefKind   string   `json:"ref_kind,omitempty"`
	RefName   string   `json:"ref_name,omitempty"`
	Values    []string `json:"values,omitempty"`
	// Synonyms — ko'rinadigan nom tillar bo'yicha (2026-09-19); yo'q bo'lsa UI identifikatorni ko'rsatadi.
	Synonyms map[string]string `json:"synonyms,omitempty"`
	// ValueSynonyms — enum qiymati -> nom (tillar bo'yicha), faqat type: enum uchun.
	ValueSynonyms map[string]map[string]string `json:"value_synonyms,omitempty"`
	// ChoiceFilter — ref maydon tanlovini cheklash shartlari (faqat interfeys, 2026-10-01).
	ChoiceFilter []choiceJSON `json:"choice_filter,omitempty"`
	// Optional — ixtiyoriy maydon (2026-12-01): UI bo'sh qiymatni qabul qiladi.
	Optional bool `json:"optional,omitempty"`
	// DefaultConstant — yangi formada qiymat shu konstantadan (2026-12-01).
	DefaultConstant string `json:"default_constant,omitempty"`
	// Multiline — ko'p qatorli matn (textarea), 2026-12-01.
	Multiline bool `json:"multiline,omitempty"`
	// AutoSingle — yagona faol element bo'lsa formada avtomatik tanlanadi va yashiriladi (2026-12-06).
	AutoSingle bool `json:"auto_single,omitempty"`
	// DeadlineWarn — muddat maydoni (2026-12-17): muddatgaça şuncha daqiqa qolsa sariq, ötgan bo'lsa qizil.
	DeadlineWarn int `json:"deadline_warn,omitempty"`
	// Format — image | richtext (B69).
	Format string `json:"format,omitempty"`
	// GroupOptional — ierarxik ma'lumotnoma guruhida bo'sh qoldirish mumkin (2026-12-01).
	GroupOptional bool `json:"group_optional,omitempty"`
	// Pattern, PatternMessage — qiymat formati (B61): UI saqlashdan oldin tekshiradi, server baribir tekshiradi.
	Pattern        string            `json:"pattern,omitempty"`
	PatternMessage map[string]string `json:"pattern_message,omitempty"`
	// Default — filtr formasidagi standart qiymat (2026-12-01: hisobotning o'rnatilgan sana parametrlari).
	Default string `json:"default,omitempty"`
	// DefaultNow — standart qiymat "hozir" (&Now): Default metadata olingan paytniki, UI uni hisobot işga tuşganda yangilaydi.
	DefaultNow bool `json:"default_now,omitempty"`
	// Chars — ПВХ maydoni uchun xususiyatlar ta'rifi (ref_kind chart_of_characteristics, 2026-10-02).
	Chars []fieldJSON `json:"chars,omitempty"`
	// Computed - hisobotda qiymati hisob natijasi (aylanma): guruhlaş va jamlaşda bor, otborda yöq.
	Computed bool `json:"computed,omitempty"`
	// PivotValue — pivot ustuni qaysi qiymatga tegishli (2026-12-01, hisobot javobida).
	PivotValue *string `json:"pivot_value,omitempty"`
	// Forma mantig'i (2026-12-07): hisoblanadigan maydon va shartlar (qarang metadata/fieldlogic.go).
	Formula      string     `json:"formula,omitempty"`
	VisibleWhen  []condJSON `json:"visible_when,omitempty"`
	RequiredWhen []condJSON `json:"required_when,omitempty"`
	ReadonlyWhen []condJSON `json:"readonly_when,omitempty"`
	// Locked - foydalanuvçi maydonni köradi, lekin yoza olmaydi (rollari böyiça, api/mask.go): forma uni öçiradi va yubormaydi.
	Locked bool `json:"locked,omitempty"`
}

type condJSON struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values"`
}

func condsJSON(cs []metadata.FieldCondition) []condJSON {
	if len(cs) == 0 {
		return nil
	}
	out := make([]condJSON, len(cs))
	for i, c := range cs {
		out[i] = condJSON{Field: c.Field, Op: c.Op, Values: c.Values}
	}
	return out
}

type choiceJSON struct {
	Field       string  `json:"field"`
	EqualsField string  `json:"equals_field,omitempty"`
	Value       *string `json:"value,omitempty"`
	Required    bool    `json:"required,omitempty"` // B70: bog'lovchi bo'sh - ro'yxat bo'sh
	// InHierarchy (0.43) — hisob tanlovi: faqat shu hisoblar (nomlari) ichidagilar.
	InHierarchy []string `json:"in_hierarchy,omitempty"`
	Except      []string `json:"except,omitempty"` // 0.67: ulardan çiqarib taşlanganlari
}

func choiceFilterJSON(cs []metadata.ChoiceCondition) []choiceJSON {
	if len(cs) == 0 {
		return nil
	}
	out := make([]choiceJSON, len(cs))
	for i, c := range cs {
		out[i] = choiceJSON{Field: c.Field, EqualsField: c.EqualsField, Required: c.Required, InHierarchy: c.InHierarchy, Except: c.Except}
		if c.HasValue {
			v := c.Value
			out[i].Value = &v
		}
	}
	return out
}

// refObjectKey — havola maydoni körsatgan obyekt ("Catalog.PriceTypes", featureState.objects kaliti); havola bölmasa "".
func refObjectKey(f metadata.FieldDef) string {
	if c, ok := f.RefCatalog(); ok {
		return "Catalog." + c.Name
	}
	if d, ok := f.RefDocument(); ok {
		return "Document." + d.Name
	}
	if ca, ok := f.RefChartOfAccounts(); ok {
		return "ChartOfAccounts." + ca.Name
	}
	return ""
}

func fieldsJSON(fields []metadata.FieldDef) []fieldJSON {
	out := make([]fieldJSON, len(fields))
	for i, f := range fields {
		fj := fieldJSON{Name: f.Name, Type: f.Type.String(), Length: f.Length, Precision: f.Precision, Scale: f.Scale, Values: f.Values, Synonyms: f.Synonyms, ValueSynonyms: valueSynJSON(f.ValueSynonyms), ChoiceFilter: choiceFilterJSON(f.ChoiceFilter), Optional: f.Optional, DefaultConstant: f.DefaultConstant, Multiline: f.Multiline, AutoSingle: f.AutoSingle, DeadlineWarn: f.DeadlineWarn, Format: f.Format, GroupOptional: f.GroupOptional, Pattern: f.Pattern, PatternMessage: f.PatternMessage}
		if f.Formula != nil {
			fj.Formula = f.Formula.Source()
		}
		fj.VisibleWhen, fj.RequiredWhen, fj.ReadonlyWhen = condsJSON(f.VisibleWhen), condsJSON(f.RequiredWhen), condsJSON(f.ReadonlyWhen)
		if c, ok := f.RefCatalog(); ok {
			fj.RefKind, fj.RefName = "catalog", c.Name
		} else if d, ok := f.RefDocument(); ok {
			fj.RefKind, fj.RefName = "document", d.Name
		} else if ch, ok := f.RefChartOfCharacteristics(); ok {
			fj.RefKind, fj.RefName = "chart_of_characteristics", ch.Name
			fj.Chars = fieldsJSON(ch.Characteristics)
		} else if ca, ok := f.RefChartOfAccounts(); ok {
			fj.RefKind, fj.RefName = "chart", ca.Name
		}
		out[i] = fj
	}
	return out
}

// synJSON — LocalizedString -> JSON (bo'sh bo'lsa null: UI identifikatorga tushadi).
func synJSON(ls metadata.LocalizedString) any {
	if len(ls) == 0 {
		return nil
	}
	return map[string]string(ls)
}

// valueSynJSON — qiymat/holat sinonimlari -> JSON (bo'sh bo'lsa nil: kalit chiqmaydi).
func valueSynJSON(m map[string]metadata.LocalizedString) map[string]map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]map[string]string, len(m))
	for k, ls := range m {
		out[k] = map[string]string(ls)
	}
	return out
}

// nonNil — JSON'da null o'rniga [] chiqishi uchun (mijoz tekshiruvsiz
// iteratsiya qila olsin).
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// formJSON — metadata.FormDef'ning JSON ko'rinishi (2026-09-18, "Forma
// dizayneri"). `nil` bo'lsa — forma jamlashuvi yo'q, UI flat ro'yxatga
// qaytadi (pay-as-you-go, qarang metadata/form.go).
func formJSON(f *metadata.FormDef) any {
	if f == nil {
		return nil
	}
	groups := make([]map[string]any, len(f.Groups))
	for i, g := range f.Groups {
		groups[i] = map[string]any{"title": g.Title, "fields": nonNil(g.Fields), "columns": g.Columns, "page": g.Page}
	}
	sections := make(map[string]any, len(f.Sections))
	for name, sec := range f.Sections {
		sections[name] = map[string]any{"columns": nonNil(sec.Columns)}
	}
	html := make([]map[string]any, 0, len(f.HTML))
	for _, b := range f.HTML {
		html = append(html, map[string]any{"name": b.Name, "title": b.Title})
	}
	return map[string]any{"groups": groups, "sections": sections, "html": html, "layout": formItemsJSON(f.Layout), "gap": f.Gap}
}

// formItemsJSON — forma daraxti (0.31, metadata/formlayout.go) UI va Konfigurator uçun; Konfigurator xuddi şu
// şaklda qaytarib yuboradi (PUT .../form layout).
func formItemsJSON(items []metadata.FormItem) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		m := map[string]any{"kind": it.Kind, "name": it.Name}
		if it.Title != "" {
			m["title"] = it.Title
		}
		if len(it.Synonyms) > 0 {
			m["synonyms"] = synJSON(it.Synonyms)
		}
		switch it.Kind {
		case "group":
			m["direction"], m["cols"], m["collapsible"], m["collapsed"], m["hide_title"] = it.Direction, it.Columns, it.Collapsible, it.Collapsed, it.HideTitle
		case "field":
			m["width"], m["multiline"], m["readonly"], m["hidden"], m["hint"], m["title_position"] = it.Width, it.Multiline, it.ReadOnly, it.Hidden, it.Hint, it.TitlePosition
			m["view"] = it.View // input | label | radio (2026-12-20)
			m["stretch"] = it.Stretch
		case "section":
			m["columns"] = nonNil(it.SectionColumns)
		case "label":
			m["text"], m["style"] = it.Text, it.Style
		}
		if it.Kind == "group" || it.Kind == "pages" || it.Kind == "page" {
			m["items"] = formItemsJSON(it.Items)
		}
		out = append(out, m)
	}
	return out
}

func (s *Server) handleMetadata(w http.ResponseWriter, r *http.Request) {
	catalogs := make([]map[string]any, 0, len(s.reg().Catalogs))
	for _, n := range slices.Sorted(maps.Keys(s.reg().Catalogs)) {
		c := s.reg().Catalogs[n]
		catalogs = append(catalogs, map[string]any{"name": c.Name, "synonyms": synJSON(c.Synonyms), "fields": fieldsJSON(c.Attributes), "form": formJSON(c.Form), "list_form": listFormJSON(c.ListForm), "command_panel": cmdPanelJSON(c.CommandPanel), "hierarchical": c.Hierarchical, "order_by": orderByJSON(c.OrderBy), "owner": c.Owner, "history": c.History, "list_format": listFormatJSON(c.ListFormat), "search_fields": searchFieldsJSON(c.SearchSet, c.SearchFields), "related": relatedJSON(c.Related), "print_forms": printFormsJSON(c.PrintForms)})
	}

	tasks := make([]map[string]any, 0, len(s.reg().Tasks))
	for _, n := range slices.Sorted(maps.Keys(s.reg().Tasks)) {
		t := s.reg().Tasks[n]
		tasks = append(tasks, map[string]any{"name": t.Name, "synonyms": synJSON(t.Synonyms), "fields": fieldsJSON(t.HeaderFields)})
	}

	documents := make([]map[string]any, 0, len(s.reg().Documents))
	for _, n := range slices.Sorted(maps.Keys(s.reg().Documents)) {
		d := s.reg().Documents[n]
		sections := make([]map[string]any, len(d.TabularOrder))
		for i, sec := range d.TabularOrder {
			sections[i] = map[string]any{"name": sec, "synonyms": synJSON(d.SectionSynonyms[sec]), "fields": fieldsJSON(d.TabularSections[sec])}
		}
		// numbered — hujjatda raqam bormi (2026-09-17). UI shunga qarab
		// ro'yxatda "Raqam" ustunini va sahifa sarlavhasida raqamni ko'rsatadi;
		// raqamning o'zi sarlavha maydonlari ichida EMAS (engine to'ldiradi,
		// foydalanuvchi kiritmaydi), shuning uchun alohida bayroq.
		documents = append(documents, map[string]any{
			"name":                d.Name,
			"synonyms":            synJSON(d.Synonyms),
			"numbered":            d.Numbering != nil,
			"search_fields":       searchFieldsJSON(d.SearchSet, documentSearchPaths(d)), // 2026-12-17: null - standart qidiruv
			"related":             relatedJSON(d.Related),                                // 2026-12-18: formadagi bog'liq röyxat/hisobot tugmalari
			"history":             d.History,
			"order_by":            orderByJSON(d.OrderBy),
			"list_format":         listFormatJSON(d.ListFormat), // şartli rang (2026-12-07)
			"header":              fieldsJSON(d.HeaderFields),
			"sections":            sections,
			"states":              nonNil(d.States),
			"state_synonyms":      valueSynJSON(d.StateSynonyms),
			"state_route":         stateRouteJSON(d.StateRoute),
			"approval":            approvalMetaJSON(d.Approval),
			"pos":                 posMetaJSON(d.Pos),
			"post_external":       postExternalMetaJSON(d.PostExternal),
			"post_registers":      nonNil(d.PostRegisters),
			"post_ledgers":        nonNil(d.PostLedgers),
			"post_info_registers": nonNil(d.PostInfoRegisters),
			"post_calc_registers": nonNil(d.PostCalcRegisters),
			// based_on (2026-09-26) — shu hujjat QAYSI hujjatlar asosida kiritilishi
			// mumkin; UI teskari yo'nalishni (manba sahifasida "asosida kiritish"
			// tugmasi) shu ro'yxatdan quradi.
			"based_on":      basedOnJSON(d),
			"onec_based_on": onecBasedOnJSON(d),
			"form":          formJSON(d.Form),
			"list_form":     listFormJSON(d.ListForm),
			"command_panel": cmdPanelJSON(d.CommandPanel),
			"print_forms":   printFormsJSON(d.PrintForms),
			// on_change (2026-12-01) — formada o'zgarganda serverga so'rov yuboriladigan maydonlar.
			"on_change": slices.Sorted(maps.Keys(d.OnChange)),
			"on_open":   d.OnOpen != "", // forma oçilganda serverga sörov yuboriladi
			// form_commands (2026-12-07) — formadagi buyruq tugmalari.
			"form_commands": formCommandsJSON(d),
			// pick (2026-12-07) — подбор: tabel qismiga ko'plab element tanlash.
			"pick": picksJSON(d),
			// list_totals (B23, 2026-12-01) — ro'yxatdagi summa ustunlari.
			"list_totals": listTotalsJSON(d),
		})
	}

	registers := make([]map[string]any, 0, len(s.reg().Registers))
	for _, n := range slices.Sorted(maps.Keys(s.reg().Registers)) {
		rg := s.reg().Registers[n]
		registers = append(registers, map[string]any{
			"name":       rg.Name,
			"synonyms":   synJSON(rg.Synonyms),
			"kind":       rg.Kind.String(),
			"dimensions": fieldsJSON(rg.Dimensions),
			"resources":  fieldsJSON(rg.Resources),
			"attributes": fieldsJSON(rg.Attributes),
		})
	}

	infoRegisters := make([]map[string]any, 0, len(s.reg().InformationRegisters))
	for _, n := range slices.Sorted(maps.Keys(s.reg().InformationRegisters)) {
		ir := s.reg().InformationRegisters[n]
		infoRegisters = append(infoRegisters, map[string]any{
			"name":       ir.Name,
			"synonyms":   synJSON(ir.Synonyms),
			"periodic":   ir.Periodic,
			"audit":      ir.AuditTrail,
			"recorder":   ir.Recorder,
			"dimensions": fieldsJSON(ir.Dimensions),
			"fields":     fieldsJSON(ir.Fields),
		})
	}

	charts := make([]map[string]any, 0, len(s.reg().ChartsOfAccounts))
	for _, n := range slices.Sorted(maps.Keys(s.reg().ChartsOfAccounts)) {
		c := s.reg().ChartsOfAccounts[n]
		// off_balance_root - ildizga yangi balansdan taşqari hisob qöşsa böladimi (handleChartAccountCreate dagi qoida).
		charts = append(charts, map[string]any{"name": n, "synonyms": synJSON(c.Synonyms), "off_balance": c.HasOffBalance(), "off_balance_root": c.DeclaresOffBalance()})
	}

	ledgers := make([]map[string]any, 0, len(s.reg().AccountingRegisters))
	for _, n := range slices.Sorted(maps.Keys(s.reg().AccountingRegisters)) {
		ar := s.reg().AccountingRegisters[n]
		ledgers = append(ledgers, map[string]any{
			"name":       ar.Name,
			"synonyms":   synJSON(ar.Synonyms),
			"chart":      ar.ChartName,
			"resources":  fieldsJSON(ar.Resources),
			"attributes": fieldsJSON(ar.Attributes),
		})
	}

	// subconto_types (2026-09-18) — UI provodkadagi subkonto qiymatini (UUID)
	// nomga aylantirishi uchun: har tur qaysi spravochnik/hujjatlarga havola
	// bo'la olishi (polimorf — bir nechta bo'lishi mumkin).
	subcontoTypes := make([]map[string]any, 0, len(s.reg().SubcontoTypes))
	for _, n := range slices.Sorted(maps.Keys(s.reg().SubcontoTypes)) {
		st := s.reg().SubcontoTypes[n]
		refs := make([]map[string]string, 0, len(st.AllowedTargets()))
		for _, target := range st.AllowedTargets() {
			switch x := target.(type) {
			case *metadata.CatalogDef:
				refs = append(refs, map[string]string{"kind": "catalog", "name": x.Name})
			case *metadata.DocumentDef:
				refs = append(refs, map[string]string{"kind": "document", "name": x.Name})
			}
		}
		// Ko'rinadigan nom: o'z sinonimi; yo'q bo'lsa va tur bitta ma'lumotnomaga bog'langan bo'lsa - o'sha
		// ma'lumotnomaning sinonimi (Items -> "Товары"), aks holda identifikator.
		syn := st.Synonyms
		if len(syn) == 0 && len(st.AllowedTargets()) == 1 {
			if c, ok := st.AllowedTargets()[0].(*metadata.CatalogDef); ok {
				syn = c.Synonyms
			}
		}
		subcontoTypes = append(subcontoTypes, map[string]any{"name": st.Name, "synonyms": synJSON(syn), "refs": refs})
	}

	// reports (2026-09-18) — UI hisobotlar ro'yxatini shundan quradi.
	reports := make([]map[string]any, 0, len(s.reg().Reports))
	for _, n := range slices.Sorted(maps.Keys(s.reg().Reports)) {
		reports = append(reports, reportMetaJSON(s.reg().Reports[n]))
	}

	// dashboards (2026-09-18) — vidjetlar hisobotlarga havola qiladi.
	journals := make([]map[string]any, 0, len(s.reg().Journals))
	for _, n := range slices.Sorted(maps.Keys(s.reg().Journals)) {
		journals = append(journals, journalJSON(s.reg().Journals[n]))
	}
	dashboards := make([]map[string]any, 0, len(s.reg().Dashboards))
	for _, n := range slices.Sorted(maps.Keys(s.reg().Dashboards)) {
		dashboards = append(dashboards, dashboardJSON(s.reg().Dashboards[n], func(c string) *metadata.ChartDef { return s.reg().Charts[c] }))
	}

	// RBAC (2026-10-01): foydalanuvchiga ruxsat etilmagan obyektlar ro'yxatdan chiqariladi (nil/admin — hammasi).
	p := principalOf(r)
	datasetsMeta := []map[string]any{} // BI-0: o'qiş huquqi bor dataset'lar
	for _, n := range slices.Sorted(maps.Keys(s.reg().Datasets)) {
		if p.can(metadata.PermDatasets, n, metadata.ActionRead) {
			datasetsMeta = append(datasetsMeta, datasetJSON(s.reg().Datasets[n]))
		}
	}
	chartsMeta := []map[string]any{} // BI-2: dataset'ini o'qiş huquqi bor diagrammalar
	for _, n := range slices.Sorted(maps.Keys(s.reg().Charts)) {
		if c := s.reg().Charts[n]; p.can(metadata.PermDatasets, c.Dataset, metadata.ActionRead) {
			chartsMeta = append(chartsMeta, chartJSON(c))
		}
	}
	catalogs = filterByPerm(catalogs, p, metadata.PermCatalogs, metadata.ActionRead)
	documents = filterByPerm(documents, p, metadata.PermDocuments, metadata.ActionRead)
	// can_write (2026-12-06): menyudagi "Создать" bloki faqat yaratish huquqi bor hujjatlarni ko'rsatadi
	// (server baribir tekshiradi - bu faqat interfeys).
	for _, d := range documents {
		d["can_write"] = p.can(metadata.PermDocuments, d["name"].(string), metadata.ActionWrite)
		// Ötkaziş huquqining bölaklari (0.59, postrights.go): interfeys yöq amalning tugmasini körsatmaydi.
		d["can_post"] = p.can(metadata.PermDocuments, d["name"].(string), metadata.ActionPost)
		d["can_unpost"] = p.can(metadata.PermDocuments, d["name"].(string), metadata.ActionUnpost)
		d["can_edit_posted"] = d["can_write"].(bool) && p.can(metadata.PermDocuments, d["name"].(string), metadata.ActionEditPosted)
		d["can_backdate"] = p.can(metadata.PermDocuments, d["name"].(string), metadata.ActionBackdate)
		// can_create (2026-12-17): qölda yaratiş ("Создать", nusxa) - `interactive_create: false` bo'lsa `create` amali kerak.
		if dd, ok := s.reg().Document(d["name"].(string)); ok {
			d["can_create"] = d["can_write"].(bool) && canCreateDocument(p, dd)
			d["interactive_create"] = dd.InteractiveCreate
			d["time_of_day"] = dd.TimeOfDay
			if dd.IncompleteDrafts { // qoralama majburiy maydonlari böş saqlanadi (0.60, metadata/draft.go)
				d["incomplete_drafts"] = true
			}
			if !dd.Postable { // ötkaziş heç narsani özgartirmaydi: tugmalari va "Qoralama" belgisi yöq (0.59, docposting.go)
				d["postable"], d["can_post"] = false, false
			}
		}
	}
	// onec (2026-12-07): "Синхронизировать с 1С" tugmasi - e'lon bor va foydalanuvchi shu ma'lumotnomaga (va
	// u bilan birga sinxronlanadiganlariga) yoza oladi; qator cheklovi bor foydalanuvchiga yo'q.
	for _, c := range catalogs {
		cd, ok := s.reg().Catalog(c["name"].(string))
		if !ok || cd.OneC == nil {
			continue
		}
		c["onec_key"] = cd.OneC.Key
		if p.restricted() {
			continue
		}
		allowed := true
		for _, n := range s.reg().OneCSyncOrder(cd.Name) {
			allowed = allowed && p.can(metadata.PermCatalogs, n, metadata.ActionWrite)
		}
		if allowed {
			c["onec"] = map[string]any{"source": cd.OneC.Source, "object": cd.OneC.Object, "with": s.reg().OneCSyncOrder(cd.Name)}
		}
	}
	registers = filterByPerm(registers, p, metadata.PermRegisters, metadata.ActionRead)
	infoRegisters = filterByPerm(infoRegisters, p, metadata.PermInfoRegisters, metadata.ActionRead)
	charts = filterByPerm(charts, p, metadata.PermCharts, metadata.ActionRead)
	ledgers = filterByPerm(ledgers, p, metadata.PermAccountingRegisters, metadata.ActionRead)
	reports = filterByPerm(reports, p, metadata.PermReports, metadata.ActionRun)
	defs := s.reg().Reports // röyxat tuzilgandan keyin sxema almaşgan bölişi mumkin: yöq hisobot taşlanadi
	reports = slices.DeleteFunc(reports, func(m map[string]any) bool {
		rep := defs[m["name"].(string)]
		return rep == nil || !s.reportOpen(p, rep)
	})
	dashboards = filterByPerm(dashboards, p, metadata.PermDashboards, metadata.ActionRun)
	tasks = filterByPerm(tasks, p, metadata.PermTasks, metadata.ActionRead)
	processors := filterByPerm(s.processorsJSON(), p, metadata.PermProcessors, metadata.ActionRun)
	httpServices := filterByPerm(s.httpServicesJSON(), p, metadata.PermHTTPServices, metadata.ActionRun)
	if p.restricted() { // handleHTTPService rad etadi
		httpServices = httpServices[:0]
	}
	mappings := filterByPerm(s.mappingsJSON(), p, metadata.PermMappings, metadata.ActionRun)
	calcRegisters := filterByPerm(s.calcRegistersJSON(), p, metadata.PermCalcRegisters, metadata.ActionRead)
	// Funksional opsiyalar (2026-12-12, features.go): öçiq opsiya yaşirgan obyekt va maydonlar.
	fst := s.featureState(r.Context())
	if r.URL.Query().Get("all") == "1" && s.configuratorEnabled() && (p == nil || p.Admin) {
		fst.objects, fst.fields = nil, nil // Konfigurator (2026-12-26): dasturçi öçiq opsiya yaşirganlarini ham köradi
	}
	hiddenRefs := map[string]any{ // öçiq opsiya yaşirgan, lekin foydalanuvçi öqiy oladigan obyektlar: havola nomi va tanlovi uçun
		"catalogs":  s.hiddenRefsJSON(p, fst, "Catalog", metadata.PermCatalogs, catalogs, "name", "synonyms", "fields", "hierarchical", "search_fields"),
		"documents": s.hiddenRefsJSON(p, fst, "Document", metadata.PermDocuments, documents, "name", "synonyms", "numbered", "postable"),
		"charts":    s.hiddenRefsJSON(p, fst, "ChartOfAccounts", metadata.PermCharts, charts, "name", "synonyms"),
	}
	catalogs, documents = fst.dropObjects("Catalog", catalogs), fst.dropObjects("Document", documents)
	registers, infoRegisters = fst.dropObjects("Register", registers), fst.dropObjects("InformationRegister", infoRegisters)
	ledgers, charts = fst.dropObjects("AccountingRegister", ledgers), fst.dropObjects("ChartOfAccounts", charts)
	reports, dashboards = fst.dropObjects("Report", reports), fst.dropObjects("Dashboard", dashboards)
	processors, tasks = fst.dropObjects("Processor", processors), fst.dropObjects("Task", tasks)
	fst.hideFields("Catalog", catalogs, "fields")
	fst.hideFields("Document", documents, "header")
	fst.hideFields("Register", registers, "dimensions")
	fst.hideFields("InformationRegister", infoRegisters, "dimensions")
	fst.hideFields("InformationRegister", infoRegisters, "fields")
	for _, m := range reports {
		if hidden := fst.reportHidden(defs[m["name"].(string)]); len(hidden) > 0 {
			m["filters"] = filterFieldJSON(m["filters"].([]fieldJSON), hidden)
			m["numbers"] = filterFieldJSON(m["numbers"].([]fieldJSON), hidden)
		}
	}
	s.maskMetadata(p, metadata.PermCatalogs, catalogs, "fields")
	s.maskMetadata(p, metadata.PermDocuments, documents, "header")
	s.maskMetadata(p, metadata.PermInfoRegisters, infoRegisters, "fields")
	me := map[string]any{"auth_enabled": false, "name": "", "admin": true, "query": true, "roles": []string{}}
	if p != nil {
		roles := p.Roles
		if roles == nil {
			roles = []string{}
		}
		me = map[string]any{"auth_enabled": true, "name": p.Name, "admin": p.Admin, "query": p.canQuery(), "roles": roles}
	}
	// SI yordamchi (B33): chat tugmasi - yoqilgan va foydalanuvchida `ai` ruxsati bo'lsa.
	me["ai"] = p.canSystem(metadata.SystemAI) && s.aiEnabled(r.Context())
	me["phone_calls"] = p.canSystem(metadata.SystemPhoneCalls) // O148: qönğiroqlar jurnali

	constFields := make([]metadata.FieldDef, 0, len(s.reg().Constants))
	for _, c := range s.reg().Constants {
		if !fst.objects[refObjectKey(c.Field)] { // öçiq opsiya yaşirgan obyektga havola konstantasi ham yaşirin
			constFields = append(constFields, c.Field)
		}
	}
	subs := []map[string]any{}
	for _, sub := range s.reg().SubsystemsOrdered() {
		groups := make([]map[string]any, 0, len(sub.Groups))
		for _, g := range sub.Groups {
			items := make([]map[string]any, 0, len(g.Items))
			for _, it := range g.Items {
				items = append(items, map[string]any{"kind": metadata.SubsystemItemKinds[it.Kind], "name": it.Name})
			}
			groups = append(groups, map[string]any{"name": g.Name, "synonyms": synJSON(g.Synonyms), "items": items})
		}
		important := make([]map[string]any, 0, len(sub.Important))
		for _, it := range sub.Important {
			important = append(important, map[string]any{"kind": metadata.SubsystemItemKinds[it.Kind], "name": it.Name})
		}
		subs = append(subs, map[string]any{"name": sub.Name, "synonyms": synJSON(sub.Synonyms), "icon": sub.Icon, "dashboard": sub.Dashboard, "groups": groups, "important": important,
			"hide_create": nonNil(sub.HideCreate)}) // 2026-12-07: "Создать" blokida chiqmaydigan hujjatlar
	}
	var app any
	if a := s.reg().App; a != nil {
		app = map[string]any{"synonyms": synJSON(a.Synonyms), "home_dashboard": a.HomeDashboard}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"subsystems": subs, // 2026-12-01: interfeys bo'limlari (ruxsatsiz elementlarni UI yashiradi)
		"app":        app,
		// ui (2026-12-06): app.yaml `ui:` standartlari; administrator (settings/shared/ui/*) va
		// foydalanuvchi (settings/user/ui/*) tanlovi UI'da ustiga qo'yiladi.
		"ui": map[string]any{"theme": s.reg().UI().Theme, "form_actions": s.reg().UI().FormActions, "themes": metadata.AppThemes, "form_actions_values": metadata.AppFormActions,
			"number_group": s.reg().UI().NumberGroup, "number_decimal": s.reg().UI().NumberDecimal, "number_zeros": s.reg().UI().NumberZeros,
			"number_groups": metadata.AppNumberGroups, "number_decimals": metadata.AppNumberDecimals, "number_zeros_values": metadata.AppNumberZeros,
			"nav_style": s.reg().UI().NavStyle, "nav_styles": metadata.AppNavStyles, // 2026-12-07: sidebar | popover
			"density": s.reg().UI().Density, "densities": metadata.AppDensities, "form_gap": s.reg().UI().FormGap, "form_gaps": metadata.AppFormGaps}, // 2026-12-08: normal | compact
		"about":            s.aboutJSON(r, p),                                     // B44: "Dastur haqida"
		"constants":        fieldsJSON(constFields),                               // 2026-12-01
		"features":         fst.features,                                          // 2026-12-12: "Еще больше возможностей" (opsiyalar va qiymati)
		"feature_hidden":   hiddenRefs,                                            // öçiq opsiya yaşirgan, öqişga ruxsat bor havola nişonlari
		"feature_sections": s.featureSectionsJSON(),                               // opsiya bölimlari sarlavhalari
		"onec_sources":     s.oneCSourcesMeta(r.Context(), s.reg().OneCSources()), // 2026-12-06: 1C ulanishlari (nomlari)
		"outbox_endpoints": outboxEndpointsMeta(s.reg().OutboxEndpoints()),        // 2026-12-07: tashqi tizim manzillari (nomlari)
		"mailboxes":        mailboxesMeta(s.reg().Mailboxes()),                    // 2026-12-18: kiruvchi pochta qutilari (nomlari)
		"http_endpoints":   httpEndpointsMeta(s.reg().HTTPEndpoints()),            // 2026-12-08: nomli tashqi HTTP manzillar
		"telegram_bots":    telegramBotsMeta(s.reg().TelegramBots()),              // 2026-12-08: Telegram botlari (nom va vazifa)
		"phone_lines":      phoneLinesMeta(s.reg().PhoneLines()),                  // O148: telefon liniyalari (nomlari)
		"exchange_plans":   exchangePlansMeta(s.reg()),                            // 2026-12-07: almashuv rejalari (nomlari)
		"me":               me,
		"help":             s.helpKeys(p), // B80: yordam matni bor obyektlar ("documents/Sale")
		"help_index":       s.reg().Help[metadata.HelpIndexKey] != nil,
		"version":          s.reg().Version,
		"platform_version": version.Version, // IRMOQ platformasi (2026-12-01)
		// configurator — sxema papkasi diskda bormi (2026-09-24): UI shunga qarab
		// "so'rovni hisobot sifatida saqlash" kabi yozadigan imkoniyatlarni ko'rsatadi.
		// standalone .exe'da (go:embed, o'qish-uchun FS) — false.
		"configurator":   s.configuratorEnabled(),
		"index_problems": s.indexProblems(p),                          // B66
		"chart_problems": s.chartProblems(p),                          // bazaga yozilmagan balansdan taşqari belgilar
		"backup_errors":  s.backupProblems(p),                         // O144: oxirgi zaxira nusxa xatosi
		"nav_problems":   s.navProblems(p),                            // 2026-12-06: menyuda bir xil nomli elementlar
		"config_layer":   s.configLayerJSON(r.Context(), p),           // B64: bazadagi konfiguratsiya qatlami rejimi (yo'q - null)
		"can_test":       s.SchemaDir != "" && s.RunConfigTest != nil, // 2026-12-26: Konfiguratorda "Testlar"
		"can_pack":       s.SchemaDir != "" && s.PackBase != "",       // B48d: Konfiguratorda "Dastur yig'ish"
		"whats_new":      s.whatsNew(r.Context()),                     // B50d: "Что нового" (oxirgi yangilashdagi relizlar)
		"reports":        reports,
		"dashboards":     dashboards,
		"datasets":       datasetsMeta,
		"bi_charts":      chartsMeta,
		"journals":       fst.dropObjects("Journal", journals), // 2026-12-01 (UI ruxsat etilgan hujjat turlarini qoldiradi)
		"catalogs":       catalogs,
		"tasks":          tasks,
		"processors":     processors,
		"http_services":  httpServices,
		"calc_registers": calcRegisters,
		"chart_mappings": mappings,
		"calc_charts":    s.calcChartsJSON(),
		"documents":      documents,
		"registers":      registers,
		"info_registers": infoRegisters,
		"charts":         charts,
		"ledgers":        ledgers,
		"subconto_types": subcontoTypes,
		"scheduled_jobs": len(s.reg().ScheduledJobs), // B28: soni (ro'yxat - GET /api/v1/jobs, faqat admin)
	})
}

// reportFilterFields — hisobotni ochganda foydalanuvchi teng-filtr bera
// oladigan maydonlar (manba maydonlari, decimal'dan tashqari — tenglik
// bo'yicha filtr decimal'da ma'nosiz).
// reportMeasureFields — yig'ilishi mumkin bo'lgan (son) manba maydonlari (2026-12-01, O8: UI guruhlash sozlamasi).
func reportMeasureFields(rp *metadata.ReportDef) []fieldJSON {
	if rp.Query != "" {
		return []fieldJSON{}
	}
	var fs []metadata.FieldDef
	for _, n := range rp.EffectiveSourceFields() {
		if f, ok := rp.Field(n); ok && f.Type.IsNumeric() {
			fs = append(fs, f)
		}
	}
	return fieldsJSON(fs)
}

// reportMetaJSON - hisobot taʼrifi: UI filtr formasi va natijani şundan çizadi.
func reportMetaJSON(rp *metadata.ReportDef) map[string]any {
	return map[string]any{
		"name": rp.Name, "title": rp.Title, "synonyms": synJSON(rp.Synonyms), "source": rp.Source, "grouped": rp.Grouped(),
		"filters": reportFilterFields(rp), "chart": reportChartJSON(rp), "drill": reportDrillJSON(rp), "query": rp.Query != "",
		"group_by": nonNil(rp.GroupByRaw()), "totals": nonNil(rp.Totals), "measures": reportMeasureFields(rp), "pivot": rp.PivotField,
		"filter_form": reportFilterFormJSON(rp.FilterForm), "numbers": reportNumberFilters(rp),
	}
}

// reportNumberFilters - qiymati böyiça şart qöyiladigan decimal maydonlar (O127). Guruhlanmaydi, şuning uçun "filters" dan alohida.
// RegisterTurnover'da resurslar - hisob natijasi, u yerda şart faqat ölçovga.
func reportNumberFilters(rp *metadata.ReportDef) []fieldJSON {
	var fs []metadata.FieldDef
	if rp.Query == "" && rp.SourceKind != "register_turnover" {
		for _, n := range rp.EffectiveSourceFields() {
			if f, ok := rp.Field(n); ok && f.Type == metadata.TypeDecimal {
				fs = append(fs, f)
			}
		}
	}
	return fieldsJSON(fs)
}

func reportFilterFields(rp *metadata.ReportDef) []fieldJSON {
	if rp.Query != "" {
		// `query:` hisobotda filtr — so'rovning &Parametrlari (hammasi majburiy,
		// decimal ham: tenglik emas, so'rovning o'z sharti).
		out := fieldsJSON(rp.QueryParams())
		for i := range out {
			if out[i].Type == "timestamp" {
				out[i].Default = builtinDateParam(out[i].Name, time.Now())
				out[i].DefaultNow = out[i].Name == "Now"
				out[i].Synonyms = metadata.MergeSynonyms(builtinDateParamSynonyms[out[i].Name], out[i].Synonyms)
			}
		}
		return out
	}
	var fs []metadata.FieldDef
	for _, n := range rp.EffectiveSourceFields() {
		if rp.SourceKind == "register_turnover" && n == "period" {
			continue // davr kaliti — hisob natijasi; filtr o'rniga oraliq (moment)
		}
		if f, ok := rp.Field(n); ok && f.Type != metadata.TypeDecimal {
			fs = append(fs, f)
		}
	}
	out := fieldsJSON(fs)
	if rp.SourceKind == "register_turnover" {
		for i := range out {
			out[i].Computed = !rp.Filterable(out[i].Name)
		}
		// Davr oralig'i: UI timestamp filtrini `moment__from` / `moment__to` ga aylantiradi.
		out = append(out, fieldJSON{Name: turnoverMomentField, Type: "timestamp", Synonyms: map[string]string{
			"en": "Period", "ru": "Период", "uz-Cyrl": "Давр", "uz-Latn": "Davr",
		}})
	}
	return out
}

// reportChartJSON — hisobot diagrammasi (yoki nil).
func reportChartJSON(rp *metadata.ReportDef) any {
	if rp.Chart == nil {
		return nil
	}
	c := rp.Chart
	out := map[string]any{"type": c.Type, "label": c.Label, "value": c.Value}
	if len(c.Series) > 0 { // 0.30: ko'p qatorli diagramma
		ser := make([]map[string]string, len(c.Series))
		for i, s := range c.Series {
			ser[i] = map[string]string{"value": s.Value, "type": s.Type, "axis": s.Axis}
		}
		out["series"] = ser
		out["stacked"] = c.Stacked
	}
	if c.YLabel != "" {
		out["y_label"] = c.YLabel
	}
	return out
}

// reportDrillJSON — ustundan ichkariga kiriş (0.30).
func reportDrillJSON(rp *metadata.ReportDef) any {
	if len(rp.Drill) == 0 {
		return nil
	}
	out := make([]map[string]any, len(rp.Drill))
	for i, d := range rp.Drill {
		out[i] = map[string]any{"column": d.Column, "kind": d.Kind, "name": d.Name, "filter": d.Filter}
	}
	return out
}

// resultDrillJSON - natijada işlaydigan qoidalar: ustuni ham, filtrga beradigan ustunlari ham javobda bor. Boşqaça guruhlangan
// yoki svod jadvalda ustuni yöq qoida nişonni filtrsiz oçardi.
func resultDrillJSON(rp *metadata.ReportDef, cols []string) any {
	c := *rp
	c.Drill = nil
	for _, d := range rp.Drill {
		ok := slices.Contains(cols, d.Column)
		for _, col := range d.Filter {
			ok = ok && slices.Contains(cols, col)
		}
		if ok {
			c.Drill = append(c.Drill, d)
		}
	}
	return reportDrillJSON(&c)
}

// printFormsJSON — hujjat bosma shakllari (2026-09-18, qarang metadata/printform.go).
func printFormsJSON(pfs []metadata.PrintFormDef) []map[string]any {
	out := make([]map[string]any, len(pfs))
	for i, p := range pfs {
		out[i] = map[string]any{
			"name": p.Name, "title": p.Title, "heading": p.Heading,
			"fields": nonNil(p.Fields), "sections": nonNil(p.Sections), "footer": p.Footer,
			"translations": p.Translations, "totals": nonNil(p.Totals), "excel": p.TemplateData != nil, "layout": p.Layout != nil, "html": p.HTML != nil,
		}
	}
	return out
}

// basedOnJSON — hujjatning `based_on:` manbalari (hal qilingan nomlar bilan).
func basedOnJSON(d *metadata.DocumentDef) []string {
	out := make([]string, 0, len(d.BasedOn))
	for _, b := range d.BasedOn {
		if src, ok := b.Source(); ok {
			out = append(out, src.Name)
		}
	}
	return out
}

// orderByJSON — sxemaning standart tartibi (B65): UI shunga qarab "eng yangisi tepada"ni qo'llamaydi.
func orderByJSON(keys []metadata.OrderKey) []map[string]any {
	if len(keys) == 0 {
		return nil
	}
	out := make([]map[string]any, len(keys))
	for i, k := range keys {
		out[i] = map[string]any{"field": k.Field, "desc": k.Desc}
	}
	return out
}

// stateRouteJSON — bosqichlar marshruti (B71) UI uchun; nil - marshrut yo'q.
func stateRouteJSON(r *metadata.StateRoute) any {
	if r == nil {
		return nil
	}
	tr := make([]map[string]any, 0, len(r.Transitions))
	for _, t := range r.Transitions {
		roles := t.Roles
		if roles == nil {
			roles = []string{}
		}
		tr = append(tr, map[string]any{"from": t.From, "to": t.To, "roles": roles})
	}
	return map[string]any{"transitions": tr, "deadline_days": r.DeadlineDays, "enforce": r.Enforce}
}

// navProblems - menyuda bir bo'limda bir xil nom bilan ko'rinadigan elementlar (faqat administratorga).
func (s *Server) navProblems(p *principal) []string {
	if p != nil && !p.Admin {
		return nil
	}
	return s.reg().SubsystemNameClashes()
}

func formCommandsJSON(d *metadata.DocumentDef) []map[string]any {
	out := make([]map[string]any, 0, len(d.FormCommands))
	for _, c := range d.FormCommands {
		m := map[string]any{"name": c.Name, "synonyms": c.Synonyms}
		if c.Every > 0 {
			m["every"] = c.Every.Milliseconds()
		}
		if c.NoButton {
			m["button"] = false
		}
		out = append(out, m)
	}
	return out
}

func picksJSON(d *metadata.DocumentDef) []map[string]any {
	out := make([]map[string]any, 0, len(d.Picks))
	for _, p := range d.Picks {
		m := map[string]any{"section": p.Section, "item": p.Item, "quantity": p.Quantity, "catalog": p.Catalog}
		if p.Price != "" {
			m["price"] = p.Price
		}
		if p.PriceFrom != "" {
			m["price_from"] = p.PriceFrom
		}
		if p.BalanceRegister != "" {
			m["balance"] = map[string]any{"register": p.BalanceRegister, "dimension": p.BalanceDim, "resource": p.BalanceResource}
		}
		out = append(out, m)
	}
	return out
}

func listFormatJSON(rules []metadata.ListFormatRule) []map[string]any {
	out := make([]map[string]any, 0, len(rules))
	for _, r := range rules {
		out = append(out, map[string]any{"section": r.Section, "field": r.Field, "style": r.Style, "when": condsJSON(r.When)})
	}
	return out
}

// dashboardJSON — dashbord UI uçun (/metadata va bazadagi dashbord, BI-3); chartOf - vidjet diagrammasi.
func dashboardJSON(d *metadata.DashboardDef, chartOf func(string) *metadata.ChartDef) map[string]any {
	ws := make([]map[string]any, len(d.Widgets))
	for i, w := range d.Widgets {
		ws[i] = map[string]any{"report": w.Report, "title": w.Title, "view": w.View, "value": w.Value}
		if w.View == "kpi" || w.View == "trend" { // 0.30 (dashboard_kpi.go)
			ws[i]["compare"] = w.Compare
			ws[i]["good"] = w.Good
			if w.Trend != nil {
				ws[i]["trend"] = map[string]any{"periods": w.Trend.Periods, "by": w.Trend.By, "type": w.Trend.Type}
			}
		}
		if w.Drill != "" {
			ws[i]["drill"] = map[string]any{"kind": w.DrillKind, "name": w.DrillName}
		}
		if w.Dataset != "" { // BI-0
			ws[i]["dataset"], ws[i]["dimensions"], ws[i]["measures"], ws[i]["chart_type"] = w.Dataset, w.Dimensions, w.Measures, w.ChartType
		}
		if c := chartOf(w.Chart); w.Chart != "" && c != nil { // BI-2: diagramma spetsifikatsiyasi (çizuvçi turi)
			ws[i]["chart"] = chartJSON(c)
		}
		if w.Layout != nil { // BI-3: to'rdagi joyi
			ws[i]["layout"] = w.Layout
		}
		if len(w.Actions) > 0 {
			acts := make([]map[string]any, len(w.Actions))
			for j, a := range w.Actions {
				acts[j] = map[string]any{"kind": a.Kind, "name": a.Name, "synonyms": synJSON(a.Synonyms)}
			}
			ws[i]["actions"] = acts
		}
	}
	dm := map[string]any{"name": d.Name, "title": d.Title, "synonyms": synJSON(d.Synonyms), "widgets": ws, "refresh": d.Refresh}
	dm["folder"] = d.Folder
	fl := make([]map[string]any, len(d.Filters))
	for i, f := range d.Filters {
		fl[i] = map[string]any{"field": f.Field, "synonyms": synJSON(f.Synonyms)}
	}
	dm["filters"] = fl
	if d.Period != nil {
		dm["period"] = map[string]any{"default": d.Period.Default}
	}
	return dm
}

// journalJSON — jurnal UI uçun (/metadata va Konfigurator jonli körinişi, 0.31).
func journalJSON(j *metadata.JournalDef) map[string]any {
	// 2026-12-06 ("Банковские выписки" kabi): cols (hujjat turiga qarab ustun - from), filters, period, summary.
	cols := make([]map[string]any, 0, len(j.Cols))
	for _, c := range j.Cols {
		col := map[string]any{"name": c.Name, "synonyms": synJSON(c.Synonyms)}
		if c.From != nil {
			col["from"] = c.From
		}
		cols = append(cols, col)
	}
	jm := map[string]any{"name": j.Name, "synonyms": synJSON(j.Synonyms), "documents": nonNil(j.Documents), "columns": nonNil(j.Columns),
		"cols": cols, "filters": nonNil(j.Filters), "where": journalWhereJSON(j.Where), "period": j.Period,
		"date_only": j.DateOnly, "commands": nonNil(j.Commands), "command_panel": cmdPanelJSON(j.CommandPanel)} // 2026-12-08
	if sm := j.Summary; sm != nil {
		jm["summary"] = map[string]any{"register": sm.Register, "resource": sm.Resource, "dimensions": sm.Dimensions}
	}
	return jm
}

// journalWhereJSON — jurnal qat'iy sharti (2026-12-20); yo'q bo'lsa bo'sh obyekt.
func journalWhereJSON(w map[string]map[string]string) map[string]map[string]string {
	if w == nil {
		return map[string]map[string]string{}
	}
	return w
}

// listFormJSON — röyxat formasi (0.31): ustunlar tartibi va yaşirinlari; nil - yo'q.
func listFormJSON(f *metadata.ListFormDef) any {
	if f == nil {
		return nil
	}
	return map[string]any{"columns": nonNil(f.Columns), "hidden": nonNil(f.Hidden)}
}

// cmdPanelJSON — forma buyruqlar paneli (0.31); nil - yo'q.
func cmdPanelJSON(c *metadata.CommandPanelDef) any {
	if c == nil {
		return nil
	}
	titles := map[string]any{}
	for k, v := range c.Titles {
		titles[k] = synJSON(v)
	}
	return map[string]any{"order": nonNil(c.Order), "hidden": nonNil(c.Hidden), "more": nonNil(c.More), "titles": titles}
}

// reportFilterFormJSON — hisobot "Отбор" formasi (0.35); nil - standart joylaşuv.
func reportFilterFormJSON(f *metadata.ReportFilterForm) any {
	if f == nil {
		return nil
	}
	return map[string]any{"columns": f.Columns, "order": nonNil(f.Order), "hidden": nonNil(f.Hidden)}
}

// posMetaJSON - kassir ekrani (K2) sozlamasi; nil - yo'q.
func posMetaJSON(p *metadata.PosDef) any {
	if p == nil {
		return nil
	}
	out := map[string]any{"section": p.Section, "item": p.Item, "quantity": p.Quantity, "price": p.Price,
		"amount": p.Amount, "total": p.Total, "payments": p.Payments, "head": p.Head, "print": p.Print}
	if p.Head == nil {
		out["head"] = []string{}
	}
	if p.Barcode != nil {
		out["barcode"] = map[string]string{"register": p.Barcode.Register, "code": p.Barcode.Code, "item": p.Barcode.Item}
	}
	return out
}

// postExternalMetaJSON - post_external (K1): UI transport va natija maydonlarini biladi; skriptlar berilmaydi.
func postExternalMetaJSON(p *metadata.PostExternalDef) any {
	if p == nil {
		return nil
	}
	return map[string]any{"transport": p.Transport, "result_fields": p.ResultFields, "lock": p.Lock, "timeout_ms": p.Timeout.Milliseconds()}
}

// relatedJSON - formadagi bog'liq röyxat/hisobot tugmalari (2026-12-18, metadata/related.go). Nişon obyektni öqiş
// huquqi bo'lmasa tugmani UI özi yaşiradi (objVisible); havola baribir server ruxsati bilan oçiladi.
func relatedJSON(list []metadata.RelatedDef) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, r := range list {
		out = append(out, map[string]any{"name": r.Name, "synonyms": synJSON(r.Synonyms), "kind": r.Kind, "object": r.Object, "filter": r.Filter})
	}
	return out
}
