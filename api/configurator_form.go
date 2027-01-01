package api

import (
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Forma dizayneri — Konfigurator kengaytmasi (2026-09-18, ROADMAP/CLAUDE.md
// "AskUserQuestion: Boshlash -> Forma dizayneri" tanlovi). Front-end
// (ui/configurator.js) fieldlarni drag-and-drop bilan guruhlarga joylaydi va
// bu yerga STRUKTURALANGAN JSON (formPayload) yuboradi — xom YAML matnini
// (Monaco'dagi PUT /configurator/file'dan farqli) o'zi tuzmaydi, chunki
// brauzerda YAML parser/serializer YO'Q (yangi tashqi JS kutubxona kerak
// bo'lardi, ataylab qochilgan) — YAML manipulyatsiyasi butunlay SERVERDA,
// allaqachon go.mod'da bor gopkg.in/yaml.v3 orqali (yangi bog'liqlik YO'Q).
//
// yaml.Node (Unmarshal -> topilgan `form:` kalitni yangilash/qo'shish/
// o'chirish -> Marshal) — bu FAYLNING QOLGAN QISMINI (izohlar, boshqa
// kalitlar tartibi) DEYARLI o'zgarishsiz saqlaydi, xuddi handleConfigurator
// FilePut'ning "faqat shu faylni yoz, keyin butun sxemani LoadDir bilan
// tasdiqla, xato bo'lsa ESKI matnga qaytar" naqshini takrorlaydi — yangi
// validatsiya yo'li YO'Q, mavjud metadata.LoadDir/parseForm ishlatiladi.

// formPayload — /configurator/{catalogs|documents}/{name}/form so'rov
// tanasi. JSON (front-end'dan) VA YAML (faylga yozishda) ikkalasi ham shu
// bitta strukturadan — metadata.FormDef bilan bir xil shakl.
type formPayload struct {
	Groups   []formGroupPayload            `json:"groups" yaml:"groups,omitempty"`
	Sections map[string]formSectionPayload `json:"sections,omitempty" yaml:"sections,omitempty"`
	// Layout — 0.31 elementlar daraxti (metadata/formlayout.go); bo'lsa groups/sections yozilmaydi.
	Layout []formItemPayload `json:"layout,omitempty" yaml:"layout,omitempty"`
	Gap    *int              `json:"gap,omitempty" yaml:"gap,omitempty"` // bloklar orasi, px (metadata.AppFormGaps)
	// KeepGap - oraliq bu saqlaşda özgarmagan: fayldagisi qoladi. Aks holda yuborilmagan gap olib taşlanadi.
	KeepGap bool     `json:"keep_gap,omitempty" yaml:"-"`
	Rev     partRevs `json:"rev,omitempty" yaml:"-"` // tahrir boşlangan holat (configurator_rev.go)
}

// gapOnly - sörovda tuzilma (groups, sections, layout) yuborilmagan: faqat oraliq yoziladi, `form` ning qolgani tegilmaydi.
func (p *formPayload) gapOnly() bool {
	return p != nil && p.Groups == nil && p.Sections == nil && p.Layout == nil
}

// formRevs - `form` ning dizayner yozadigan qismlari: tuzilma (HTML bloklarsiz) va oraliq.
func formRevs(doc *yaml.Node) partRevs {
	form, _ := yamlTopValue(doc, "form").(map[string]any)
	gap := form["gap"]
	delete(form, "gap")
	delete(form, "html")
	return partRevs{"form": partRev(form), "gap": partRev(gap)}
}

// setYAMLFormGap - `form` tuguni içida `gap` ni yozadi yoki (gap nil) olib taşlaydi; böş qolgan `form` öçadi.
func setYAMLFormGap(mapping *yaml.Node, gap *int) error {
	if gap == nil && yamlValue(mapping, "form") == nil {
		return nil
	}
	form := yamlPin(mapping, "form")
	if gap == nil {
		setYAMLKey(form, "gap", nil)
		if len(form.Content) == 0 {
			setYAMLKey(mapping, "form", nil)
		}
		return nil
	}
	val := &yaml.Node{}
	if err := val.Encode(*gap); err != nil {
		return fmt.Errorf("oraliq kodlanmadi: %w", err)
	}
	if i := mapKey(form, "gap"); i >= 0 {
		val.LineComment = form.Content[i+1].LineComment
	}
	setYAMLKey(form, "gap", val)
	return nil
}

// formItemPayload — forma daraxti elementi: JSON'da {kind, name, ...} (UI /metadata'dagi şakl), YAML'da tur kaliti
// bilan ({field: amount, width: 16}) - MarshalYAML.
type formItemPayload struct {
	Kind          string            `json:"kind"`
	Name          string            `json:"name"`
	Title         string            `json:"title"`
	Synonyms      map[string]string `json:"synonyms"`
	Direction     string            `json:"direction"`
	Cols          int               `json:"cols"`
	Collapsible   bool              `json:"collapsible"`
	Collapsed     bool              `json:"collapsed"`
	HideTitle     bool              `json:"hide_title"`
	Width         int               `json:"width"`
	Multiline     int               `json:"multiline"`
	ReadOnly      bool              `json:"readonly"`
	Hidden        bool              `json:"hidden"`
	Hint          string            `json:"hint"`
	TitlePosition string            `json:"title_position"`
	View          string            `json:"view"` // input (standart, yozilmaydi) | label | radio
	Stretch       bool              `json:"stretch"`
	Columns       []string          `json:"columns"`
	Text          string            `json:"text"`
	Style         string            `json:"style"`
	Items         []formItemPayload `json:"items"`
}

func (it formItemPayload) MarshalYAML() (any, error) {
	n := &yaml.Node{Kind: yaml.MappingNode}
	add := func(k string, v any) error {
		kn, vn := &yaml.Node{}, &yaml.Node{}
		kn.SetString(k)
		if err := vn.Encode(v); err != nil {
			return err
		}
		if vn.Kind == yaml.MappingNode || (vn.Kind == yaml.SequenceNode && k == "columns") {
			vn.Style = yaml.FlowStyle
		}
		n.Content = append(n.Content, kn, vn)
		return nil
	}
	var adds []func() error
	push := func(k string, v any) { adds = append(adds, func() error { return add(k, v) }) }
	if it.Kind == "label" {
		push("label", it.Text)
	} else {
		push(it.Kind, it.Name)
	}
	if it.Title != "" {
		push("title", it.Title)
	}
	if len(it.Synonyms) > 0 {
		push("synonyms", it.Synonyms)
	}
	if it.Direction == "horizontal" {
		push("direction", it.Direction)
	}
	if it.Cols > 1 {
		push("cols", it.Cols)
	}
	for _, kv := range []struct {
		k string
		v bool
	}{{"collapsible", it.Collapsible}, {"collapsed", it.Collapsed}, {"hide_title", it.HideTitle}, {"readonly", it.ReadOnly}, {"hidden", it.Hidden}, {"stretch", it.Stretch}} {
		if kv.v {
			push(kv.k, true)
		}
	}
	if it.Width > 0 {
		push("width", it.Width)
	}
	if it.Multiline > 0 {
		push("multiline", it.Multiline)
	}
	if it.Hint != "" {
		push("hint", it.Hint)
	}
	if it.TitlePosition != "" && it.TitlePosition != "left" {
		push("title_position", it.TitlePosition)
	}
	if it.View != "" && it.View != metadata.FieldViewInput {
		push("view", it.View)
	}
	if len(it.Columns) > 0 {
		push("columns", it.Columns)
	}
	if it.Style != "" && it.Style != "text" {
		push("style", it.Style)
	}
	if len(it.Items) > 0 {
		push("items", it.Items)
	}
	for _, f := range adds {
		if err := f(); err != nil {
			return nil, err
		}
	}
	if len(it.Items) == 0 {
		n.Style = yaml.FlowStyle // {field: amount, width: 16}
	}
	return n, nil
}

type formGroupPayload struct {
	Title   string   `json:"title" yaml:"title,omitempty"`
	Fields  []string `json:"fields" yaml:"fields"`
	Columns int      `json:"columns,omitempty" yaml:"columns,omitempty"`
	Page    string   `json:"page,omitempty" yaml:"page,omitempty"`
}

type formSectionPayload struct {
	Columns []string `json:"columns" yaml:"columns"`
}

// findSchemaFile — schemaDir/<folder> papkasida `name`ga mos YAML faylni
// topadi. Avval aniq `<name>.yaml`/`<name>.yml` tekshiriladi (tez yo'l,
// yangi obyektlar — writeNewSchemaFile — doim shu shaklda yozadi), keyin
// katta-kichik harfga SEZGIR BO'LMAGAN qidiruv (masalan sxema muallifi
// faylni "items.yaml" deb, obyektni esa `name: Items` deb yozgan bo'lishi
// mumkin — bu ikkalasi ham amaldagi demo sxemada uchraydi).
func findSchemaFile(fsys fs.FS, folder, name string) (string, error) {
	entries, err := fs.ReadDir(fsys, folder)
	if err != nil {
		return "", fmt.Errorf("papka o'qilmadi: %w", err)
	}
	// Papka röyxatidan, fs.Stat bilan emas: Windows'da u harf kattaligini farqlamaydi va stock.yaml uçun
	// "Stock.yaml" yölini qaytarardi (2026-12-26: oçiq tab va qidiruv boşqa fayl deb hisoblardi).
	for _, ext := range []string{".yaml", ".yml"} {
		for _, e := range entries {
			if !e.IsDir() && e.Name() == name+ext {
				return folder + "/" + e.Name(), nil
			}
		}
	}
	target := strings.ToLower(name)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(path.Ext(e.Name()))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		if strings.ToLower(strings.TrimSuffix(e.Name(), path.Ext(e.Name()))) == target {
			return folder + "/" + e.Name(), nil
		}
	}
	// Fayl nomi obyekt nomiga o'xshamasligi mumkin (stock_by_item.yaml ichida
	// `name: StockByItem`): oxirgi chora — fayllarning `name:` kaliti bo'yicha.
	for _, e := range entries {
		ext := strings.ToLower(path.Ext(e.Name()))
		if e.IsDir() || (ext != ".yaml" && ext != ".yml") {
			continue
		}
		data, err := fs.ReadFile(fsys, folder+"/"+e.Name())
		if err != nil {
			continue
		}
		var head struct {
			Name string `yaml:"name"`
		}
		if yaml.Unmarshal(data, &head) == nil && strings.ToLower(head.Name) == target {
			return folder + "/" + e.Name(), nil
		}
	}
	return "", fmt.Errorf("%s uchun fayl topilmadi (%s papkasida)", name, folder)
}

// findFile — sf ko'rinishida findSchemaFile.
func findFile(sf schemaFiles, folder, name string) (string, error) {
	fsys, err := sf.FS()
	if err != nil {
		return "", err
	}
	return findSchemaFile(fsys, folder, name)
}

// setYAMLForm — schemaDir/<folder> papkasidagi `name`ga mos faylda `form:`
// kalitini (mavjud bo'lsa) yangi qiymatga almashtiradi yoki (mavjud
// bo'lmasa) oxiriga qo'shadi. `payload == nil` — kalit BUTUNLAY o'chiriladi
// (Forma dizayneridan "Formani tozalash"). Tuzilmasi yuborilmagan payload (gapOnly) faqat `form.gap` ni özgartiradi.
// rev - mijoz körgan holat (nil - tekşirilmaydi); yozilgandan keyingi belgilar qaytadi.
func setYAMLForm(sf schemaFiles, folder, name string, payload *formPayload, rev partRevs) (partRevs, error) {
	full, err := findFile(sf, folder, name)
	if err != nil {
		return nil, err
	}
	old, err := sf.Read(full)
	if err != nil {
		return nil, fmt.Errorf("fayl o'qilmadi: %w", err)
	}

	doc, err := parseYAMLMap(old)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", full, err)
	}
	writes := []string{"form", "gap"}
	switch {
	case payload.gapOnly():
		writes = writes[1:]
	case payload != nil && payload.KeepGap:
		writes = writes[:1]
		payload.Gap = nil
		if form, _ := yamlTopValue(doc, "form").(map[string]any); form["gap"] != nil {
			if gap, ok := form["gap"].(int); ok {
				payload.Gap = &gap
			}
		}
	}
	if err := formRevs(doc).check(rev, full, writes...); err != nil {
		return nil, err
	}
	mapping := doc.Content[0]

	// HTML bloklar (form.html, 2026-12-07) dizaynerga tegişli emas - o'zgarişsiz saqlanadi.
	var html *yaml.Node
	if form := yamlValue(mapping, "form"); form != nil && form.Kind == yaml.MappingNode {
		html = yamlValue(form, "html")
	}
	if payload == nil && html != nil {
		payload = &formPayload{Groups: []formGroupPayload{}} // tozalaş: faqat html qoladi
	}
	switch {
	case payload.gapOnly():
		if err := setYAMLFormGap(mapping, payload.Gap); err != nil {
			return nil, err
		}
	case payload == nil:
		setYAMLKey(mapping, "form", nil)
	default:
		valueNode := &yaml.Node{}
		if err := valueNode.Encode(payload); err != nil {
			return nil, fmt.Errorf("forma kodlanmadi: %w", err)
		}
		if html != nil {
			setYAMLKey(valueNode, "html", html)
		}
		setYAMLKey(mapping, "form", valueNode)
	}
	text, err := yamlText(doc)
	if err != nil {
		return nil, fmt.Errorf("YAML yig'ilmadi: %w", err)
	}
	if err := writeSchemaFile(sf, full, text, "forma sxemaga mos emas (o'zgarish bekor qilindi)"); err != nil {
		return nil, err
	}
	return formRevs(doc).only(writes...), nil
}

