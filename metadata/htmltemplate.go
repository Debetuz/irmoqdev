package metadata

import (
	"fmt"
	"html/template"
	"sort"
	"strings"
	"text/template/parse"
)

// Muallif HTML shabloni (2026-12-07, 4b): bosma şaklda `html:` va formada `form.html:` bloklari.
//
// Shablon - Go html/template: har bir qiymat chiqishda kontekstga qarab avtomatik ekranlanadi (matn, atribut,
// URL), shuning uchun ma'lumotdagi `<script>` yoki `"` sahifani buzmaydi. Ma'lumot faqat matn:
//
//	.Title                         - bosma şakl / blok sarlavhasi
//	.Header.<maydon>               - sarlavha maydoni tayyor matn ko'rinişida (son til namunasida, havola nomi bilan)
//	index .Header "customer.tin"   - qo'şimcha qiymat (havola rekviziti, konstanta, summa yozuvda)
//	range .Sections.<qism>         - tabel qismi qatorlari; ichida .<ustun> va .n (tartib raqami)
//
// Maydon nomlari yuklashda shablon daraxti bo'yicha tekşiriladi; bajarilişda yo'q kalit - xato (missingkey=error),
// jim bo'sh qiymat emas. Sahifa brauzerda skriptsiz iframe ichida (sandbox + CSP) ko'rsatiladi.

// MaxHTMLTemplate - shablon matni chegarasi.
const MaxHTMLTemplate = 64 << 10

// HTMLTemplate - tekşirilgan, tayyor shablon.
type HTMLTemplate struct {
	Source string
	T      *template.Template `json:"-"`
	// Extras - `index .Header "..."` bilan so'ralgan qo'şimcha qiymatlar (bajarilişda hisoblanadi).
	Extras []string
}

// htmlScope - shablondagi nomlar uchun ruxsat etilgan to'plamlar.
type htmlScope struct {
	header   map[string]bool
	sections map[string]map[string]bool
	// extra - qo'şimcha qiymat nomini tekşiradi: (ok, xabar); nil - qo'şimcha qiymat yo'q.
	extra func(ph string) (bool, string)
}

// parseHTMLTemplate - shablonni tahlil qiladi va nomlarini tekşiradi. Xatolar el'ga yoziladi; xato bo'lsa nil.
func parseHTMLTemplate(el errorList, path, owner, src string, sc htmlScope) *HTMLTemplate {
	if strings.TrimSpace(src) == "" {
		el.addf(path, "%s: HTML shablon bo'sh", owner)
		return nil
	}
	if len(src) > MaxHTMLTemplate {
		el.addf(path, "%s: HTML shablon %d baytdan katta", owner, MaxHTMLTemplate)
		return nil
	}
	t, err := template.New("html").Option("missingkey=error").Parse(src)
	if err != nil {
		el.addf(path, "%s: HTML shablon: %v", owner, err)
		return nil
	}
	w := &htmlWalker{sc: sc, extras: map[string]bool{}}
	for _, tt := range t.Templates() {
		if tt.Tree != nil && tt.Tree.Root != nil {
			w.list(tt.Tree.Root, "")
		}
	}
	if len(w.errs) > 0 {
		for _, m := range w.errs {
			el.addf(path, "%s: HTML shablon: %s", owner, m)
		}
		return nil
	}
	h := &HTMLTemplate{Source: src, T: t}
	for k := range w.extras {
		h.Extras = append(h.Extras, k)
	}
	sort.Strings(h.Extras)
	return h
}

type htmlWalker struct {
	sc     htmlScope
	errs   []string
	extras map[string]bool
	seen   map[string]bool
}

func (w *htmlWalker) errf(format string, a ...any) {
	m := fmt.Sprintf(format, a...)
	if w.seen == nil {
		w.seen = map[string]bool{}
	}
	if !w.seen[m] {
		w.seen[m] = true
		w.errs = append(w.errs, m)
	}
}

// list - tugunlar ro'yxati; sec - joriy `range .Sections.X` qismi ("" - ildiz).
func (w *htmlWalker) list(l *parse.ListNode, sec string) {
	if l == nil {
		return
	}
	for _, n := range l.Nodes {
		w.node(n, sec)
	}
}

func (w *htmlWalker) node(n parse.Node, sec string) {
	switch n := n.(type) {
	case *parse.ActionNode:
		w.pipe(n.Pipe, sec)
	case *parse.IfNode:
		w.pipe(n.Pipe, sec)
		w.list(n.List, sec)
		w.list(n.ElseList, sec)
	case *parse.WithNode:
		w.pipe(n.Pipe, sec)
		w.list(n.List, sec)
		w.list(n.ElseList, sec)
	case *parse.RangeNode:
		w.pipe(n.Pipe, sec)
		inner := sec
		if s := rangeSection(n.Pipe); s != "" {
			inner = s
		}
		w.list(n.List, inner)
		w.list(n.ElseList, sec)
	case *parse.TemplateNode:
		w.pipe(n.Pipe, sec)
	}
}

// rangeSection - `range .Sections.X` (yoki `range $i, $r := .Sections.X`) bo'lsa X.
func rangeSection(p *parse.PipeNode) string {
	if p == nil || len(p.Cmds) != 1 || len(p.Cmds[0].Args) != 1 {
		return ""
	}
	if f, ok := p.Cmds[0].Args[0].(*parse.FieldNode); ok && len(f.Ident) == 2 && f.Ident[0] == "Sections" {
		return f.Ident[1]
	}
	return ""
}

