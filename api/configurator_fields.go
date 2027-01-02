package api

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Maydonlar muharriri (2026-10-08): topshiriq (header), ishlov (params), ПВХ (characteristics) va ma'lumotnoma (attributes)
// maydon ro'yxatini vizual tahrirlash. Server fayldagi MAVJUD maydon tugunlarini nom bo'yicha topib faqat tahrirlanadigan
// kalitlarni (type, length, precision, scale, ref, values, optional, synonyms) yangilaydi — id, synonyms, choice_filter va h.k. saqlanadi.

var fieldEditTargets = map[string]struct{ folder, key string }{
	"task":                     {"tasks", "header"},
	"processor":                {"processors", "params"},
	"chart_of_characteristics": {"charts_of_characteristics", "characteristics"},
	"catalog":                  {"catalogs", "attributes"},
	"document":                 {"documents", "header"}, // ?section=<tabel qismi> - tabular_sections.<qism>
}

// ownFieldKeys - tur almaşişiga boğliq bölmagan kalitlar: muharrirda körinadiganlari har doim qayta yoziladi, qolgani umumiy.
var ownFieldKeys = []string{"name", "type", "length", "precision", "scale", "ref", "values", "id", "synonyms"}

type fieldEditPayload struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Length    int      `json:"length,omitempty"`
	Precision int      `json:"precision,omitempty"`
	Scale     int      `json:"scale,omitempty"`
	Ref       string   `json:"ref,omitempty"`
	Values    []string `json:"values,omitempty"`
	// Optional - `optional:` kaliti. GET doim beradi; PUT'da nil - özgarmaydi (eski mijoz va kaliti yöq turlar: bool, ПВХ).
	Optional *bool `json:"optional,omitempty"`
	// Synonyms - foydalanuvçi köradigan nomlar (til -> nom). PUT'da nil - özgarmaydi, böş xarita - olib taşlanadi.
	Synonyms map[string]string `json:"synonyms,omitempty"`
	// Was - PUT: fayldagi nomi. Nomi almaşgan maydon öz tugunida qoladi: id, sinonim va boşqa sozlamalari bilan. "" - yangi maydon:
	// nomi fayldagi boşqa (öçirilgan yoki nomi almaşgan) maydonniki bölsa ham uning sozlamalarini olmaydi. nil - eski mijoz: nomi böyiça.
	Was *string `json:"was,omitempty"`

	broken error // diskdagi qiymatlardan biri öqilmadi (fieldPayloads)
}

func (f fieldEditPayload) optional() bool { return f.Optional != nil && *f.Optional }

// was - fayldagi nomi; "" - yangi maydon.
func (f fieldEditPayload) was() string {
	if f.Was != nil {
		return *f.Was
	}
	return f.Name
}

// fieldEdit - tahrirlanadigan röyxat. Hujjatda `?section=<qism>` bölsa u `tabular_sections.<qism>` da.
type fieldEdit struct {
	sf           schemaFiles
	full         string
	doc, top     *yaml.Node
	key, section string
	list         *yaml.Node // hozirgi röyxat, `<<` orqali olingani ham; nil - yöq
}

// set - röyxatni almaştiradi; tabel qismi (yoki tabular_sections ning özi) bölmasa qöşiladi.
func (e *fieldEdit) set(seq *yaml.Node) {
	if e.section == "" {
		setYAMLKey(e.top, e.key, seq)
		return
	}
	ts := yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if v := yamlValue(e.top, "tabular_sections"); v != nil {
		ts = *v
		ts.Anchor, ts.Content = "", slices.Clone(v.Content) // langari bölsa, unga ulangan joylar eski holida qoladi
	}
	setYAMLKey(&ts, e.section, seq)
	setYAMLKey(e.top, "tabular_sections", &ts)
}

