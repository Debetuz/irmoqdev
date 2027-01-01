package metadata

import (
	"fmt"
	"regexp"
	"strings"
)

// PrintFormDef — hujjatning bosma shakli (2026-09-18, 1C "Печатная форма"
// tengdoshi, eng kichik skop). Sof taqdimot: bazaga ta'sir qilmaydi; UI
// hujjatni A4 ko'rinishida chizadi va brauzerning chop etish/"PDF sifatida
// saqlash"i ishlatiladi (yangi Go kutubxonasi kerak emas). HTML shablon
// ATAYLAB yo'q — sxema muallifidan kelgan HTML'ni sahifaga qo'yish XSS
// yuzasi bo'lardi; o'rniga tuzilma: sarlavha matni, maydonlar, tabel qismlari.
//
// Hozircha YO'Q: sahifa o'lchami/yo'nalishi sozlamasi, logotip, ustun
// kengliklari, server tomonida PDF.
type PrintFormDef struct {
	Name  string
	Title string
	// Heading — bosma sarlavha, `{maydon}` o'rinbosarlari bilan (sarlavha
	// maydonlari va — raqamlash bo'lsa — `{number}`). Bo'sh bo'lsa Title.
	Heading string
	// Fields — chop etiladigan sarlavha maydonlari (tartib bilan). Bo'sh —
	// hammasi.
	Fields []string
	// Sections — chop etiladigan tabel qismlari. Bo'sh — hammasi.
	Sections []string
	// Footer — quyi matn (masalan imzo qatori), `{maydon}` o'rinbosarlari
	// bilan.
	Footer string
	// Translations — til belgisi -> matnlar (2026-12-01); UI joriy til tarjimasini,
	// bo'lmasa asosiy matnni oladi.
	Translations map[string]PrintText
	// Totals — tabel qismi ostida yig'iladigan son ustunlar ("Jami" qatori).
	Totals []string
	// Template — Excel blank (B30): sxema ichidagi nisbiy .xlsx yo'l; bo'sh - yo'q. TemplateData - fayl
	// mazmuni (yuklashda o'qiladi va o'rinbosarlari tekshiriladi; server FS'ga murojaat qilmaydi).
	Template     string
	TemplateData []byte `json:"-"`
	// Layout — tuzilmali maket (2026-12-07, printlayout.go): sahifa, ustunlar, sohalar; HTML va PDF.
	Layout *LayoutDef
	// HTML — muallif HTML shabloni (2026-12-07, htmltemplate.go); Layout bilan birga bo'lmaydi.
	HTML    *HTMLTemplate
	htmlSrc string
}

type rawPrintForm struct {
	Name     string   `yaml:"name"`
	Title    string   `yaml:"title"`
	Heading  string   `yaml:"heading"`
	Fields   []string `yaml:"fields"`
	Sections []string `yaml:"sections"`
	Footer   string   `yaml:"footer"`
	// 2026-12-01: tillar bo'yicha matnlar va jami qatori.
	Translations map[string]PrintText `yaml:"translations"`
	Totals       []string             `yaml:"totals"`
	Template     string               `yaml:"template"` // B30: Excel blank (.xlsx)
	Layout       *rawLayout           `yaml:"layout"`   // 2026-12-07: tuzilmali maket
	HTML         string               `yaml:"html"`     // 2026-12-07: muallif HTML shabloni
}

// PrintText — bosma shakl matnlari bitta tilda (bo'sh maydon — asosiy matn ishlatiladi).
type PrintText struct {
	Title   string `yaml:"title" json:"title,omitempty"`
	Heading string `yaml:"heading" json:"heading,omitempty"`
	Footer  string `yaml:"footer" json:"footer,omitempty"`
}

var printPlaceholderRe = regexp.MustCompile(`\{([^{}]*)\}`)

