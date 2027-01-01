package api

import (
	"bytes"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Hisobot konstruktori (2026-09-18, "so'rov konstruktori" tengdoshi,
// Konfigurator kengaytmasi). Forma dizayneridan farqli, hisobot MUSTAQIL fayl
// (reports/<nom>.yaml), shuning uchun konstruktor faylni to'liq yozadi
// (qo'lda yozilgan izohlar yo'qoladi — qabul qilingan cheklov). Front
// STRUKTURALANGAN JSON yuboradi; server YAML'ni tuzadi, butun sxemani
// metadata.LoadDir bilan tekshiradi va xatoda ESKI holatga qaytaradi.

type reportPayload struct {
	Title string `json:"title" yaml:"title,omitempty"`
	// Synonyms - hisobotning tilma-til nomi (konstruktorda tahrirlanadi, O121).
	Synonyms map[string]string `json:"synonyms,omitempty" yaml:"synonyms,omitempty"`
	Source   string            `json:"source" yaml:"source,omitempty"`
	// Query — `query:` manbasi (2026-09-23): so'rov tili matni. Berilsa Source bo'sh
	// bo'ladi va ustun/guruhlash/jami/tartib matnning o'zida yoziladi (metadata rad etadi).
	Query    string              `json:"query,omitempty" yaml:"query,omitempty"`
	Period   string              `json:"period,omitempty" yaml:"period,omitempty"`
	Balances bool                `json:"balances,omitempty" yaml:"balances,omitempty"`
	FillGaps bool                `json:"fill_gaps,omitempty" yaml:"fill_gaps,omitempty"`
	Columns  []string            `json:"columns,omitempty" yaml:"columns,omitempty"`
	GroupBy  []string            `json:"group_by,omitempty" yaml:"group_by,omitempty"`
	Totals   []string            `json:"totals,omitempty" yaml:"totals,omitempty"`
	Sort     []reportSortPayload `json:"sort,omitempty" yaml:"sort,omitempty"`
	// ColumnSynonyms va ParamSynonyms - ustun va sörov parametri nomlari tillar böyiça (O121). ParamSynonyms yuborilmasa
	// fayldagisi qoladi, böş bölsa olib taşlanadi.
	ColumnSynonyms map[string]map[string]string `json:"column_synonyms,omitempty" yaml:"column_synonyms,omitempty"`
	ParamSynonyms  map[string]map[string]string `json:"param_synonyms,omitempty" yaml:"param_synonyms,omitempty"`
	Format         []reportFmtPayload           `json:"format,omitempty" yaml:"format,omitempty"`
	Chart          *reportChartPayload          `json:"chart,omitempty" yaml:"chart,omitempty"`
	Drill          []reportDrillPayload         `json:"drill,omitempty" yaml:"drill,omitempty"`
	// Calculated - hisoblanadigan ko'rsatkichlar (2026-12-01).
	Calculated []reportCalcPayload `json:"calculated,omitempty" yaml:"calculated,omitempty"`
	Pivot      *reportPivotPayload `json:"pivot,omitempty" yaml:"pivot,omitempty"`
	// FilterForm — "Отбор" formasi (0.35): ustunlar, filtrlar tartibi va yaşirinlari.
	FilterForm *reportFilterFormPayload `json:"filter_form,omitempty" yaml:"filter_form,omitempty"`
	Rev        partRevs                 `json:"rev,omitempty" yaml:"-"` // tahrir boşlangan holat (configurator_rev.go)
}

type reportFilterFormPayload struct {
	Columns int      `json:"columns,omitempty" yaml:"columns,omitempty"`
	Order   []string `json:"order,omitempty" yaml:"order,omitempty,flow"`
	Hidden  []string `json:"hidden,omitempty" yaml:"hidden,omitempty,flow"`
}

type reportPivotPayload struct {
	Field string `json:"field" yaml:"field"`
	Value string `json:"value" yaml:"value"`
}

type reportCalcPayload struct {
	Name     string            `json:"name" yaml:"name"`
	Synonyms map[string]string `json:"synonyms,omitempty" yaml:"synonyms,omitempty"`
	Expr     string            `json:"expr" yaml:"expr"`
	Scale    *int32            `json:"scale,omitempty" yaml:"scale,omitempty"`
}

type reportSortPayload struct {
	Field string `json:"field" yaml:"field"`
	Desc  bool   `json:"desc,omitempty" yaml:"desc,omitempty"`
}

type reportFmtPayload struct {
	Field string `json:"field" yaml:"field"`
	Op    string `json:"op" yaml:"op"`
	Value string `json:"value" yaml:"value"`
	Style string `json:"style" yaml:"style"`
}

type reportChartPayload struct {
	Type    string                `json:"type" yaml:"type,omitempty"`
	Label   string                `json:"label" yaml:"label"`
	Value   string                `json:"value" yaml:"value,omitempty"`
	Series  []reportSeriesPayload `json:"series,omitempty" yaml:"series,omitempty"` // 0.30
	Stacked bool                  `json:"stacked,omitempty" yaml:"stacked,omitempty"`
	YLabel  string                `json:"y_label,omitempty" yaml:"y_label,omitempty"`
}

type reportSeriesPayload struct {
	Value string `json:"value" yaml:"value"`
	Type  string `json:"type,omitempty" yaml:"type,omitempty"`
	Axis  string `json:"axis,omitempty" yaml:"axis,omitempty"`
}

// reportDrillPayload — 0.30: konstruktor faylni qayta yozganda drill yo'qolmasin.
type reportDrillPayload struct {
	Column string            `json:"column" yaml:"column"`
	Open   string            `json:"open" yaml:"open"`
	Filter map[string]string `json:"filter,omitempty" yaml:"filter,omitempty"`
}

// reportFile — fayldagi tartib: kind, name, keyin payload maydonlari.
type reportFile struct {
	Kind          string `yaml:"kind"`
	Name          string `yaml:"name"`
	reportPayload `yaml:",inline"`
}

// reportRev - hisobot faylining belgisi: dizayner uni töliq qayta yozadi. Fayl yöq - "".
func reportRev(sf schemaFiles, name string) (partRevs, error) {
	rel, err := findFile(sf, "reports", name)
	if err != nil {
		return partRevs{"report": ""}, nil
	}
	raw, err := sf.Read(rel)
	if err != nil {
		return nil, err
	}
	var v any
	if err := yaml.Unmarshal(raw, &v); err != nil {
		return partRevs{"report": partRev(string(raw))}, nil
	}
	return partRevs{"report": partRev(v)}, nil
}

// reportTarget - hisobot fayli; fayl yöq bölsa rel böş. Fayl nomi harf kattaligini farqlamay topiladi: faqat harfi boşqa yoki
// fayl nomi mos, özi boşqa hisobot ustidan yozilmaydi.
func reportTarget(sf schemaFiles, name string) (rel string, old []byte, err error) {
	if rel, err = findFile(sf, "reports", name); err != nil {
		return "", nil, nil
	}
	if old, err = sf.Read(rel); err != nil {
		return "", nil, err
	}
	var head struct {
		Name string `yaml:"name"`
	}
	if yaml.Unmarshal(old, &head) == nil && head.Name != "" && head.Name != name {
		return "", nil, fmt.Errorf("%q nomi band: %s faylida %q hisoboti bor, boşqa nom tanlang", name, rel, head.Name)
	}
	return rel, old, nil
}

// mergeReport - hisobotning yangi matni. Bor faylda faqat özgargan kalitlar almaşadi: izohlar, tartib va konstruktor bilmaydigan
// kalitlar qoladi; nomlar va ustunlar içida ham (mergeNames).
// params - yangi sörov parametrlari (nil - nomaʼlum): sörovda qolmagan parametrning sinonimi olib taşlanadi, aks holda fayl
// yuklanmaydi, konstruktorda esa uni tuzatadigan joy yöq.
func mergeReport(old []byte, next reportFile, params map[string]bool) ([]byte, error) {
	var fresh yaml.Node
	if err := fresh.Encode(next); err != nil {
		return nil, err
	}
	flowNames(&fresh)
	doc, isNew := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{&fresh}}, len(bytes.TrimSpace(old)) == 0
	if !isNew {
		var err error
		if doc, err = parseYAMLMap(old); err != nil { // buzuq fayl ustidan yozilmaydi: undagi matn izsiz yöqolardi
			return nil, err
		}
	}
	var whole map[string]any
	if err := doc.Decode(&whole); err != nil {
		return nil, err
	}
	keys := reportKeys
	if next.Query == "" || next.ParamSynonyms != nil {
		keys = append(slices.Clone(keys), "param_synonyms") // sörov parametrlari faqat sörovli hisobotda
	}
	top := doc.Content[0]
	if isNew {
		keys = nil // yangi faylda hammasi yangi; pastdagi tozalaş unga ham tegişli
	}
	for _, k := range keys {
		v := yamlValue(&fresh, k)
		var nv any
		if v != nil {
			_ = v.Decode(&nv)
		}
		if partRev(canonKey(k, nv)) != partRev(canonKey(k, whole[k])) {
			if v != nil && slices.Contains(nameKeys, k) {
				was := yamlValue(top, k)
				if k == "chart" {
					omitSeriesDefaults(was, v)
				}
				v = mergeNames(was, v)
			}
			setYAMLKey(top, k, v)
		}
	}
	if syn := yamlValue(top, "param_synonyms"); syn != nil && syn.Kind == yaml.MappingNode && params != nil {
		for i, own := 0, yamlOwn(syn); i+1 < len(own.Content); i += 2 {
			if k := yamlKey(own.Content[i]); !params[k] {
				setYAMLKey(yamlPin(top, "param_synonyms"), k, nil)
			}
		}
		if len(yamlValue(top, "param_synonyms").Content) == 0 {
			setYAMLKey(top, "param_synonyms", nil)
		}
	}
	return yamlText(doc)
}

// nameKeys - içma-iç birlaştiriladigan kalitlar.
var nameKeys = []string{"synonyms", "column_synonyms", "param_synonyms", "calculated", "columns", "drill", "chart"}

// canonKey - yozilişi boşqa, maʼnosi bir qiymatlar: diagrammaning standart turi va öqi, bitta drill qoidasi xarita bölib.
// Forma ularni özgarmagan kalit deb bilişi uçun; asl matn joyida qoladi.
func canonKey(k string, v any) any {
	switch m, _ := v.(map[string]any); {
	case k == "drill" && m != nil:
		return []any{m}
	case k == "chart" && m != nil:
		series, _ := m["series"].([]any)
		if len(series) == 0 {
			return m
		}
		out := maps.Clone(m)
		if out["type"] == nil {
			out["type"] = "bar"
		}
		list := make([]any, len(series))
		for i, x := range series {
			s, ok := x.(map[string]any)
			if !ok {
				return m
			}
			s = maps.Clone(s)
			if s["type"] == nil {
				s["type"] = out["type"]
			}
			if s["axis"] == nil {
				s["axis"] = "left"
			}
			list[i] = s
		}
		out["series"] = list
		return out
	}
	return v
}

// flowNames - yangi {til: nom} xaritalari qölda yozilgandek bir qatorda.
func flowNames(doc *yaml.Node) {
	flow := func(n *yaml.Node) {
		if n != nil && n.Kind == yaml.MappingNode {
			n.Style = yaml.FlowStyle
		}
	}
	flow(yamlValue(doc, "synonyms"))
	for _, k := range []string{"column_synonyms", "param_synonyms"} {
		if m := yamlValue(doc, k); m != nil && m.Kind == yaml.MappingNode {
			for i := 1; i < len(m.Content); i += 2 {
				flow(m.Content[i])
			}
		}
	}
	if list := yamlValue(doc, "calculated"); list != nil {
		for _, item := range list.Content {
			flow(yamlValue(item, "synonyms"))
		}
	}
	if list := yamlValue(doc, "drill"); list != nil && list.Kind == yaml.SequenceNode {
		for _, item := range list.Content {
			flow(yamlValue(item, "filter"))
		}
	}
	if chart := yamlValue(doc, "chart"); chart != nil {
		if series := yamlValue(chart, "series"); series != nil {
			for _, item := range series.Content {
				flow(item)
			}
		}
	}
}

// omitSeriesDefaults - faylda yozilmagan standart tur va öq (forma ularni töldirib yuboradi) qöşib qöyilmaydi.
func omitSeriesDefaults(old, next *yaml.Node) {
	if old == nil || old.Kind != yaml.MappingNode {
		return
	}
	was, now := yamlValue(old, "series"), yamlValue(next, "series")
	if was == nil || now == nil {
		return
	}
	kind := "bar"
	if v := yamlValue(next, "type"); v != nil {
		kind = v.Value
	}
	text := func(n *yaml.Node, k string) string {
		if v := yamlValue(n, k); v != nil {
			return v.Value
		}
		return ""
	}
	for _, item := range now.Content {
		i := slices.IndexFunc(was.Content, func(x *yaml.Node) bool {
			if x.Kind == yaml.AliasNode {
				x = x.Alias
			}
			return x.Kind == yaml.MappingNode && text(x, "value") == text(item, "value")
		})
		if i < 0 {
			continue
		}
		prev := was.Content[i]
		if prev.Kind == yaml.AliasNode {
			prev = prev.Alias
		}
		for k, def := range map[string]string{"type": kind, "axis": "left"} {
			if yamlValue(prev, k) == nil && text(item, k) == def {
				setYAMLKey(item, k, nil)
			}
		}
	}
}

// mergeNames - yangi qiymat eski tugun ustiga qöyiladi: özgarmagan qismi, izohlar va yozilişi ({..}, qöştirnoq) qoladi.
// Xarita kalit böyiça, röyxat elementi name, column (drill), value (diagramma qatori) yoki özi böyiça topiladi.
func mergeNames(old, next *yaml.Node) *yaml.Node {
	if old == nil {
		return next
	}
	var a, b any
	if old.Decode(&a) == nil && next.Decode(&b) == nil && partRev(a) == partRev(b) {
		return old
	}
	switch {
	case old.Kind == yaml.MappingNode && next.Kind == yaml.SequenceNode && len(next.Content) == 1: // drill: bitta qoida xarita bölib
		return mergeNames(old, next.Content[0])
	case old.Kind == yaml.MappingNode && next.Kind == yaml.SequenceNode: // ikkinçi qoida qöşildi: eskisi röyxatga ötadi
		return mergeNames(&yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{old}}, next)
	case old.Kind == yaml.MappingNode && next.Kind == yaml.MappingNode:
		out := yamlOwn(old)
		var content []*yaml.Node
		had := map[string]bool{}
		for i := 0; i+1 < len(out.Content); i += 2 {
			k := yamlKey(out.Content[i])
			if v := yamlValue(next, k); v != nil {
				content, had[k] = append(content, out.Content[i], mergeNames(out.Content[i+1], v)), true
			}
		}
		for i := 0; i+1 < len(next.Content); i += 2 {
			if !had[yamlKey(next.Content[i])] {
				content = append(content, next.Content[i], next.Content[i+1])
			}
		}
		out.Content = content
		return out
	case old.Kind == yaml.SequenceNode && next.Kind == yaml.SequenceNode:
		id := func(n *yaml.Node) string {
			if n.Kind == yaml.AliasNode {
				n = n.Alias
			}
			if n.Kind == yaml.MappingNode {
				for _, k := range []string{"name", "column", "value"} {
					if v := yamlValue(n, k); v != nil {
						return v.Value
					}
				}
			}
			return n.Value
		}
		out := yamlOwn(old)
		items := out.Content
		out.Content = nil
		used := make([]bool, len(items))
		for _, n := range next.Content {
			i := 0
			for i < len(items) && (used[i] || id(items[i]) != id(n)) {
				i++
			}
			if i < len(items) {
				used[i], n = true, mergeNames(items[i], n)
			}
			out.Content = append(out.Content, n)
		}
		return out
	case old.Kind == yaml.ScalarNode && next.Kind == yaml.ScalarNode:
		c := *next
		c.HeadComment, c.LineComment, c.FootComment = old.HeadComment, old.LineComment, old.FootComment
		if c.ShortTag() == old.ShortTag() {
			c.Style = old.Style
		}
		return &c
	}
	return next
}