func fieldEditFile(s *Server, r *http.Request, create bool) (*fieldEdit, error) {
	sf, err := s.schemaFiles()
	if err != nil {
		return nil, err
	}
	target, ok := fieldEditTargets[r.PathValue("kind")]
	if !ok {
		return nil, fmt.Errorf("bu turdagi obyektning maydonlari tahrirlanmaydi")
	}
	e := &fieldEdit{sf: sf, key: target.key, section: r.URL.Query().Get("section")}
	if e.full, err = findFile(sf, target.folder, r.PathValue("name")); err != nil {
		return nil, err
	}
	raw, err := sf.Read(e.full)
	if err != nil {
		return nil, err
	}
	if e.doc, err = parseYAMLMap(raw); err != nil {
		return nil, err
	}
	e.top = e.doc.Content[0]
	if e.section == "" {
		e.list = yamlValue(e.top, e.key)
		return e, nil
	}
	if r.PathValue("kind") != "document" {
		return nil, fmt.Errorf("tabel qismi faqat hujjatda bo'ladi")
	}
	if !identLike(e.section) {
		return nil, fmt.Errorf("tabel qismi nomi noto'g'ri: %q", e.section)
	}
	ts := yamlValue(e.top, "tabular_sections")
	switch {
	case ts == nil && !create:
		return nil, fmt.Errorf("%s hujjatida tabel qismlari yo'q", r.PathValue("name"))
	case ts == nil:
		return e, nil
	case ts.Kind != yaml.MappingNode:
		return nil, fmt.Errorf("tabular_sections xarita bo'lishi kerak")
	}
	if e.list = yamlValue(ts, e.section); mapKey(yamlOwn(ts), e.section) < 0 && !create {
		return nil, fmt.Errorf("%s hujjatida %q tabel qismi yo'q", r.PathValue("name"), e.section)
	}
	return e, nil
}

// fieldRevs - maydonlar röyxati (sarlavha yoki ?section= qismi), sinonimlar va işlov skripti belgilari.
func fieldRevs(e *fieldEdit) partRevs {
	out := topRevs(e.doc, "synonyms", "script_inline")
	m, key := e.top, e.key
	if e.section != "" {
		m, key = yamlValue(e.top, "tabular_sections"), e.section
	}
	out["fields"] = ""
	if m == nil {
		return out
	}
	var v any
	if list := yamlValue(m, key); list != nil && list.Decode(&v) == nil {
		out["fields"] = partRev(v)
	}
	return out
}

// identLike - YAML kalit sifatida xavfsiz nom (harf bilan boshlanadi; harf, raqam, _).
func identLike(s string) bool {
	if s == "" || len(s) > 63 {
		return false
	}
	for i, c := range s {
		ok := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9'
		if !ok {
			return false
		}
	}
	return true
}

func mapKey(m *yaml.Node, key string) (idx int) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if yamlKey(m.Content[i]) == key {
			return i
		}
	}
	return -1
}

