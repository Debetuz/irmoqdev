package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Konfigurator: obyekt xossalari oynasining "Основные" vkladkasi (2026-12-03, 1C "Свойства объекта" ko'rinishi).
//
//	GET /api/v1/configurator/object/{kind}/{name}  -> {kind, name, path, synonyms, synonyms_supported, props, prop_keys, script_file}
//	PUT /api/v1/configurator/object/{kind}/{name}  {synonyms?: {til: nom}, set?: {kalit: qiymat}, old?: {kalit: qiymat}} - faqat shu kalitlar almashtiriladi
//
// Nom (identifikator) bu yerda o'zgartirilmaydi: unga havolalar (ref, post_registers, rollar, skriptlar) butun sxemada
// tarqalgan, nomni o'zgartirish alohida, kaskadli amal bo'ladi. Fayl boshqa kalitlari saqlanadi; yozilgach sxema
// tekshiriladi, xato bo'lsa eski matn qaytariladi (forma/rol dizaynerlari bilan bir xil tartib).

// objectPropKeys - xossalar oynasining 2-bosqich vkladkalari (Нумерация, Движения, Макеты, Ввод на основании, Прочее)
// tahrirlaydigan YAML kalitlari, obyekt turi bo'yicha. `script` (tashqi fayl yo'li) faqat o'qiladi.
var objectPropKeys = map[string][]string{
	"document": {"numbering", "post_registers", "post_ledgers", "post_info_registers", "post_calc_registers", "script_inline",
		"based_on", "print_forms", "order_by", "indexes", "before_write", "post_question", "before_delete", "before_unpost", "on_change", "on_open", "closes_period", "incomplete_drafts", "interactive_create", "list_form", "command_panel"},
	"catalog": {"print_forms", "order_by", "indexes", "before_write", "before_delete", "hierarchical", "list_form", "command_panel"},
	// Jurnal formasi (0.31, Forma muharriri 2): ustunlar, filtrlar, buyruqlar, davr, sana, pastdagi jami.
	"journal": {"documents", "columns", "filters", "commands", "period", "date_only", "summary", "command_panel"},
	// Fon ishlovi (2026-12-07): background, timeout.
	"processor": {"background", "timeout"},
	// "Командный интерфейс" vkladkasi (2026-12-07): bo'lim tarkibi, guruhlar, important, hide_create.
	"subsystem": {"groups", "important", "hide_create"},
}

// cmdGroup - podsistema guruhi YAML'da o'qiladigan tartibda (name, synonyms, items - bir qatorda).
type cmdGroup struct {
	Name     string            `yaml:"name" json:"name"`
	Synonyms map[string]string `yaml:"synonyms,omitempty" json:"synonyms,omitempty"`
	Items    []string          `yaml:"items,flow" json:"items"`
}

// synonymsUnsupported — YAML'ida `synonyms:` kaliti yo'q turlar (qat'iy yuklagich uni rad etadi).
var synonymsUnsupported = map[string]bool{"chart_of_characteristics": true, "chart_of_accounts_mapping": true, "document_extension": true}

func configuratorFolder(kind string) (string, bool) {
	for _, f := range configuratorFolders {
		if f.kind == kind {
			return f.folder, true
		}
	}
	return "", false
}

// findObject - obyekt fayli (disk yoki qatlam).
func findObject(sf schemaFiles, kind, name string) (string, error) {
	fsys, err := sf.FS()
	if err != nil {
		return "", err
	}
	return findObjectFile(fsys, kind, name)
}

// findObjectFile - avval turning odatdagi papkasi, keyin yuklagiç şu tur deb öqiydigan boşqa nomdagi papkalar
// (metadata.InferKind: scheduled va scheduled_jobs, charts va chart_of_accounts).
func findObjectFile(fsys fs.FS, kind, name string) (string, error) {
	folder, ok := configuratorFolder(kind)
	if !ok {
		return "", fmt.Errorf("noma'lum obyekt turi: %s", kind)
	}
	rel, err := findSchemaFile(fsys, folder, name)
	if err == nil {
		return rel, nil
	}
	dirs, derr := fs.ReadDir(fsys, ".")
	if derr != nil {
		return "", err
	}
	for _, d := range dirs {
		if !d.IsDir() || d.Name() == folder || metadata.InferKind(d.Name()+"/x.yaml") != kind {
			continue
		}
		if rel, ferr := findSchemaFile(fsys, d.Name(), name); ferr == nil {
			return rel, nil
		}
	}
	return "", err
}

func objectFile(s *Server, r *http.Request) (full string, doc *yaml.Node, raw []byte, sf schemaFiles, err error) {
	if sf, err = s.schemaFiles(); err != nil {
		return
	}
	if full, err = findObject(sf, r.PathValue("kind"), r.PathValue("name")); err != nil {
		return
	}
	if raw, err = sf.Read(full); err != nil {
		return
	}
	doc = &yaml.Node{}
	if err = yaml.Unmarshal(raw, doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		err = fmt.Errorf("mavjud YAML tahlil qilinmadi")
	}
	return
}

func (s *Server) handleConfiguratorObjectGet(w http.ResponseWriter, r *http.Request) {
	full, doc, _, _, err := objectFile(s, r)
	if err != nil {
		writeError(w, err)
		return
	}
	kind := r.PathValue("kind")
	syn := yamlTopValue(doc, "synonyms")
	if syn == nil {
		syn = map[string]any{}
	}
	props := map[string]any{}
	for _, k := range objectPropKeys[kind] {
		if v := yamlTopValue(doc, k); v != nil {
			props[k] = v
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"kind": kind, "name": r.PathValue("name"), "path": full,
		"synonyms": syn, "synonyms_supported": !synonymsUnsupported[kind], "props": props, "prop_keys": nonNil(objectPropKeys[kind]),
		"script_file": yamlTopValue(doc, "script")})
}

func (s *Server) handleConfiguratorObjectPut(w http.ResponseWriter, r *http.Request) {
	full, doc, old, sf, err := objectFile(s, r)
	if err != nil {
		writeError(w, err)
		return
	}
	kind := r.PathValue("kind")
	var body struct {
		Synonyms map[string]string `json:"synonyms"` // nil - o'zgarmaydi
		Set      map[string]any    `json:"set"`      // kalit -> qiymat (null, "", false, bo'sh ro'yxat - kalit olib tashlanadi)
		// Old - Set kalitlarining (va `synonyms` ning) tahrir boşlangan qiymatlari: faylda boşqaça bölsa saqlanmaydi. Yöq bölsa tekşirilmaydi.
		Old map[string]any `json:"old"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	if body.Synonyms != nil {
		if synonymsUnsupported[kind] {
			writeError(w, fmt.Errorf("bu turdagi obyektda sinonimlar (synonyms:) yo'q"))
			return
		}
		if was, ok := body.Old["synonyms"]; ok && !sameProp("synonyms", yamlTopValue(doc, "synonyms"), was) {
			writeError(w, fmt.Errorf("%w: %s faylidagi synonyms siz oçganingizdan keyin özgargan", storage.ErrStaleState, full))
			return
		}
		syn := map[string]any{}
		for k, v := range body.Synonyms {
			if v != "" {
				syn[k] = v
			}
		}
		if err := setTopKey(doc.Content[0], "synonyms", syn); err != nil {
			writeError(w, err)
			return
		}
	}
	allowed := map[string]bool{}
	for _, k := range objectPropKeys[kind] {
		allowed[k] = true
	}
	for _, k := range sortedMapKeys(body.Set) {
		if !allowed[k] {
			writeError(w, fmt.Errorf("%q kaliti bu yerda tahrirlanmaydi (%s)", k, kind))
			return
		}
		if body.Old != nil && !sameProp(k, yamlTopValue(doc, k), body.Old[k]) {
			writeError(w, fmt.Errorf("%w: %s faylidagi %s siz oçganingizdan keyin özgargan", storage.ErrStaleState, full, k))
			return
		}
		v := body.Set[k]
		if k == "interactive_create" { // standart true: faqat false yoziladi (2026-12-17)
			if b, ok := v.(bool); !ok || b {
				v = nil
			}
		} else if propEmpty(v) {
			v = nil
		}
		if k == "script_inline" && v != nil && yamlTopValue(doc, "script") != nil {
			writeError(w, fmt.Errorf("o'tkazish skripti tashqi faylda (script:) - uni fayl muharririda o'zgartiring"))
			return
		}
		if kind == "subsystem" && k == "groups" && v != nil {
			// JSON tartibsiz xarita -> name/synonyms/items tartibli tuzilma (fayl qo'lda yozilgandek o'qilsin).
			raw, err := json.Marshal(v)
			var gs []cmdGroup
			if err == nil {
				err = json.Unmarshal(raw, &gs)
			}
			if err != nil {
				writeError(w, fmt.Errorf("groups: [{name, synonyms, items}] ko'rinishida bo'lishi kerak: %w", err))
				return
			}
			v = gs
		}
		if err := setTopKey(doc.Content[0], k, v); err != nil {
			writeError(w, err)
			return
		}
		if kind == "subsystem" && (k == "important" || k == "hide_create") {
			if i := mapKey(doc.Content[0], k); i >= 0 {
				doc.Content[0].Content[i+1].Style = yaml.FlowStyle // important: [Document.X, ...]
			}
		}
		if k == "print_forms" {
			if i := mapKey(doc.Content[0], k); i >= 0 {
				tidyPrintForms(doc.Content[0].Content[i+1])
			}
		}
		if kind == "subsystem" && k == "groups" {
			if i := mapKey(doc.Content[0], k); i >= 0 {
				for _, g := range doc.Content[0].Content[i+1].Content {
					if j := mapKey(g, "synonyms"); j >= 0 {
						flowSynonyms(g.Content[j+1])
					}
				}
			}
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
		writeError(w, fmt.Errorf("o'zgarish sxemaga mos emas (bekor qilindi): %w", err))
		return
	}
	props := map[string]any{}
	for _, k := range objectPropKeys[kind] {
		if v := yamlTopValue(doc, k); v != nil {
			props[k] = v
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"props": props, "note": "Yozildi va sxema TO'G'RI ekani tekshirildi. Kuchga kirishi uchun ▶ (qayta yuklash) bosing."})
}

// sameProp - fayldagi qiymat muharrir olgan qiymatmi: ikkalasi JSON şaklida solişturiladi, böş qiymat va yöq kalit bir xil.
func sameProp(key string, cur, old any) bool {
	if b, ok := cur.(bool); ok && b && key == "interactive_create" {
		cur = nil
	}
	if b, ok := old.(bool); ok && b && key == "interactive_create" {
		old = nil
	}
	if key != "interactive_create" && propEmpty(cur) && propEmpty(old) {
		return true
	}
	var x any
	raw, err := json.Marshal(cur)
	return err == nil && json.Unmarshal(raw, &x) == nil && reflect.DeepEqual(x, old)
}

// propEmpty - kalitni olib tashlash belgisi: null, bo'sh matn, false, bo'sh ro'yxat yoki xarita.
func propEmpty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case bool:
		return !x
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

func sortedMapKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sortStrings(out)
	return out
}

// synLangOrder - sinonimlar fayllarda yoziladigan tillar tartibi.
var synLangOrder = map[string]int{"ru": 0, "uz-Cyrl": 1, "uz-Latn": 2, "en": 3}

// flowSynonyms - `synonyms: {ru: ..., uz-Cyrl: ..., uz-Latn: ..., en: ...}` - bir qatorda, odatiy tillar tartibida
// (qolgan tillar - keyin, alifbo bo'yicha).
func flowSynonyms(m *yaml.Node) {
	if m.Kind != yaml.MappingNode {
		return
	}
	type pair struct{ k, v *yaml.Node }
	ps := make([]pair, 0, len(m.Content)/2)
	for i := 0; i+1 < len(m.Content); i += 2 {
		ps = append(ps, pair{m.Content[i], m.Content[i+1]})
	}
	rank := func(k string) int {
		if r, ok := synLangOrder[k]; ok {
			return r
		}
		return len(synLangOrder)
	}
	sort.SliceStable(ps, func(a, b int) bool {
		ra, rb := rank(ps[a].k.Value), rank(ps[b].k.Value)
		if ra != rb {
			return ra < rb
		}
		return ps[a].k.Value < ps[b].k.Value
	})
	m.Content = m.Content[:0]
	for _, p := range ps {
		m.Content = append(m.Content, p.k, p.v)
	}
	m.Style = yaml.FlowStyle
}

// tidyPrintForms - JSON'dan kelgan (tartibsiz) bosma şakllarni qöldan yozilgandek qiladi: kalitlar tartibi,
// sahifa/ustunlar/kataklar bir qatorda, köp qatorli HTML va skript - blok matn (2026-12-07, maket muharriri).
func tidyPrintForms(list *yaml.Node) {
	for _, pf := range list.Content {
		orderKeys(pf, "name", "title", "heading", "fields", "sections", "footer", "totals", "translations", "template", "html", "layout")
		if j := mapKey(pf, "html"); j >= 0 {
			literalIfMultiline(pf.Content[j+1])
		}
		j := mapKey(pf, "layout")
		if j < 0 {
			continue
		}
		l := pf.Content[j+1]
		orderKeys(l, "page", "columns", "font_size", "areas", "script")
		for _, k := range []string{"page", "columns"} {
			if i := mapKey(l, k); i >= 0 {
				flowDeep(l.Content[i+1])
			}
		}
		if i := mapKey(l, "script"); i >= 0 {
			literalIfMultiline(l.Content[i+1])
		}
		if i := mapKey(l, "areas"); i >= 0 {
			for _, a := range l.Content[i+1].Content {
				orderKeys(a, "name", "each", "repeat", "rows")
				if r := mapKey(a, "rows"); r >= 0 {
					for _, row := range a.Content[r+1].Content {
						orderKeys(row, "height", "cells")
						if c := mapKey(row, "cells"); c >= 0 {
							for _, cell := range row.Content[c+1].Content {
								orderKeys(cell, "text", "image", "span", "rowspan", "bold", "italic", "size", "align", "border", "fill")
								cell.Style = yaml.FlowStyle
							}
							if len(row.Content[c+1].Content) == 0 {
								row.Content[c+1].Style = yaml.FlowStyle
							}
						}
					}
				}
			}
		}
	}
}

// orderKeys - xaritaning kalitlarini berilgan tartibga keltiradi (qolganlari oxirida, alifbo böyiça).
func orderKeys(m *yaml.Node, order ...string) {
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	rank := map[string]int{}
	for i, k := range order {
		rank[k] = i
	}
	type pair struct{ k, v *yaml.Node }
	ps := make([]pair, 0, len(m.Content)/2)
	for i := 0; i+1 < len(m.Content); i += 2 {
		ps = append(ps, pair{m.Content[i], m.Content[i+1]})
	}
	r := func(k string) int {
		if x, ok := rank[k]; ok {
			return x
		}
		return len(order)
	}
	sort.SliceStable(ps, func(a, b int) bool {
		ra, rb := r(ps[a].k.Value), r(ps[b].k.Value)
		if ra != rb {
			return ra < rb
		}
		return ps[a].k.Value < ps[b].k.Value
	})
	m.Content = m.Content[:0]
	for _, p := range ps {
		m.Content = append(m.Content, p.k, p.v)
	}
}

func flowDeep(n *yaml.Node) {
	n.Style = yaml.FlowStyle
	for _, c := range n.Content {
		flowDeep(c)
	}
}

func literalIfMultiline(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode && strings.Contains(n.Value, "\n") {
		n.Style = yaml.LiteralStyle
	}
}

// handleConfiguratorJournalPreview — jurnal formasi muharririning jonli körinişi (0.31): saqlanmagan xossalar
// ({documents, columns, filters, commands, period, date_only, summary}) sxemadagi kabi tekşiriladi va UI şaklidagi
// jurnal qaytariladi (iframe uni qoralama sifatida çizadi).
func (s *Server) handleConfiguratorJournalPreview(w http.ResponseWriter, r *http.Request) {
	if _, err := s.schemaFiles(); err != nil {
		writeError(w, err)
		return
	}
	var props map[string]any
	if err := decodeJSON(r, &props); err != nil {
		writeError(w, err)
		return
	}
	spec := map[string]any{"kind": "journal", "name": r.PathValue("name")}
	for _, k := range objectPropKeys["journal"] {
		if v, ok := props[k]; ok && v != nil {
			spec[k] = v
		}
	}
	if cur, ok := s.reg().Journals[r.PathValue("name")]; ok && len(cur.Synonyms) > 0 {
		spec["synonyms"] = map[string]string(cur.Synonyms)
	}
	data, err := yaml.Marshal(spec)
	if err != nil {
		writeError(w, err)
		return
	}
	j, err := metadata.ParseJournalSpec(s.reg(), data)
	if err != nil {
		writeError(w, fmt.Errorf("jurnal: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, journalJSON(j))
}
