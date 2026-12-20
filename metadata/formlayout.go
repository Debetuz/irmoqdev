package metadata

import (
	"fmt"
	"strings"
)

// Forma muharriri 2 (0.31): `form.layout` - 1C boshqariladigan formasidagi kabi elementlar daraxti. Joylaşuv avtomatik
// (piksel yo'q): guruhlar (vertikal/gorizontal, yiğiladigan), sahifalar, maydonlar (xossalari bilan), tabel qismlari,
// yozuvlar. Faqat taqdimot - storage'ga tegmaydi. Eski `groups`/`sections` işlayveradi; ikkalasi birga - xato.
// Formada joylanmagan maydon va tabel qismi yo'qolmaydi (UI oxirida çizadi).

// FormItem — daraxt elementi. Kind: group | pages | page | field | section | label.
type FormItem struct {
	Kind     string
	Name     string // guruh/sahifa nomi; maydon yoki tabel qismi nomi; label - bo'ş
	Title    string
	Synonyms LocalizedString
	Items    []FormItem

	// group
	Direction   string // vertical (standart) | horizontal
	Columns     int    // vertikal guruhda yorliq+maydon juftlari ustunlari, 1..4
	Collapsible bool
	Collapsed   bool
	HideTitle   bool

	// field
	Width         int // belgilarda, 0 - avtomatik
	Multiline     int // qatorlar soni (faqat matn maydoni), 0 - bitta qator
	ReadOnly      bool
	Hidden        bool
	Hint          string
	TitlePosition string // left (standart) | top | none
	View          string // input (standart) | label | radio - FieldViews
	Stretch       bool   // gorizontal guruhda qatorning qolgan joyini egallaydi (1C "Растягивать по горизонтали")

	// section
	SectionColumns []string

	// label
	Text  string
	Style string // text (standart) | note | header
}

type rawFormItem struct {
	Group   string `yaml:"group"`
	Pages   string `yaml:"pages"`
	Page    string `yaml:"page"`
	Field   string `yaml:"field"`
	Section string `yaml:"section"`
	Label   string `yaml:"label"`

	Title         string            `yaml:"title"`
	Synonyms      map[string]string `yaml:"synonyms"`
	Direction     string            `yaml:"direction"`
	Columns       []string          `yaml:"columns"` // section: ustunlar tartibi
	Cols          int               `yaml:"cols"`    // group: ustunlar soni
	Collapsible   bool              `yaml:"collapsible"`
	Collapsed     bool              `yaml:"collapsed"`
	HideTitle     bool              `yaml:"hide_title"`
	Width         int               `yaml:"width"`
	Multiline     int               `yaml:"multiline"`
	ReadOnly      bool              `yaml:"readonly"`
	Hidden        bool              `yaml:"hidden"`
	Hint          string            `yaml:"hint"`
	TitlePosition string            `yaml:"title_position"`
	View          string            `yaml:"view"`
	Stretch       bool              `yaml:"stretch"`
	Style         string            `yaml:"style"`
	Items         []rawFormItem     `yaml:"items"`
}

const maxFormDepth = 8

// Maydon körinişi (`view:`, 2026-12-20; 1C "Вид" - Поле ввода / Поле надписи / Поле переключателя). Faqat taqdimot:
// input - turga mos kiritiş elementi (standart); label - oddiy matn, doim faqat öqiş (readonly'dan farqi: öçirilgan
// kiritiş maydoni emas); radio - enum va bool uçun radio tugmalar.
const (
	FieldViewInput = "input"
	FieldViewLabel = "label"
	FieldViewRadio = "radio"
)

// FieldViews - ruxsat etilgan körinişlar tartibi (Konfigurator röyxati ham şu tartibda).
var FieldViews = []string{FieldViewInput, FieldViewLabel, FieldViewRadio}

// FieldViewAllowed - körinişni maydon turiga qöllaş mumkinmi (radio - faqat enum va bool).
func FieldViewAllowed(view string, f FieldDef) bool {
	switch view {
	case FieldViewInput, FieldViewLabel:
		return true
	case FieldViewRadio:
		return f.Type == TypeEnum || f.Type == TypeBool
	}
	return false
}

type layoutCtx struct {
	el       errorList
	who      string
	header   map[string]FieldDef
	sys      map[string]FieldDef // tizim maydonlari (hujjat: date, number) - FormSystemFields
	sections map[string][]FieldDef
	names    map[string]bool
	fields   map[string]bool
	secs     map[string]bool
}

// FormSystemFields - formada oddiy maydon kabi joylanadigan tizim maydonlari (2026-12-20, 1C'dagi "Дата" va
// "Номер" form elementlari): hujjatda `date` (doim bor) va `number` (faqat `numbering:` bölsa). Ular sarlavha
// maydoni emas - jadvalning tizim ustuni; layout'da bölmasa UI ularni avvalgidek tepada çizadi.
func FormSystemFields(numbered bool) []FieldDef {
	out := []FieldDef{{Name: DocumentDateColumn, Type: TypeTimestamp}}
	if numbered {
		out = append(out, FieldDef{Name: "number", Type: TypeString})
	}
	return out
}

