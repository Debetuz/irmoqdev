package api

import (
	"bytes"
	"fmt"
	"net/http"
	"sort"

	"gopkg.in/yaml.v3"
)

// Maydonlar muharriri (2026-10-08): topshiriq (header), ishlov (params), ПВХ (characteristics) va ma'lumotnoma (attributes)
// maydon ro'yxatini vizual tahrirlash. Server fayldagi MAVJUD maydon tugunlarini nom bo'yicha topib faqat tahrirlanadigan
// kalitlarni (type, length, precision, scale, ref, values) yangilaydi — id, synonyms, choice_filter va h.k. saqlanadi.

var fieldEditTargets = map[string]struct{ folder, key string }{
	"task":                     {"tasks", "header"},
	"processor":                {"processors", "params"},
	"chart_of_characteristics": {"charts_of_characteristics", "characteristics"},
	"catalog":                  {"catalogs", "attributes"},
	"document":                 {"documents", "header"}, // ?section=<tabel qismi> - tabular_sections.<qism>
}

var fieldEditKeys = []string{"type", "length", "precision", "scale", "ref", "values"}

type fieldEditPayload struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Length    int      `json:"length,omitempty"`
	Precision int      `json:"precision,omitempty"`
	Scale     int      `json:"scale,omitempty"`
	Ref       string   `json:"ref,omitempty"`
	Values    []string `json:"values,omitempty"`
}

// fieldEditFile - fayl, maydonlar ro'yxati turgan xarita (m) va kalit. Hujjatda `?section=<qism>` bo'lsa ro'yxat
// `tabular_sections.<qism>` da (create - PUT'da yo'q tabel qismini yaratish uchun).
func fieldEditFile(s *Server, r *http.Request, create bool) (full, key string, m *yaml.Node, doc *yaml.Node, raw []byte, sf schemaFiles, err error) {
	sf, err = s.schemaFiles()
	if err != nil {
		return
	}
	target, ok := fieldEditTargets[r.PathValue("kind")]
	if !ok {
		err = fmt.Errorf("bu turdagi obyektning maydonlari tahrirlanmaydi")
		return
	}
	if full, err = findFile(sf, target.folder, r.PathValue("name")); err != nil {
		return
	}
	if raw, err = sf.Read(full); err != nil {
		return
	}
	doc = &yaml.Node{}
	if err = yaml.Unmarshal(raw, doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		err = fmt.Errorf("mavjud YAML tahlil qilinmadi")
		return
	}
	m, key = doc.Content[0], target.key
	if sec := r.URL.Query().Get("section"); sec != "" {
		if r.PathValue("kind") != "document" {
			err = fmt.Errorf("tabel qismi faqat hujjatda bo'ladi")
			return
		}
		if !identLike(sec) {
			err = fmt.Errorf("tabel qismi nomi noto'g'ri: %q", sec)
			return
		}
		i := mapKey(m, "tabular_sections")
		if i < 0 {
			if !create {
				err = fmt.Errorf("%s hujjatida tabel qismlari yo'q", r.PathValue("name"))
				return
			}
			m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "tabular_sections"}, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"})
			i = len(m.Content) - 2
		}
		ts := m.Content[i+1]
		if ts.Kind != yaml.MappingNode {
			err = fmt.Errorf("tabular_sections xarita bo'lishi kerak")
			return
		}
		if mapKey(ts, sec) < 0 && !create {
			err = fmt.Errorf("%s hujjatida %q tabel qismi yo'q", r.PathValue("name"), sec)
			return
		}
		m, key = ts, sec
	}
	return full, key, m, doc, raw, sf, nil
}