// reportParams - sörov parametrlari; param_synonyms na faylda, na yangisida bölmasa yoki sörov hali xato bölsa - nil (xatoni
// yoziş aytadi).
func reportParams(sf schemaFiles, old []byte, next reportPayload) map[string]bool {
	src := next.Query
	if src == "" || (len(next.ParamSynonyms) == 0 && !bytes.Contains(old, []byte("param_synonyms"))) {
		return nil
	}
	reg, err := sf.Load()
	if err != nil {
		return nil
	}
	sch, err := metadata.ReportQueryFields(src, reg)
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, p := range sch.Params {
		out[p.Name] = true
	}
	return out
}

// reportKeys - konstruktor yozadigan kalitlar (reportFile).
var reportKeys = []string{"kind", "name", "title", "synonyms", "source", "query", "period", "balances", "fill_gaps", "columns", "group_by", "totals", "sort",
	"column_synonyms", "format", "chart", "drill", "calculated", "pivot", "filter_form"}

// GET /api/v1/configurator/reports/{name} — diskdagi joriy hisobot (yo'q
// bo'lsa null: yangi hisobot) va konstruktor uchun barcha manbalar/maydonlar
// (butun sxema qayta yuklanadi — ishlayotgan reyestr eskirgan bo'lishi mumkin).
func (s *Server) handleConfiguratorReportGet(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	if _, _, err := reportTarget(sf, r.PathValue("name")); err != nil {
		writeError(w, err)
		return
	}
	rev, err := reportRev(sf, r.PathValue("name")) // sxemadan OLDIN: orada saqlansa belgi eskisi bölib qoladi
	if err != nil {
		writeError(w, err)
		return
	}
	reg, err := sf.Load()
	if err != nil {
		writeError(w, fmt.Errorf("sxema yuklanmadi: %w", err))
		return
	}
	var current any
	if rp, ok := reg.Reports[r.PathValue("name")]; ok {
		p := reportPayload{Title: rp.Title, Synonyms: rp.Synonyms, ColumnSynonyms: localizedMapJSON(rp.ColumnSynonyms), ParamSynonyms: localizedMapJSON(rp.ParamSynonyms), Source: rp.Source, Query: rp.Query, Period: rp.Period, Balances: rp.Balances, FillGaps: rp.FillGaps, Columns: rp.Columns, GroupBy: rp.GroupByRaw(), Totals: rp.Totals}
		for _, sr := range rp.Sort {
			p.Sort = append(p.Sort, reportSortPayload{Field: sr.Field, Desc: sr.Desc})
		}
		for _, f := range rp.Format {
			p.Format = append(p.Format, reportFmtPayload{Field: f.Field, Op: f.Op, Value: f.Value, Style: f.Style})
		}
		if rp.Chart != nil {
			p.Chart = &reportChartPayload{Type: rp.Chart.Type, Label: rp.Chart.Label, Value: rp.Chart.Value, Stacked: rp.Chart.Stacked, YLabel: rp.Chart.YLabel}
			for _, sr := range rp.Chart.Series {
				p.Chart.Series = append(p.Chart.Series, reportSeriesPayload{Value: sr.Value, Type: sr.Type, Axis: sr.Axis})
			}
		}
		for _, d := range rp.Drill {
			p.Drill = append(p.Drill, reportDrillPayload{Column: d.Column, Open: d.Open, Filter: d.Filter})
		}
		if ff := rp.FilterForm; ff != nil {
			p.FilterForm = &reportFilterFormPayload{Columns: ff.Columns, Order: ff.Order, Hidden: ff.Hidden}
		}
		if rp.PivotField != "" {
			p.Pivot = &reportPivotPayload{Field: rp.PivotField, Value: rp.PivotValue}
		}
		for _, c := range rp.Calculated {
			sc := c.Scale
			p.Calculated = append(p.Calculated, reportCalcPayload{Name: c.Name, Synonyms: c.Synonyms, Expr: c.Expr, Scale: &sc})
		}
		current = p
	}
	writeJSON(w, http.StatusOK, map[string]any{"rev": rev, "report": current, "sources": reportSources(reg), "targets": drillTargets(reg)})
}