// parsePrintForms — `print_forms:` bo'limi. Barcha nomlar shu obyektning
// o'z maydonlari/tabel qismlariga tekshiriladi (cross-kind Link kerak emas).
func parsePrintForms(el errorList, o *PrintOwner, raw []rawPrintForm) []PrintFormDef {
	if len(raw) == 0 {
		return nil
	}
	headerSet := map[string]bool{}
	for _, f := range o.Fields {
		headerSet[f.Name] = true
	}
	seenName := map[string]bool{}
	var out []PrintFormDef
	for i, rp := range raw {
		p := fmt.Sprintf("print_forms[%d]", i)
		if !checkObjectName(el, p+".name", o.Label+" print_forms", rp.Name) {
			continue
		}
		if seenName[rp.Name] {
			el.addf(p+".name", "%s: bosma shakl %q takrorlangan", o.Label, rp.Name)
			continue
		}
		seenName[rp.Name] = true
		pf := PrintFormDef{Name: rp.Name, Title: rp.Title, Heading: rp.Heading, Fields: rp.Fields, Sections: rp.Sections, Footer: rp.Footer,
			Translations: rp.Translations, Totals: rp.Totals, Template: rp.Template}
		pf.Layout = parseLayout(el, p+".layout", o.Label+" bosma shakl "+rp.Name, rp.Layout)
		pf.htmlSrc = rp.HTML
		if rp.HTML != "" && (rp.Layout != nil || rp.Template != "") {
			el.addf(p+".html", "%s bosma şakl %s: html layout va template bilan birga ishlatilmaydi", o.Label, rp.Name)
			pf.htmlSrc = ""
		}
		if t := rp.Template; t != "" && (!schemaAssetPath(t) || !strings.HasSuffix(strings.ToLower(t), ".xlsx")) {
			el.addf(p+".template", "%s: bosma shakl %s: template %q - sxema ichidagi nisbiy .xlsx yo'l bo'lishi kerak", o.Label, rp.Name, t)
			pf.Template = ""
		}
		for j, n := range rp.Totals {
			ok := false
			for _, fs := range o.Sections {
				for _, f := range fs {
					ok = ok || (f.Name == n && f.Type.IsNumeric())
				}
			}
			if !ok {
				el.addf(fmt.Sprintf("%s.totals[%d]", p, j), "%s: bosma shakl %s: %q tabel qismining son ustuni emas", o.Label, rp.Name, n)
			}
		}
		for lang := range rp.Translations {
			if !synonymLangRe.MatchString(lang) {
				el.addf(p+".translations."+lang, "%s: bosma shakl %s: noto'g'ri til belgisi %q", o.Label, rp.Name, lang)
			}
		}
		if pf.Title == "" {
			pf.Title = rp.Name
		}

		seen := map[string]bool{}
		for j, n := range rp.Fields {
			switch {
			case !headerSet[n]:
				el.addf(fmt.Sprintf("%s.fields[%d]", p, j), "%s: bosma shakl %s: %q sarlavha maydoni emas", o.Label, rp.Name, n)
			case seen[n]:
				el.addf(fmt.Sprintf("%s.fields[%d]", p, j), "%s: bosma shakl %s: %q takrorlangan", o.Label, rp.Name, n)
			}
			seen[n] = true
		}
		seen = map[string]bool{}
		for j, n := range rp.Sections {
			switch {
			case o.Sections[n] == nil:
				el.addf(fmt.Sprintf("%s.sections[%d]", p, j), "%s: bosma shakl %s: %q tabel qismi yo'q", o.Label, rp.Name, n)
			case seen[n]:
				el.addf(fmt.Sprintf("%s.sections[%d]", p, j), "%s: bosma shakl %s: %q takrorlangan", o.Label, rp.Name, n)
			}
			seen[n] = true
		}
		tpls := []struct{ path, text string }{{p + ".heading", rp.Heading}, {p + ".footer", rp.Footer}}
		for lang, tr := range rp.Translations {
			tpls = append(tpls, struct{ path, text string }{p + ".translations." + lang + ".heading", tr.Heading}, struct{ path, text string }{p + ".translations." + lang + ".footer", tr.Footer})
		}
		for _, tpl := range tpls {
			for _, m := range printPlaceholderRe.FindAllStringSubmatch(tpl.text, -1) {
				n := m[1]
				if strings.HasPrefix(n, "const.") || strings.HasPrefix(n, "words:") || strings.Contains(n, ".") { // sum: ham
					continue // kengaytirilgan o'rinbosar - link bosqichida (printextra.go)
				}
				if !headerSet[n] && !(o.Numbered && n == "number") && !(o.Dated && n == DocumentDateColumn) {
					el.addf(tpl.path, "%s: bosma shakl %s: o'rinbosar {%s} — bunday sarlavha maydoni yo'q", o.Label, rp.Name, n)
				}
			}
		}
		out = append(out, pf)
	}
	return out
}