func (w *htmlWalker) pipe(p *parse.PipeNode, sec string) {
	if p == nil {
		return
	}
	for _, c := range p.Cmds {
		// index .Header "x"
		if len(c.Args) == 3 {
			if id, ok := c.Args[0].(*parse.IdentifierNode); ok && id.Ident == "index" {
				if f, ok := c.Args[1].(*parse.FieldNode); ok && len(f.Ident) == 1 && f.Ident[0] == "Header" {
					if s, ok := c.Args[2].(*parse.StringNode); ok {
						w.headerKey(s.Text, true)
						continue
					}
				}
			}
		}
		for _, a := range c.Args {
			w.arg(a, sec)
		}
	}
}

func (w *htmlWalker) arg(a parse.Node, sec string) {
	switch a := a.(type) {
	case *parse.FieldNode:
		w.field(a.Ident, sec)
	case *parse.VariableNode:
		if len(a.Ident) > 1 && a.Ident[0] == "$" {
			w.field(a.Ident[1:], "")
		}
	case *parse.ChainNode:
		w.arg(a.Node, sec)
	case *parse.PipeNode:
		w.pipe(a, sec)
	}
}

func (w *htmlWalker) field(id []string, sec string) {
	if len(id) == 0 {
		return
	}
	if sec != "" {
		cols := w.sc.sections[sec]
		if id[0] != "n" && !cols[id[0]] {
			w.errf("%q - %s tabel qismida bunday ustun yo'q", id[0], sec)
		}
		return
	}
	switch id[0] {
	case "Title":
	case "Header":
		if len(id) > 1 {
			w.headerKey(id[1], false)
		}
	case "Sections":
		if len(id) > 1 {
			if _, ok := w.sc.sections[id[1]]; !ok {
				w.errf("%q - bunday tabel qismi yo'q", id[1])
			}
		}
	default:
		w.errf("%q - noma'lum nom (Title, Header, Sections ishlating)", id[0])
	}
}

func (w *htmlWalker) headerKey(k string, viaIndex bool) {
	if w.sc.header[k] {
		return
	}
	if viaIndex && w.sc.extra != nil {
		if ok, msg := w.sc.extra(k); ok {
			if msg != "" {
				w.errf("%q: %s", k, msg)
			} else {
				w.extras[k] = true
			}
			return
		}
	}
	w.errf("%q - bunday maydon yo'q", k)
}

// documentHTMLScope - hujjat uchun nomlar: sarlavha maydonlari, number (raqamlash bo'lsa), date, tabel qismlari.
func documentHTMLScope(reg *SchemaRegistry, d *DocumentDef) htmlScope {
	sc := htmlScope{header: map[string]bool{"date": true}, sections: map[string]map[string]bool{}}
	if d.Numbering != nil {
		sc.header["number"] = true
	}
	for _, f := range d.HeaderFields {
		sc.header[f.Name] = true
	}
	for name, fs := range d.TabularSections {
		cols := map[string]bool{}
		for _, f := range fs {
			cols[f.Name] = true
		}
		sc.sections[name] = cols
	}
	sc.extra = func(ph string) (bool, string) { return checkPrintExtra(reg, d, ph) }
	return sc
}

// catalogHTMLScope - ma'lumotnoma uchun: rekvizitlar.
func catalogHTMLScope(c *CatalogDef) htmlScope {
	sc := htmlScope{header: map[string]bool{}, sections: map[string]map[string]bool{}}
	for _, f := range c.Attributes {
		sc.header[f.Name] = true
	}
	return sc
}

// FormHTMLDef - formadagi HTML blok (faqat ko'rsatish; saqlangan yozuv uchun).
type FormHTMLDef struct {
	Name  string
	Title string
	HTML  *HTMLTemplate
	src   string
}

type rawFormHTML struct {
	Name     string `yaml:"name"`
	Title    string `yaml:"title"`
	Template string `yaml:"template"`
}

// linkHTMLTemplates - Link'dan keyin (checkPrintExtra hisoblar rejasi va havolalarni biladi) barcha shablonlarni
// tahlil qiladi.
func linkHTMLTemplates(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		el := el.withFile(fileOf["Document."+name])
		sc := documentHTMLScope(reg, d)
		for i := range d.PrintForms {
			pf := &d.PrintForms[i]
			if pf.htmlSrc == "" {
				continue
			}
			pf.HTML = parseHTMLTemplate(el, "print_forms."+pf.Name+".html", "Document."+d.Name+" bosma şakl "+pf.Name, pf.htmlSrc, sc)
		}
		if d.Form != nil {
			linkFormHTML(el, "Document."+d.Name, d.Form, sc)
		}
	}
	for _, name := range sortedKeys(reg.Catalogs) {
		c := reg.Catalogs[name]
		el := el.withFile(fileOf["Catalog."+name])
		if c.Form != nil {
			linkFormHTML(el, "Catalog."+c.Name, c.Form, catalogHTMLScope(c))
		}
	}
}

func linkFormHTML(el errorList, owner string, f *FormDef, sc htmlScope) {
	for i := range f.HTML {
		b := &f.HTML[i]
		b.HTML = parseHTMLTemplate(el, "form.html."+b.Name, owner+" forma bloki "+b.Name, b.src, sc)
	}
}

// FormHTMLBlock - nomi bo'yicha blok (katta-kichik harf farqlanmaydi).
func (f *FormDef) FormHTMLBlock(name string) *FormHTMLDef {
	if f == nil {
		return nil
	}
	for i := range f.HTML {
		if strings.EqualFold(f.HTML[i].Name, name) {
			return &f.HTML[i]
		}
	}
	return nil
}