// drillTargets - bosganda oçiladigan jurnal va hisobotlar hamda ularning filtrlari (O123). Manbali hisobot filtrlaridan
// timestamp va davr oralig'i berilmaydi: bitta qiymat «dan/gaça» juftligiga tuşmaydi. Hisob natijasi (aylanma) va xususiyatlar
// böyiça ham tanlab bölmaydi.
func drillTargets(reg *metadata.SchemaRegistry) []map[string]any {
	out := []map[string]any{}
	for _, n := range slices.Sorted(maps.Keys(reg.Journals)) {
		j := reg.Journals[n]
		fields, seen := []fieldJSON{}, map[string]bool{}
		for _, name := range slices.Concat(j.Filters, j.Columns) {
			if seen[name] {
				continue
			}
			seen[name] = true
			f := fieldJSON{Name: name}
			for _, d := range j.Documents {
				if doc := reg.Documents[d]; doc != nil {
					if i := slices.IndexFunc(doc.HeaderFields, func(x metadata.FieldDef) bool { return x.Name == name }); i >= 0 {
						f = fieldsJSON(doc.HeaderFields[i : i+1])[0]
						break
					}
				}
			}
			fields = append(fields, f)
		}
		out = append(out, map[string]any{"open": "Journal." + n, "synonyms": synJSON(j.Synonyms), "fields": fields})
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Reports)) {
		rp := reg.Reports[n]
		fields := []fieldJSON{}
		for _, f := range reportFilterFields(rp) {
			if rp.Query != "" || (f.Type != "timestamp" && !f.Computed && f.RefKind != "chart_of_characteristics") {
				fields = append(fields, f)
			}
		}
		out = append(out, map[string]any{"open": "Report." + n, "title": rp.Title, "synonyms": synJSON(rp.Synonyms), "fields": fields})
	}
	return out
}

