package api

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Maydonlar muharriri (2026-10-08): topshiriq (header), ishlov (params), ПВХ (characteristics) va ma'lumotnoma (attributes)
// maydon ro'yxatini vizual tahrirlash. Server fayldagi MAVJUD maydon tugunlarini nom bo'yicha topib faqat tahrirlanadigan
// kalitlarni (type, length, precision, scale, ref, values) yangilaydi — id, synonyms, choice_filter va h.k. saqlanadi.

var fieldEditTargets = map[string]struct{ folder, key string }{
	"task":                     {"tasks", "header"},
	"processor":                {"processors", "params"},
	"chart_of_characteristics": {"charts_of_characteristics", "characteristics"},
	"catalog":                  {"catalogs", "attributes"},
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

func fieldEditFile(s *Server, r *http.Request) (full, key string, doc *yaml.Node, raw []byte, schemaDir string, err error) {
	schemaDir, err = s.requireSchemaDir()
	if err != nil {
		return
	}
	target, ok := fieldEditTargets[r.PathValue("kind")]
	if !ok {
		err = fmt.Errorf("bu turdagi obyektning maydonlari tahrirlanmaydi")
		return
	}
	rel, e := findSchemaFile(schemaDir, target.folder, r.PathValue("name"))
	if e != nil {
		err = e
		return
	}
	if full, err = resolveSchemaFile(schemaDir, rel); err != nil {
		return
	}
	if raw, err = os.ReadFile(full); err != nil {
		return
	}
	doc = &yaml.Node{}
	if err = yaml.Unmarshal(raw, doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		err = fmt.Errorf("mavjud YAML tahlil qilinmadi")
		return
	}
	return full, target.key, doc, raw, schemaDir, nil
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
	_, key, doc, _, schemaDir, err := fieldEditFile(s, r)
	if err != nil {
		writeError(w, err)
		return
	}
	out := []fieldEditPayload{}
	m := doc.Content[0]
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
	reg, err := metadata.LoadDir(schemaDir)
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
	sort.Strings(refs)
	writeJSON(w, http.StatusOK, map[string]any{"key": key, "fields": out, "refs": refs,
		"synonyms": yamlTopValue(doc, "synonyms"), "script_inline": yamlTopValue(doc, "script_inline"), "script": yamlTopValue(doc, "script"),
		"types": []string{"string", "int", "decimal", "bool", "timestamp", "uuid", "ref", "enum"}})
}

// PUT /api/v1/configurator/fields/{kind}/{name} — {fields:[...]}: ro'yxat almashtiriladi, xatoda fayl qaytariladi.
func (s *Server) handleConfiguratorFieldsPut(w http.ResponseWriter, r *http.Request) {
	full, key, doc, old, schemaDir, err := fieldEditFile(s, r)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Fields   []fieldEditPayload `json:"fields"`
		Synonyms map[string]any     `json:"synonyms"`      // nil — o'zgarmaydi; bo'sh — olib tashlanadi
		Script   *string            `json:"script_inline"` // faqat ishlov; nil — o'zgarmaydi
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	m := doc.Content[0]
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
		if err := setTopKey(m, "synonyms", body.Synonyms); err != nil {
			writeError(w, err)
			return
		}
	}
	if body.Script != nil && r.PathValue("kind") == "processor" {
		if err := setTopKey(m, "script_inline", *body.Script); err != nil {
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
	if err := os.WriteFile(full, buf.Bytes(), 0o644); err != nil {
		writeError(w, fmt.Errorf("fayl yozilmadi: %w", err))
		return
	}
	if _, err := metadata.LoadDir(schemaDir); err != nil {
		_ = os.WriteFile(full, old, 0o644)
		writeError(w, fmt.Errorf("maydonlar sxemaga mos emas (o'zgarish bekor qilindi): %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"note": "Maydonlar yozildi va sxema TO'G'RI ekani tekshirildi. Kuchga kirishi uchun ▶ (qayta yuklash) bosing."})
}