// loadPrintTemplate - Excel blanklarni (B30) o'qiydi va o'rinbosarlarini hujjat maydonlariga tekshiradi:
// {maydon} - sarlavha maydoni; {number} - raqamlash bo'lsa; {today}; {bo'lim.maydon} va {bo'lim.#} - tabel
// qismi; {sum:bo'lim.maydon} - tabel qismining son ustuni yig'indisi; {const:nom} - konstanta (matn yoki son).
func loadPrintTemplate(el errorList, reg *SchemaRegistry, o *PrintOwner, pf *PrintFormDef, read func(string) ([]byte, error), placeholders func([]byte) ([]string, error)) {
	loadLayoutImages(el, o, pf, read)
	if pf.Template == "" {
		return
	}
	data, err := read(pf.Template)
	if err != nil {
		el.addf("print_forms", "%s: bosma shakl %s: template fayli topilmadi: %s", o.Label, pf.Name, pf.Template)
		return
	}
	phs, err := placeholders(data)
	if err != nil {
		el.addf("print_forms", "%s: bosma shakl %s: template %s o'qilmadi: %v", o.Label, pf.Name, pf.Template, err)
		return
	}
	for _, ph := range phs {
		if msg := TemplatePlaceholderError(reg, o, ph); msg != "" {
			el.addf("print_forms", "%s: bosma shakl %s (%s): {%s} - %s", o.Label, pf.Name, pf.Template, ph, msg)
		}
	}
	pf.TemplateData = data
}

// loadPrintTemplates - barça obyektlarning blanklari.
func loadPrintTemplates(el errorList, reg *SchemaRegistry, fileOf map[string]string, read func(string) ([]byte, error), placeholders func([]byte) ([]string, error)) {
	for _, o := range printOwners(reg) {
		for i := range o.Forms { // Forms - obyektdagi röyxatning özi (nusxa emas)
			loadPrintTemplate(el.withFile(fileOf[o.Label]), reg, o, &o.Forms[i], read, placeholders)
		}
	}
}

// TemplatePlaceholderError - Excel blankdagi örinbosarning xatosi; "" - töğri.
func TemplatePlaceholderError(reg *SchemaRegistry, o *PrintOwner, ph string) string {
	// {const:<nom>} - konstanta qiymati (api/print_xlsx.go): sotuvçi nomi şablonda qotirilmasin.
	if name, isConst := strings.CutPrefix(ph, "const:"); isConst {
		for _, c := range reg.Constants {
			if c.Field.Name == name {
				return ""
			}
		}
		return "bunday konstanta yo'q"
	}
	if handled, msg := checkPrintExtra(reg, o, ph); handled {
		return msg
	}
	return checkTemplatePlaceholder(o, ph)
}

func checkTemplatePlaceholder(o *PrintOwner, ph string) string {
	switch {
	case ph == "today", o.Dated && ph == DocumentDateColumn: // {date} - hujjat sanasi (2026-12-06)
		return ""
	case ph == "number" && o.Numbered:
		return ""
	case strings.HasPrefix(ph, "sum:"):
		sec, f, ok := strings.Cut(strings.TrimPrefix(ph, "sum:"), ".")
		if !ok {
			return "{sum:bo'lim.maydon} ko'rinishida bo'lishi kerak"
		}
		fd, found := o.sectionField(sec, f)
		if !found {
			return fmt.Sprintf("%q tabel qismida %q maydoni yo'q", sec, f)
		}
		if !fd.Type.IsNumeric() {
			return "faqat son ustun yig'iladi"
		}
		return ""
	case strings.Contains(ph, "."):
		sec, f, _ := strings.Cut(ph, ".")
		if f == "#" {
			if _, ok := o.Sections[sec]; !ok {
				return fmt.Sprintf("%q tabel qismi yo'q", sec)
			}
			return ""
		}
		if _, found := o.sectionField(sec, f); !found {
			return fmt.Sprintf("%q tabel qismida %q maydoni yo'q", sec, f)
		}
		return ""
	}
	if _, ok := findField(o.Fields, ph); !ok {
		if ph == "number" {
			return "raqamlash yo'q"
		}
		return "bunday sarlavha maydoni yo'q"
	}
	return ""
}