// reportSources — hisobot manbalari: "Tur.Nom" va maydonlari (metadata.
// ReportDef.linkReport'dagi qoida bilan bir xil: registr/periodik ma'lumot
// registrida implicit period).
func reportSources(reg *metadata.SchemaRegistry) []map[string]any {
	var out []map[string]any
	add := func(ref, kind string, fields []metadata.FieldDef, period bool) {
		fj := fieldsJSON(fields)
		if period {
			fj = append(fj, fieldsJSON([]metadata.FieldDef{metadata.ReportPeriodField()})...)
		}
		if kind == "register" {
			fj = append(fj, fieldsJSON([]metadata.FieldDef{metadata.ReportMovementField()})...)
		}
		out = append(out, map[string]any{"ref": ref, "kind": kind, "fields": fj})
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Registers)) {
		r := reg.Registers[n]
		add("Register."+n, "register", append(append(append([]metadata.FieldDef{}, r.Dimensions...), r.Resources...), r.Attributes...), true)
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Registers)) {
		if r := reg.Registers[n]; r.Kind == metadata.KindBalance {
			add("RegisterTurnover."+n, "register_turnover", metadata.TurnoverReportFields(r, true), false)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Catalogs)) {
		add("Catalog."+n, "catalog", reg.Catalogs[n].Attributes, false)
	}
	for _, n := range slices.Sorted(maps.Keys(reg.Documents)) {
		add("Document."+n, "document", reg.Documents[n].HeaderFields, false)
	}
	for _, n := range slices.Sorted(maps.Keys(reg.AccountingRegisters)) {
		ar := reg.AccountingRegisters[n]
		accs := []metadata.FieldDef{}
		fj := []fieldJSON{
			{Name: "debit_account", Type: "ref", RefKind: "chart", RefName: ar.ChartName},
			{Name: "credit_account", Type: "ref", RefKind: "chart", RefName: ar.ChartName},
		}
		fj = append(fj, fieldsJSON(append(append(accs, ar.Resources...), ar.Attributes...))...)
		fj = append(fj, fieldsJSON([]metadata.FieldDef{metadata.ReportPeriodField()})...)
		out = append(out, map[string]any{"ref": "AccountingRegister." + n, "kind": "accounting_register", "fields": fj})
	}
	for _, n := range slices.Sorted(maps.Keys(reg.InformationRegisters)) {
		ir := reg.InformationRegisters[n]
		add("InformationRegister."+n, "information_register", append(append([]metadata.FieldDef{}, ir.Dimensions...), ir.Fields...), ir.Periodic)
	}
	return out
}