// GET /api/v1/configurator/fields/{kind}/{name} — diskdagi joriy maydonlar + havola nishonlari.
func (s *Server) handleConfiguratorFieldsGet(w http.ResponseWriter, r *http.Request) {
	e, err := fieldEditFile(s, r, false)
	if err != nil {
		writeError(w, err)
		return
	}
	out, err := fieldPayloads(e.list)
	for _, f := range out {
		err = cmp.Or(err, f.broken)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	reg, err := e.sf.Load()
	if err != nil {
		writeError(w, fmt.Errorf("sxema yuklanmadi: %w", err))
		return
	}
	var refs []string
	for n := range reg.Catalogs {
		refs = append(refs, "Catalog."+n)
	}
	for n := range reg.ChartsOfCharacteristics {
		refs = append(refs, "ChartOfCharacteristics."+n)
	}
	for n := range reg.ChartsOfAccounts {
		refs = append(refs, "ChartOfAccounts."+n)
	}
	for n := range reg.Documents {
		refs = append(refs, "Document."+n)
	}
	sort.Strings(refs)
	// Hujjat: tabel qismlari nomlari (fayldagi tartibda) - UI har birini alohida tahrirlaydi.
	sections := []string{}
	if r.PathValue("kind") == "document" {
		if ts := yamlValue(e.top, "tabular_sections"); ts != nil && ts.Kind == yaml.MappingNode {
			ts = yamlOwn(ts)
			for j := 0; j+1 < len(ts.Content); j += 2 {
				sections = append(sections, ts.Content[j].Value)
			}
		}
	}
	types := []string{"string", "int", "decimal", "bool", "timestamp", "uuid", "ref", "enum"}
	if r.PathValue("kind") == "processor" {
		types = append(types, "file") // 2026-12-08: faqat ishlov parametri
	}
	writeJSON(w, http.StatusOK, map[string]any{"rev": fieldRevs(e), "key": cmp.Or(e.section, e.key), "fields": out, "refs": refs, "sections": sections,
		"synonyms": yamlTopValue(e.doc, "synonyms"), "script_inline": yamlTopValue(e.doc, "script_inline"), "script": yamlTopValue(e.doc, "script"),
		"types": types})
}

// PUT /api/v1/configurator/fields/{kind}/{name} — {fields:[...]}: ro'yxat almashtiriladi. Fayl faqat sxema yuklansa yoziladi.
func (s *Server) handleConfiguratorFieldsPut(w http.ResponseWriter, r *http.Request) {
	e, err := fieldEditFile(s, r, true)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Fields   []fieldEditPayload `json:"fields"`
		Synonyms map[string]any     `json:"synonyms"`      // nil — o'zgarmaydi; bo'sh — olib tashlanadi
		Script   *string            `json:"script_inline"` // faqat ishlov; nil — o'zgarmaydi
		Rev      partRevs           `json:"rev"`           // tahrir boşlangan holat (configurator_rev.go)
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	var writes []string
	if body.Fields != nil {
		writes = append(writes, "fields")
	}
	if body.Synonyms != nil {
		writes = append(writes, "synonyms")
	}
	if body.Script != nil && r.PathValue("kind") == "processor" {
		writes = append(writes, "script_inline")
	}
	if err := fieldRevs(e).check(body.Rev, e.full, writes...); err != nil {
		writeError(w, err)
		return
	}
	bogus := e.list != nil && e.list.Kind != yaml.SequenceNode // `attributes: matn` - röyxat bilan almaştiriladi
	if bogus {
		e.list = nil
	}
	current, err := fieldPayloads(e.list)
	if err != nil {
		writeError(w, err)
		return
	}
	var retyped []*retypedField
	// Nomi ham, joyi ham almaşgan maydonlarda röyxat körinişi avvalgidek qolişi mumkin: eski nomi ham solişturiladi.
	untouched := func(f, c fieldEditPayload) bool { return f.same(c) && f.was() == c.Name }
	fresh := e.section != "" && e.list == nil // yangi tabel qismi maydonsiz ham tekşiruvga boradi: jim "saqlandi" deyilmaydi
	if body.Fields != nil && (bogus || fresh || !slices.EqualFunc(body.Fields, current, untouched)) {
		seq := yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		var items []*yaml.Node
		if e.list != nil {
			items, seq = e.list.Content, *e.list
			seq.Anchor, seq.Content = "", nil
		}
		used := map[int]bool{} // bitta tugun ikki maydonga berilmaydi: id takrorlanardi
		for _, f := range body.Fields {
			n, old := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, fieldEditPayload{}
			if i := slices.IndexFunc(current, func(c fieldEditPayload) bool { return c.Name == f.was() }); i >= 0 && !used[i] {
				n, old, used[i] = items[i], current[i], true
			} else {
				setYAMLKey(n, "name", yamlScalar("!!str", f.Name))
			}
			if !f.same(old) {
				n = editFieldNode(n, old, f)
				if old.Name != "" && (canonicalType(f.Type) != old.Type || f.Ref != old.Ref) {
					retyped = append(retyped, &retypedField{name: f.Name, node: n, gone: map[string]bool{}})
				}
			}
			seq.Content = append(seq.Content, n)
		}
		e.set(&seq)
	}
	if body.Synonyms != nil {
		if err := setTopKey(e.top, "synonyms", body.Synonyms); err != nil {
			writeError(w, err)
			return
		}
	}
	if body.Script != nil && r.PathValue("kind") == "processor" {
		if err := setTopKey(e.top, "script_inline", *body.Script); err != nil {
			writeError(w, err)
			return
		}
	}
	var text []byte
	dropped, err := dropStaleKeys(retyped, func() error {
		if text, err = yamlText(e.doc); err != nil {
			return err
		}
		fsys, err := s.checkFS(e.sf, map[string]string{e.full: string(text)})
		if err != nil {
			return err
		}
		_, err = metadata.LoadFS(fsys, ".")
		return err
	})
	if err != nil {
		writeError(w, fmt.Errorf("maydonlar sxemaga mos emas (fayl o'zgarmadi): %w", err))
		return
	}
	if err := writeSchemaFiles(e.sf, map[string][]byte{e.full: text}, nil); err != nil { // boşqa server ham yozgan bölişi mumkin
		writeError(w, fmt.Errorf("fayl yozilmadi: %w", err))
		return
	}
	notes := []noteItem{noteSaved}
	if len(dropped) > 0 {
		list := strings.Join(dropped, "; ")
		notes = append(notes, mkNote("fields_dropped", "Yangi turga töğri kelmagan sozlamalar olib taşlandi: "+list+".", "list", list))
	}
	writeJSON(w, http.StatusOK, withNotes(map[string]any{"rev": fieldRevs(e).only(writes...)}, notes...))
}

// yamlText - tahrirlangan hujjat matni. doc özgarmaydi: matn bir necha marta sinab olinadi (dropStaleKeys).
func yamlText(doc *yaml.Node) ([]byte, error) {
	doc = yamlCopy(doc)
	yamlSettle(doc)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	err := enc.Close()
	return buf.Bytes(), err
}

// fieldPayloads - röyxatdagi maydonlar langarlari (`*nom`, `<<`) oçilgan holda, tur nomi muharrir röyxatidagidek. Qiymati
// öqilmaydigan maydon (`length: bogus`) ham qaytadi: saqlaş uni nomi böyiça topib tuzatadi, xatosi - broken da.
func fieldPayloads(list *yaml.Node) ([]fieldEditPayload, error) {
	out := []fieldEditPayload{}
	if list == nil {
		return out, nil
	}
	if list.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%d-qator: maydonlar röyxat bölişi kerak", list.Line)
	}
	for _, n := range list.Content {
		var f fieldEditPayload
		if n = yamlOwn(n); n.Kind != yaml.MappingNode {
			f.broken = fmt.Errorf("%d-qator: maydon taʼrifi emas", n.Line)
		}
		get := func(key string, to any) {
			if v := yamlValue(n, key); v != nil {
				f.broken = cmp.Or(f.broken, v.Decode(to))
			}
		}
		get("name", &f.Name)
		get("type", &f.Type)
		get("length", &f.Length)
		get("precision", &f.Precision)
		get("scale", &f.Scale)
		get("ref", &f.Ref)
		get("values", &f.Values)
		f.Optional = new(bool)
		get("optional", f.Optional)
		if v := yamlValue(n, "synonyms"); v != nil && v.Decode(&f.Synonyms) != nil {
			f.Synonyms = nil // buzilgan sinonim jadvalni oçişga xalaqit bermaydi: xatosini sxema tekşiruvi aytadi
		}
		f.Type = canonicalType(f.Type)
		out = append(out, f)
	}
	return out, nil
}

