package metadata

import (
	"bytes"
	"fmt"
	"maps"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/Debetuz/irmoqdev/internal/xlsx"
)

// PrintOwner - bosma şakl egasi: maydonlari va jadval qismlari örinbosarlar uçun yetarli. Hujjat ham, maʼlumotnoma ham şu
// köriniş orqali tekşiriladi va çop etiladi.
type PrintOwner struct {
	Group    string // PermDocuments yoki PermCatalogs
	Label    string // "Document.Sale"
	Name     string
	Fields   []FieldDef
	Sections map[string][]FieldDef
	Numbered bool // {number}
	Dated    bool // {date}
	Forms    []PrintFormDef
}

// PrintOwner - hujjat bosma şakl egasi sifatida.
func (d *DocumentDef) PrintOwner() *PrintOwner {
	return &PrintOwner{Group: PermDocuments, Label: "Document." + d.Name, Name: d.Name, Fields: d.HeaderFields, Sections: d.TabularSections,
		Numbered: d.Numbering != nil, Dated: true, Forms: d.PrintForms}
}

// PrintOwner - maʼlumotnoma bosma şakl egasi sifatida (O110): raqam, sana va jadval qismlari yöq.
func (c *CatalogDef) PrintOwner() *PrintOwner {
	return &PrintOwner{Group: PermCatalogs, Label: "Catalog." + c.Name, Name: c.Name, Fields: c.Attributes, Forms: c.PrintForms}
}

// printOwners - bosma şakli bölişi mumkin bölgan hamma obyektlar (barqaror tartibda).
func printOwners(reg *SchemaRegistry) []*PrintOwner {
	var out []*PrintOwner
	for _, name := range sortedKeys(reg.Documents) {
		out = append(out, reg.Documents[name].PrintOwner())
	}
	for _, name := range sortedKeys(reg.Catalogs) {
		out = append(out, reg.Catalogs[name].PrintOwner())
	}
	return out
}

// Form - nomi böyiça bosma şakl (nil - yöq).
func (o *PrintOwner) Form(name string) *PrintFormDef {
	for i := range o.Forms {
		if o.Forms[i].Name == name {
			return &o.Forms[i]
		}
	}
	return nil
}

// SamePrintFiles - bosma şakllarning blank va rasm fayllari bir xilmi. Ular sxema versiyasiga kirmaydi: versiyasi teng ikki
// sxema fayl mazmuni bilan farq qilişi mumkin.
func SamePrintFiles(a, b *SchemaRegistry) bool {
	x, y := printOwners(a), printOwners(b)
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if !slices.EqualFunc(x[i].Forms, y[i].Forms, func(p, q PrintFormDef) bool {
			return bytes.Equal(p.TemplateData, q.TemplateData) && (p.Layout == nil) == (q.Layout == nil) &&
				(p.Layout == nil || maps.EqualFunc(p.Layout.Images, q.Layout.Images, bytes.Equal))
		}) {
			return false
		}
	}
	return true
}

func (o *PrintOwner) sectionField(sec, f string) (FieldDef, bool) {
	return findField(o.Sections[sec], f)
}

// linkPrintForm - bitta şaklning cross-kind tekşiruvlari (Link'dan keyin): maket, kengaytirilgan örinbosarlar, HTML şablon.
func linkPrintForm(el errorList, reg *SchemaRegistry, o *PrintOwner, pf *PrintFormDef) {
	for _, msg := range checkLayoutDoc(reg, o, pf) {
		el.addf("print_forms", "%s: bosma shakl %s maketi: %s", o.Label, pf.Name, msg)
	}
	texts := []string{pf.Heading, pf.Footer}
	for _, tr := range pf.Translations {
		texts = append(texts, tr.Heading, tr.Footer)
	}
	for _, text := range texts {
		for _, m := range printPlaceholderRe.FindAllStringSubmatch(text, -1) {
			handled, msg := checkPrintExtra(reg, o, m[1])
			if !handled && dotted(m[1]) {
				msg = "sarlavhada tabel qismi ustuni bo'lmaydi (havola yo'li, const. yoki words: kutilgan)"
			}
			if msg != "" {
				el.addf("print_forms", "%s: bosma shakl %s: {%s} - %s", o.Label, pf.Name, m[1], msg)
			}
		}
	}
	if pf.htmlSrc != "" {
		pf.HTML = parseHTMLTemplate(el, "print_forms."+pf.Name+".html", o.Label+" bosma şakl "+pf.Name, pf.htmlSrc, printHTMLScope(reg, o))
	}
}

// ParsePrintForm - saqlanmagan bosma şakl (Konfigurator «Köriş» tugmasi): src - YAML'dagi şaklning özi, tekşiruvlar sxema
// yuklangandagidek. read - Excel blank fayli (sxema papkasidan).
func ParsePrintForm(reg *SchemaRegistry, o *PrintOwner, src any, read func(string) ([]byte, error)) (*PrintFormDef, error) {
	text, err := yaml.Marshal([]any{src})
	if err != nil {
		return nil, err
	}
	var raw []rawPrintForm
	dec := yaml.NewDecoder(bytes.NewReader(text))
	dec.KnownFields(true)
	if err := dec.Decode(&raw); err != nil {
		return nil, SchemaErrors{{Path: "print_forms", Msg: err.Error()}}
	}
	var errs SchemaErrors
	el := errorList{errs: &errs}
	forms := parsePrintForms(el, o, raw)
	if len(errs) == 0 && len(forms) == 1 {
		linkPrintForm(el, reg, o, &forms[0])
		loadPrintTemplate(el, reg, o, &forms[0], read, xlsx.Placeholders)
	}
	if len(errs) > 0 {
		return nil, sortErrors(errs)
	}
	if len(forms) != 1 {
		return nil, fmt.Errorf("%s: bosma şakl öqilmadi", o.Label)
	}
	return &forms[0], nil
}
