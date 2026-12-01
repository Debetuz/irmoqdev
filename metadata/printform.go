package metadata

import (
	"fmt"
	"regexp"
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
}

// PrintText — bosma shakl matnlari bitta tilda (bo'sh maydon — asosiy matn ishlatiladi).
type PrintText struct {
	Title   string `yaml:"title" json:"title,omitempty"`
	Heading string `yaml:"heading" json:"heading,omitempty"`
	Footer  string `yaml:"footer" json:"footer,omitempty"`
}

var printPlaceholderRe = regexp.MustCompile(`\{([^{}]*)\}`)

// parsePrintForms — `print_forms:` bo'limi. Barcha nomlar shu hujjatning
// o'z maydonlari/tabel qismlariga tekshiriladi (cross-kind Link kerak emas).
func parsePrintForms(el errorList, docName string, raw []rawPrintForm, header []FieldDef, sections map[string][]FieldDef, numbered bool) []PrintFormDef {
	if len(raw) == 0 {
		return nil
	}
	headerSet := map[string]bool{}
	for _, f := range header {
		headerSet[f.Name] = true
	}
	seenName := map[string]bool{}
	var out []PrintFormDef
	for i, rp := range raw {
		p := fmt.Sprintf("print_forms[%d]", i)
		if !checkObjectName(el, p+".name", "Document."+docName+" print_forms", rp.Name) {
			continue
		}
		if seenName[rp.Name] {
			el.addf(p+".name", "Document.%s: bosma shakl %q takrorlangan", docName, rp.Name)
			continue
		}
		seenName[rp.Name] = true
		pf := PrintFormDef{Name: rp.Name, Title: rp.Title, Heading: rp.Heading, Fields: rp.Fields, Sections: rp.Sections, Footer: rp.Footer,
			Translations: rp.Translations, Totals: rp.Totals}
		for j, n := range rp.Totals {
			ok := false
			for _, fs := range sections {
				for _, f := range fs {
					ok = ok || (f.Name == n && f.Type.IsNumeric())
				}
			}
			if !ok {
				el.addf(fmt.Sprintf("%s.totals[%d]", p, j), "Document.%s: bosma shakl %s: %q tabel qismining son ustuni emas", docName, rp.Name, n)
			}
		}
		for lang := range rp.Translations {
			if !synonymLangRe.MatchString(lang) {
				el.addf(p+".translations."+lang, "Document.%s: bosma shakl %s: noto'g'ri til belgisi %q", docName, rp.Name, lang)
			}
		}
		if pf.Title == "" {
			pf.Title = rp.Name
		}

		seen := map[string]bool{}
		for j, n := range rp.Fields {
			switch {
			case !headerSet[n]:
				el.addf(fmt.Sprintf("%s.fields[%d]", p, j), "Document.%s: bosma shakl %s: %q sarlavha maydoni emas", docName, rp.Name, n)
			case seen[n]:
				el.addf(fmt.Sprintf("%s.fields[%d]", p, j), "Document.%s: bosma shakl %s: %q takrorlangan", docName, rp.Name, n)
			}
			seen[n] = true
		}
		seen = map[string]bool{}
		for j, n := range rp.Sections {
			switch {
			case sections[n] == nil:
				el.addf(fmt.Sprintf("%s.sections[%d]", p, j), "Document.%s: bosma shakl %s: %q tabel qismi yo'q", docName, rp.Name, n)
			case seen[n]:
				el.addf(fmt.Sprintf("%s.sections[%d]", p, j), "Document.%s: bosma shakl %s: %q takrorlangan", docName, rp.Name, n)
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
				if !headerSet[n] && !(numbered && n == "number") {
					el.addf(tpl.path, "Document.%s: bosma shakl %s: o'rinbosar {%s} — bunday sarlavha maydoni yo'q", docName, rp.Name, n)
				}
			}
		}
		out = append(out, pf)
	}
	return out
}