// canonicalType - "datetime" va "timestamp" bitta tur. Nomaʼlum nom (işlovdagi "file" ham) özgarişsiz.
func canonicalType(s string) string {
	if t, ok := metadata.ParseDataType(s); ok {
		return t.String()
	}
	return s
}

func (f fieldEditPayload) same(g fieldEditPayload) bool {
	return f.broken == nil && g.broken == nil && f.Name == g.Name && canonicalType(f.Type) == canonicalType(g.Type) && f.Length == g.Length && f.Precision == g.Precision &&
		f.Scale == g.Scale && f.Ref == g.Ref && slices.Equal(f.Values, g.Values) && (f.Optional == nil || f.optional() == g.optional()) &&
		(f.Synonyms == nil || maps.Equal(f.Synonyms, g.Synonyms))
}

// editFieldNode - özgargan maydonning mustaqil nusxasi (asl tugunga langar orqali boşqa maydonlar ulangan bölişi mumkin). Faqat
// özgargan kalitlar yoziladi: `<<` orqali olingan qolgani meros bölib turaveradi.
func editFieldNode(n *yaml.Node, old, f fieldEditPayload) *yaml.Node {
	if n.Kind == yaml.MappingNode {
		c := *n
		c.Anchor, c.Content = "", slices.Clone(n.Content)
		n = &c
	} else {
		n = yamlOwn(n)
	}
	set := func(k string, same, empty bool, v any) {
		if same && old.broken == nil {
			return
		}
		if !empty {
			node := &yaml.Node{}
			_ = node.Encode(v)
			setYAMLKey(n, k, node)
			return
		}
		setYAMLKey(n, k, nil)
	}
	set("name", f.Name == old.Name || old.Name == "", false, f.Name)
	set("type", canonicalType(f.Type) == old.Type, f.Type == "", f.Type)
	set("length", f.Length == old.Length, f.Length == 0, f.Length)
	set("precision", f.Precision == old.Precision, f.Precision == 0, f.Precision)
	set("scale", f.Scale == old.Scale, f.Scale == 0, f.Scale)
	set("ref", f.Ref == old.Ref, f.Ref == "", f.Ref)
	set("values", slices.Equal(f.Values, old.Values), len(f.Values) == 0, f.Values)
	if f.Optional != nil {
		set("optional", f.optional() == old.optional(), !f.optional(), true)
	}
	if f.Synonyms != nil && !maps.Equal(f.Synonyms, old.Synonyms) {
		setYAMLKey(n, "synonyms", synonymsNode(yamlValue(n, "synonyms"), f.Synonyms))
	}
	return n
}