// PUT /api/v1/configurator/reports/{name} — hisobotni yaratadi yoki to'liq
// almashtiradi. DELETE — faylni o'chiradi (dashbord havola qilgan bo'lsa,
// sxema validatsiyasi rad etadi va fayl qaytariladi).
func (s *Server) handleConfiguratorReportPut(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	name := r.PathValue("name")
	if err := validateNewName(name); err != nil {
		writeError(w, err)
		return
	}
	var p reportPayload
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, err)
		return
	}

	if p.Query != "" && p.Source != "" {
		writeError(w, fmt.Errorf("hisobotda query va source bir vaqtda berilmaydi (query o'z manbasini o'zi tanlaydi)"))
		return
	}

	rel, old, err := reportTarget(sf, name)
	if err != nil {
		writeError(w, err)
		return
	}
	cur, err := reportRev(sf, name)
	if err == nil {
		err = cur.check(p.Rev, "reports/"+name, "report")
	}
	if err != nil {
		writeError(w, err)
		return
	}
	isNew := rel == ""
	if isNew {
		rel = "reports/" + name + ".yaml"
	}
	text, err := mergeReport(old, reportFile{Kind: "report", Name: name, reportPayload: p}, reportParams(sf, old, p))
	if err != nil {
		writeError(w, fmt.Errorf("YAML yig'ilmadi: %w", err))
		return
	}
	if err := writeSchemaFile(sf, rel, text, "hisobot sxemaga mos emas (o'zgarish bekor qilindi)"); err != nil {
		writeError(w, err)
		return
	}
	code := http.StatusOK
	if isNew {
		code = http.StatusCreated
	}
	cur, _ = reportRev(sf, name)
	writeJSON(w, code, map[string]any{"rev": cur, "path": rel, "note": "Hisobot yozildi va sxema TO'G'RI ekani tekshirildi. Ko'rish uchun ▶ (qayta yuklash) bosing."})
}

func (s *Server) handleConfiguratorReportDelete(w http.ResponseWriter, r *http.Request) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	rel, _, err := reportTarget(sf, r.PathValue("name"))
	if err != nil {
		writeError(w, err)
		return
	}
	if rel == "" {
		writeError(w, fmt.Errorf("%w: hisobot %q", storage.ErrNotFound, r.PathValue("name")))
		return
	}
	got, err := bodyRevs(r)
	if err == nil {
		var cur partRevs
		if cur, err = reportRev(sf, r.PathValue("name")); err == nil {
			err = cur.check(got, rel, "report")
		}
	}
	if err != nil {
		writeError(w, err)
		return
	}
	if _, err := writeSchemaFilesUndo(sf, "hisobotni o'chirib bo'lmaydi", nil, []string{rel}); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// localizedMapJSON — metadata'ning LocalizedString xaritasini oddiy map'ga
// (JSON/YAML uchun) aylantiradi.
func localizedMapJSON(in map[string]metadata.LocalizedString) map[string]map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]map[string]string, len(in))
	for k, v := range in {
		out[k] = map[string]string(v)
	}
	return out
}