func parseFormLayout(el errorList, objKind, objName string, raw []rawFormItem, headerFields []FieldDef, tabular map[string][]FieldDef, sys []FieldDef) []FormItem {
	c := &layoutCtx{el: el, who: objKind + "." + objName, header: map[string]FieldDef{}, sys: map[string]FieldDef{}, sections: tabular,
		names: map[string]bool{}, fields: map[string]bool{}, secs: map[string]bool{}}
	for _, f := range headerFields {
		c.header[f.Name] = f
	}
	for _, f := range sys {
		if _, clash := c.header[f.Name]; !clash {
			c.sys[f.Name] = f
		}
	}
	return c.items("form.layout", raw, "", 1)
}

func (c *layoutCtx) items(p string, raw []rawFormItem, parent string, depth int) []FormItem {
	if depth > maxFormDepth {
		c.el.addf(p, "%s: forma daraxti %d darajadan çuqur", c.who, maxFormDepth)
		return nil
	}
	var out []FormItem
	for i, r := range raw {
		ip := fmt.Sprintf("%s[%d]", p, i)
		it, ok := c.item(ip, r, parent, depth)
		if ok {
			out = append(out, it)
		}
	}
	return out
}

func (c *layoutCtx) item(p string, r rawFormItem, parent string, depth int) (FormItem, bool) {
	kinds := map[string]string{"group": r.Group, "pages": r.Pages, "page": r.Page, "field": r.Field, "section": r.Section, "label": r.Label}
	var kind, name string
	n := 0
	for _, k := range []string{"group", "pages", "page", "field", "section", "label"} {
		if kinds[k] != "" {
			kind, name = k, kinds[k]
			n++
		}
	}
	if n != 1 {
		c.el.addf(p, "%s: element turi bitta bo'lsin (group, pages, page, field, section yoki label)", c.who)
		return FormItem{}, false
	}
	it := FormItem{Kind: kind, Name: name, Title: r.Title, Synonyms: parseSynonyms(c.el, p+".synonyms", c.who, r.Synonyms)}
	if kind == "label" {
		it.Name, it.Text = "", r.Label
	}
	if (kind == "page") != (parent == "pages") {
		c.el.addf(p, "%s: page faqat pages içida, pages içida faqat page", c.who)
	}
	own := map[string]bool{"group": true, "pages": true, "page": true}
	if own[kind] {
		if !identRe.MatchString(name) {
			c.el.addf(p, "%s: %s nomi %q - lotin harf, raqam, _", c.who, kind, name)
		} else if c.names[strings.ToLower(name)] {
			c.el.addf(p, "%s: forma elementi nomi %q takrorlangan", c.who, name)
		}
		c.names[strings.ToLower(name)] = true
	}
	if !own[kind] && len(r.Items) > 0 {
		c.el.addf(p+".items", "%s: %s içida element bo'lmaydi", c.who, kind)
	}
	if kind != "group" && (r.Direction != "" || r.Cols != 0 || r.Collapsible || r.Collapsed || r.HideTitle) {
		c.el.addf(p, "%s: direction, cols, collapsible, collapsed, hide_title faqat group'da", c.who)
	}
	if kind != "field" && (r.Width != 0 || r.Multiline != 0 || r.ReadOnly || r.Hidden || r.Hint != "" || r.TitlePosition != "" || r.View != "" || r.Stretch) {
		c.el.addf(p, "%s: width, multiline, readonly, hidden, hint, title_position, view, stretch faqat field'da", c.who)
	}
	if kind != "section" && len(r.Columns) > 0 {
		c.el.addf(p+".columns", "%s: columns (ustunlar tartibi) faqat section'da", c.who)
	}
	if kind != "label" && r.Style != "" {
		c.el.addf(p+".style", "%s: style faqat label'da", c.who)
	}
	switch kind {
	case "group":
		it.Direction, it.Columns, it.Collapsible, it.Collapsed, it.HideTitle = r.Direction, r.Cols, r.Collapsible, r.Collapsed, r.HideTitle
		if it.Direction == "" {
			it.Direction = "vertical"
		}
		if it.Direction != "vertical" && it.Direction != "horizontal" {
			c.el.addf(p+".direction", "%s: direction %q (vertical yoki horizontal)", c.who, r.Direction)
		}
		if it.Columns == 0 {
			it.Columns = 1
		}
		if it.Columns < 1 || it.Columns > maxFormGroupColumns {
			c.el.addf(p+".cols", "%s: cols %d - 1..%d", c.who, r.Cols, maxFormGroupColumns)
		}
		if it.Collapsed && !it.Collapsible {
			c.el.addf(p+".collapsed", "%s: collapsed faqat collapsible guruhda", c.who)
		}
	case "pages":
		if len(r.Items) == 0 {
			c.el.addf(p+".items", "%s: pages'da kamida bitta page", c.who)
		}
	case "field":
		f, ok := c.header[name]
		sysField := false
		if !ok {
			f, ok = c.sys[name]
			sysField = ok
		}
		switch {
		case !ok:
			c.el.addf(p, "%s: %q - bunday sarlavha maydoni yo'q", c.who, name)
			return it, false
		case c.fields[name]:
			c.el.addf(p, "%s: %q maydoni formada takrorlangan", c.who, name)
		}
		c.fields[name] = true
		it.Width, it.Multiline, it.ReadOnly, it.Hidden, it.Hint, it.TitlePosition = r.Width, r.Multiline, r.ReadOnly, r.Hidden, r.Hint, r.TitlePosition
		it.Stretch = r.Stretch
		if it.Stretch && parent != "hgroup" {
			c.el.addf(p+".stretch", "%s: %q stretch faqat gorizontal guruh içidagi maydonda", c.who, name)
		}
		if it.Width < 0 || it.Width > 200 {
			c.el.addf(p+".width", "%s: width %d - 0..200 belgi", c.who, r.Width)
		}
		if it.Multiline != 0 && (f.Type != TypeString || it.Multiline < 2 || it.Multiline > 30) {
			c.el.addf(p+".multiline", "%s: multiline faqat matn maydonida, 2..30 qator", c.who)
		}
		if tp := it.TitlePosition; tp != "" && tp != "left" && tp != "top" && tp != "none" {
			c.el.addf(p+".title_position", "%s: title_position %q (left, top, none)", c.who, tp)
		}
		it.View = r.View
		if it.View == "" {
			it.View = FieldViewInput
		}
		switch {
		case it.View != FieldViewInput && it.View != FieldViewLabel && it.View != FieldViewRadio:
			c.el.addf(p+".view", "%s: %q view %q (input, label yoki radio)", c.who, name, r.View)
		case !FieldViewAllowed(it.View, f):
			c.el.addf(p+".view", "%s: %q view radio faqat enum va bool maydonda (turi %s)", c.who, name, f.Type)
		}
		if it.View == FieldViewLabel && it.ReadOnly {
			c.el.addf(p+".readonly", "%s: %q view label doim faqat öqiş uçun - readonly ortiqça", c.who, name)
		}
		if it.View != FieldViewInput && it.Multiline != 0 {
			c.el.addf(p+".multiline", "%s: %q multiline faqat view input'da", c.who, name)
		}
		if sysField && it.Multiline != 0 {
			c.el.addf(p+".multiline", "%s: %q tizim maydoni - multiline bo'lmaydi", c.who, name)
		}
		// Tizim maydoni qiymatsiz qolmaydi (sana berilmasa - joriy vaqt, raqamni dastur beradi), şuning uçun yaşiriş va
		// faqat öqiş saqlaşni buzmaydi.
		if !sysField && (it.Hidden || it.ReadOnly || it.View == FieldViewLabel) && !f.Optional && f.Formula == nil && f.DefaultConstant == "" && f.Type != TypeBool {
			c.el.addf(p, "%s: %q majburiy maydon - formada yaşirib, faqat öqiş yoki matn (view label) qilib bo'lmaydi (saqlaş buziladi)", c.who, name)
		}
	case "section":
		cols, ok := c.sections[name]
		switch {
		case !ok:
			c.el.addf(p, "%s: %q - bunday tabel qismi yo'q", c.who, name)
			return it, false
		case c.secs[name]:
			c.el.addf(p, "%s: %q tabel qismi formada takrorlangan", c.who, name)
		}
		c.secs[name] = true
		set := map[string]bool{}
		for _, f := range cols {
			set[f.Name] = true
		}
		seen := map[string]bool{}
		for _, col := range r.Columns {
			if !set[col] || seen[col] {
				c.el.addf(p+".columns", "%s: %s ustuni %q yo'q yoki takrorlangan", c.who, name, col)
			}
			seen[col] = true
		}
		it.SectionColumns = r.Columns
	case "label":
		it.Style = r.Style
		if it.Style != "" && it.Style != "text" && it.Style != "note" && it.Style != "header" {
			c.el.addf(p+".style", "%s: style %q (text, note, header)", c.who, r.Style)
		}
	}
	if own[kind] {
		inner := kind
		if kind == "group" && it.Direction == "horizontal" {
			inner = "hgroup" // stretch tekşiruvi uçun
		}
		it.Items = c.items(p+".items", r.Items, inner, depth+1)
	}
	return it, true
}