// synonymsNode - sinonimlar: faylda bori öz yozilişi va tartibida qoladi, yangisi bir qatorda. Böş bölsa nil.
func synonymsNode(cur *yaml.Node, want map[string]string) *yaml.Node {
	if len(want) == 0 {
		return nil
	}
	out := yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle}
	if cur != nil && cur.Kind == yaml.MappingNode {
		cur = yamlOwn(cur)
		out.Style = cur.Style
		for i := 0; i+1 < len(cur.Content); i += 2 {
			if k := yamlKey(cur.Content[i]); want[k] != "" {
				v := cur.Content[i+1]
				if v.Value != want[k] {
					v = yamlScalar("!!str", want[k])
					v.Style = cur.Content[i+1].Style
				}
				out.Content = append(out.Content, cur.Content[i], v)
			}
		}
	}
	langs := slices.Concat([]string{"ru", "uz-Cyrl", "uz-Latn", "en"}, slices.Sorted(maps.Keys(want)))
	for _, l := range langs {
		if want[l] != "" && mapKey(&out, l) < 0 {
			v := yamlScalar("!!str", want[l])
			v.Style = yaml.DoubleQuotedStyle
			out.Content = append(out.Content, yamlScalar("!!str", l), v)
		}
	}
	return &out
}

// retypedField - turi yoki havolasi almaşgan maydon. Uning muharrirda körinmaydigan sozlamalari (pattern, formula,
// choice_filter, visible_when ...) yangi turga töğri kelmasligi mumkin.
type retypedField struct {
	name string
	node *yaml.Node
	own  []*yaml.Node // öz kalitlari, `<<` ham (dropStaleKeys)
	all  []*yaml.Node // hamma kalitlari: `<<` oçilgan
	gone map[string]bool
}

// split - kalitlarni ajratadi: olib taşlaş va qaytariş şulardan boşlanadi.
func (f *retypedField) split() { f.own, f.all = f.node.Content, yamlOwn(f.node).Content }

// apply - `gone` siz maydon. Olib taşlangani faqat öz kaliti bölsa meros (`<<`) qoladi, aks holda maydon langardan ajraladi.
func (f *retypedField) apply() {
	merged := &yaml.Node{Kind: yaml.MappingNode}
	for i := 0; i+1 < len(f.own); i += 2 {
		if isYAMLMerge(f.own[i]) {
			merged.Content = append(merged.Content, f.own[i], f.own[i+1])
		}
	}
	src := f.own
	merged = yamlOwn(merged)
	for k, gone := range f.gone {
		if gone && mapKey(merged, k) >= 0 {
			src = f.all
		}
	}
	f.node.Content = nil
	for i := 0; i+1 < len(src); i += 2 {
		if !f.gone[yamlKey(src[i])] {
			f.node.Content = append(f.node.Content, src[i], src[i+1])
		}
	}
}

// dropStaleKeys - sxema yuklanmasa, turi almaşgan maydonlarning yaşirin sozlamalarini bittalab sinaydi va faqat mos kelmaganini
// olib taşlaydi. Moslikni sxema yuklovçisining özi (check) aytadi: qoidalar bu yerda takrorlanmaydi. Boşqa maydonlarga
// tegilmaydi: ulardagi formula yoki şart buzilsa, xatosi foydalanuvçiga qaytadi.
func dropStaleKeys(fields []*retypedField, check func() error) (dropped []string, err error) {
	if err = check(); err == nil || len(fields) == 0 {
		return nil, err
	}
	for _, f := range fields {
		f.split()
		for i := 0; i+1 < len(f.all); i += 2 {
			if k := yamlKey(f.all[i]); !slices.Contains(ownFieldKeys, k) {
				f.gone[k] = true
			}
		}
		f.apply()
	}
	if err = check(); err != nil {
		return nil, err
	}
	for _, f := range fields {
		var keys []string
		for k := range f.gone {
			keys = append(keys, k)
		}
		// Şartlar optional va formula'ga tayanadi, şuning uçun oldin şu ikkisi qaytariladi.
		slices.SortFunc(keys, func(a, b string) int {
			first := func(k string) int { return slices.Index([]string{"", "formula", "optional"}, k) }
			return cmp.Or(first(b)-first(a), strings.Compare(a, b))
		})
		var lost []string
		for _, k := range keys {
			f.gone[k] = false
			f.apply()
			if check() == nil {
				continue
			}
			f.gone[k] = true
			f.apply()
			if k != "optional" { // ixtiyoriy bölolmaydigan tur (bool) - sozlama yöqolgani emas
				lost = append(lost, k)
			}
		}
		if len(lost) > 0 {
			dropped = append(dropped, f.name+" ("+strings.Join(lost, ", ")+")")
		}
	}
	return dropped, check()
}