// fieldRevs - maydonlar röyxati (sarlavha yoki ?section= qismi), sinonimlar va işlov skripti belgilari.
func fieldRevs(doc, m *yaml.Node, key string) partRevs {
	out := topRevs(doc, "synonyms", "script_inline")
	out["fields"] = ""
	if i := mapKey(m, key); i >= 0 {
		var v any
		if m.Content[i+1].Decode(&v) == nil {
			out["fields"] = partRev(v)
		}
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
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// GET /api/v1/configurator/fields/{kind}/{name} — diskdagi joriy maydonlar + havola nishonlari.
func (s *Server) handleConfiguratorFieldsGet(w http.ResponseWriter, r *http.Request) {
	_, key, m, doc, _, sf, err := fieldEditFile(s, r, false)
	if err != nil {
		writeError(w, err)
		return
	}
	out := []fieldEditPayload{}
	if i := mapKey(m, key); i >= 0 {
		var list []fieldEditPayload
		var raw []struct {
			Name      string   `yaml:"name"`
			Type      string   `yaml:"type"`
			Length    int      `yaml:"length"`
			Precision int      `yaml:"precision"`
			Scale     int      `yaml:"scale"`
			Ref       string   `yaml:"ref"`
			Values    []string `yaml:"values"`
		}
		if err := m.Content[i+1].Decode(&raw); err != nil {
			writeError(w, err)
			return
		}
		for _, f := range raw {
			list = append(list, fieldEditPayload{f.Name, f.Type, f.Length, f.Precision, f.Scale, f.Ref, f.Values})
		}
		out = list
	}
	reg, err := sf.Load()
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
		if i := mapKey(doc.Content[0], "tabular_sections"); i >= 0 && doc.Content[0].Content[i+1].Kind == yaml.MappingNode {
			ts := doc.Content[0].Content[i+1]
			for j := 0; j+1 < len(ts.Content); j += 2 {
				sections = append(sections, ts.Content[j].Value)
			}
		}
	}
	types := []string{"string", "int", "decimal", "bool", "timestamp", "uuid", "ref", "enum"}
	if r.PathValue("kind") == "processor" {
		types = append(types, "file") // 2026-12-08: faqat ishlov parametri
	}
	writeJSON(w, http.StatusOK, map[string]any{"rev": fieldRevs(doc, m, key), "key": key, "fields": out, "refs": refs, "sections": sections,
		"synonyms": yamlTopValue(doc, "synonyms"), "script_inline": yamlTopValue(doc, "script_inline"), "script": yamlTopValue(doc, "script"),
		"types": types})
}

// PUT /api/v1/configurator/fields/{kind}/{name} — {fields:[...]}: ro'yxat almashtiriladi, xatoda fayl qaytariladi.
func (s *Server) handleConfiguratorFieldsPut(w http.ResponseWriter, r *http.Request) {
	full, key, m, doc, old, sf, err := fieldEditFile(s, r, true)
	if err != nil {
		writeError(w, err)
		return
	}
	top := doc.Content[0]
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
	writes := []string{"fields"}
	if body.Synonyms != nil {
		writes = append(writes, "synonyms")
	}
	if body.Script != nil && r.PathValue("kind") == "processor" {
		writes = append(writes, "script_inline")
	}
	if err := fieldRevs(doc, m, key).check(body.Rev, full, writes...); err != nil {
		writeError(w, err)
		return
	}
	idx := mapKey(m, key)
	existing := map[string]*yaml.Node{}
	if idx >= 0 && m.Content[idx+1].Kind == yaml.SequenceNode {
		for _, n := range m.Content[idx+1].Content {
			if n.Kind == yaml.MappingNode {
				if j := mapKey(n, "name"); j >= 0 {
					existing[n.Content[j+1].Value] = n
				}
			}
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, f := range body.Fields {
		n := existing[f.Name]
		if n == nil {
			n = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "name"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: f.Name})
		}
		set := func(k string, v *yaml.Node) {
			if j := mapKey(n, k); j >= 0 {
				if v == nil {
					n.Content = append(n.Content[:j], n.Content[j+2:]...)
				} else {
					n.Content[j+1] = v
				}
			} else if v != nil {
				n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, v)
			}
		}
		str := func(v string) *yaml.Node {
			if v == "" {
				return nil
			}
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
		}
		num := func(v int) *yaml.Node {
			if v == 0 {
				return nil
			}
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprint(v)}
		}
		if j := mapKey(n, "type"); j >= 0 && n.Content[j+1].Value != f.Type {
			for k, only := range typeOnlyKeys {
				if only != f.Type {
					set(k, nil)
				}
			}
			if f.Type == "bool" {
				set("optional", nil)
			}
		}
		set("type", str(f.Type))
		set("length", num(f.Length))
		set("precision", num(f.Precision))
		set("scale", num(f.Scale))
		set("ref", str(f.Ref))
		var vals *yaml.Node
		if len(f.Values) > 0 {
			vals = &yaml.Node{}
			_ = vals.Encode(f.Values)
		}
		set("values", vals)
		seq.Content = append(seq.Content, n)
	}
	if idx >= 0 {
		m.Content[idx+1] = seq
	} else {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, seq)
	}
	if body.Synonyms != nil {
		if err := setTopKey(top, "synonyms", body.Synonyms); err != nil {
			writeError(w, err)
			return
		}
	}
	if body.Script != nil && r.PathValue("kind") == "processor" {
		if err := setTopKey(top, "script_inline", *body.Script); err != nil {
			writeError(w, err)
			return
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		writeError(w, err)
		return
	}
	_ = enc.Close()
	if err := sf.Write(full, buf.Bytes()); err != nil {
		writeError(w, fmt.Errorf("fayl yozilmadi: %w", err))
		return
	}
	if _, err := sf.Load(); err != nil {
		_ = sf.Write(full, old)
		writeError(w, fmt.Errorf("maydonlar sxemaga mos emas (o'zgarish bekor qilindi): %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rev": fieldRevs(doc, m, key), "note": "Maydonlar yozildi va sxema TO'G'RI ekani tekshirildi. Kuchga kirishi uchun ▶ (qayta yuklash) bosing."})
}

// typeOnlyKeys - faqat bitta turda maʼnosi bor kalitlar (metadata/loader.go tekşiradi). Muharrir ularni körsatmaydi,
// şuning uçun tur almaşganda server özi olib taşlaydi; type, length, ref kabi körinadiganlari har doim qayta yoziladi.
var typeOnlyKeys = map[string]string{
	"multiline": "string", "format": "string", "pattern": "string", "pattern_message": "string",
	"value_synonyms": "enum", "deadline_warn": "timestamp", "refs": "ref", "choice_filter": "ref", "auto_single": "ref",
}