func (s *Server) handleConfiguratorForm(w http.ResponseWriter, r *http.Request, folder string) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	name := r.PathValue("name")

	var payload *formPayload
	var rev partRevs
	if r.Method == http.MethodPut {
		var p formPayload
		if err := decodeJSON(r, &p); err != nil {
			writeError(w, err)
			return
		}
		payload = &p
		rev = p.Rev
	} else if rev, err = bodyRevs(r); err != nil {
		writeError(w, err)
		return
	}

	rev, err = setYAMLForm(sf, folder, name, payload, rev)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rev":  rev,
		"note": "Forma yozildi va sxema TO'G'RI ekani tekshirildi. Ko'rish uchun ▶ (qayta yuklash) bosing.",
	})
}

// GET /api/v1/configurator/{catalogs|documents}/{name}/form — dizayner uchun
// DISKDAGI joriy holat: butun sxema metadata.LoadDir bilan qayta yuklanadi
// (ishlayotgan serverning s.reg()'i jarayon boshida yuklangan va o'zgarmas —
// saqlangan formani qayta ochganda eski holat chiqib, keyingi saqlash uni
// ustidan yozib yuborardi; brauzerda topilgan haqiqiy nuqson).
func (s *Server) handleConfiguratorFormGet(w http.ResponseWriter, r *http.Request, kind string) {
	sf, err := s.schemaFiles()
	if err != nil {
		writeError(w, err)
		return
	}
	// Fayl sxemadan OLDIN öqiladi: orada saqlansa belgi eskisi bölib qoladi va ustidan yozilmaydi.
	name := r.PathValue("name")
	var rev partRevs
	if rel, err := findObject(sf, kind, name); err == nil {
		if raw, err := sf.Read(rel); err == nil {
			var doc yaml.Node
			if yaml.Unmarshal(raw, &doc) == nil && len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
				rev = formRevs(&doc)
			}
		}
	}
	reg, err := sf.Load()
	if err != nil {
		writeError(w, fmt.Errorf("sxema yuklanmadi: %w", err))
		return
	}
	switch kind {
	case "catalog":
		c, ok := reg.Catalogs[name]
		if !ok {
			writeError(w, fmt.Errorf("%w: Catalog %s", storage.ErrNotFound, name))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rev": rev, "fields": fieldsJSON(c.Attributes), "sections": []any{}, "form": formJSON(c.Form)})
	default:
		d, ok := reg.Documents[name]
		if !ok {
			writeError(w, fmt.Errorf("%w: Document %s", storage.ErrNotFound, name))
			return
		}
		sections := make([]map[string]any, len(d.TabularOrder))
		for i, sec := range d.TabularOrder {
			sections[i] = map[string]any{"name": sec, "synonyms": synJSON(d.SectionSynonyms[sec]), "fields": fieldsJSON(d.TabularSections[sec])}
		}
		// system_fields (2026-12-20): Дата va Номер formada joylanadigan tizim maydonlari (metadata.FormSystemFields).
		writeJSON(w, http.StatusOK, map[string]any{"rev": rev, "fields": fieldsJSON(d.HeaderFields), "system_fields": fieldsJSON(metadata.FormSystemFields(d.Numbering != nil)),
			"sections": sections, "form": formJSON(d.Form)})
	}
}
