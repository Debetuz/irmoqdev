package metadata

// Bosma shaklning kengaytirilgan o'rinbosarlari (2026-12-07, P2):
//
//	{customer.tin}          - sarlavhadagi havola bo'ylab ma'lumotnoma rekviziti (bir necha pog'ona: {customer.bank.title})
//	{const.company_name}    - konstanta
//	{words:total}           - son sarlavha maydoni so'z bilan (summa, standart valyuta UZS)
//	{words:sum:rows.amount} - tabel qismi ustuni yig'indisi so'z bilan
//	{words:total:USD}       - valyuta bilan (UZS, USD, RUB)
//	{words:total:cash_account.currency.code} - valyuta kodi havola yo'lidan (böş bölsa UZS)
//
// Qiymatni server hisoblaydi (GET .../print-values, Excel blank), ruxsat va yashirin maydonlarni hisobga olib.

import (
	"fmt"
	"strings"
)

// PrintExtra — kengaytirilgan o'rinbosar.
type PrintExtra struct {
	Kind     string   // "ref", "const", "words"
	Path     []string // ref: [sarlavha maydoni, rekvizit, ...]; const: [nom]
	Field    string   // words: sarlavha maydoni yoki ""
	Section  string   // words: sum:<Section>.<Field>
	Currency string   // words
}

// WordsCurrencies — summa so'z bilan qo'llab-quvvatlanadigan valyutalar.
var WordsCurrencies = []string{"UZS", "USD", "RUB"}

// ParsePrintExtra — o'rinbosar matnini ajratadi; ok=false bo'lsa bu kengaytirilgan o'rinbosar emas
// (oddiy maydon, {number}, {date}, tabel qismi {bo'lim.maydon} yoki {sum:...}).
func ParsePrintExtra(d *DocumentDef, ph string) (PrintExtra, bool) {
	switch {
	case strings.HasPrefix(ph, "const."):
		return PrintExtra{Kind: "const", Path: []string{strings.TrimPrefix(ph, "const.")}}, true
	case strings.HasPrefix(ph, "words:"):
		rest := strings.TrimPrefix(ph, "words:")
		px := PrintExtra{Kind: "words", Currency: "UZS"}
		if strings.HasPrefix(rest, "sum:") {
			rest = strings.TrimPrefix(rest, "sum:")
			target, cur, hasCur := strings.Cut(rest, ":")
			if hasCur {
				px.Currency = cur
			}
			px.Section, px.Field, _ = strings.Cut(target, ".")
			return px, true
		}
		target, cur, hasCur := strings.Cut(rest, ":")
		if hasCur {
			px.Currency = cur
		}
		px.Field = target
		return px, true
	case strings.Contains(ph, ".") && !strings.Contains(ph, ":"):
		parts := strings.Split(ph, ".")
		if _, isSec := d.TabularSections[parts[0]]; isSec {
			return PrintExtra{}, false
		}
		if _, isHead := findField(d.HeaderFields, parts[0]); !isHead {
			return PrintExtra{}, false
		}
		return PrintExtra{Kind: "ref", Path: parts}, true
	}
	return PrintExtra{}, false
}

// RefPathFields — ref yo'li bo'ylab maydonlar: [sarlavha maydoni, rekvizit1, ...] va har pog'onaning
// ma'lumotnomasi (oxirgi rekvizit egasi ham). Xato matni bo'sh bo'lmasa - yo'l noto'g'ri.
func RefPathFields(d *DocumentDef, path []string) ([]FieldDef, []*CatalogDef, string) {
	if len(path) < 2 {
		return nil, nil, "havola yo'li kamida ikki qismdan iborat bo'lishi kerak"
	}
	f, ok := findField(d.HeaderFields, path[0])
	if !ok {
		return nil, nil, fmt.Sprintf("%q sarlavha maydoni yo'q", path[0])
	}
	fields := []FieldDef{f}
	var cats []*CatalogDef
	for i := 1; i < len(path); i++ {
		cat, isCat := fields[i-1].RefCatalog()
		if !isCat {
			return nil, nil, fmt.Sprintf("%q ma'lumotnomaga havola emas", strings.Join(path[:i], "."))
		}
		next, ok := findField(cat.Attributes, path[i])
		if !ok {
			return nil, nil, fmt.Sprintf("Catalog.%s'da %q rekviziti yo'q", cat.Name, path[i])
		}
		cats = append(cats, cat)
		fields = append(fields, next)
	}
	return fields, cats, ""
}

// checkPrintExtra — kengaytirilgan o'rinbosarni sxemaga tekshiradi. handled=false - bu kengaytirilgan emas.
func checkPrintExtra(reg *SchemaRegistry, d *DocumentDef, ph string) (bool, string) {
	px, ok := ParsePrintExtra(d, ph)
	if !ok {
		return false, ""
	}
	switch px.Kind {
	case "const":
		if _, ok := reg.Constant(px.Path[0]); !ok {
			return true, fmt.Sprintf("%q konstantasi yo'q", px.Path[0])
		}
	case "ref":
		if _, _, msg := RefPathFields(d, px.Path); msg != "" {
			return true, msg
		}
	case "words":
		if strings.Contains(px.Currency, ".") {
			fields, _, msg := RefPathFields(d, strings.Split(px.Currency, "."))
			if msg != "" {
				return true, msg
			}
			if fields[len(fields)-1].Type != TypeString {
				return true, "words: valyuta yo'li matn rekviziti (ISO kodi) bilan tugaşi kerak"
			}
		} else {
			known := false
			for _, c := range WordsCurrencies {
				known = known || strings.EqualFold(c, px.Currency)
			}
			if !known {
				return true, fmt.Sprintf("valyuta %q qo'llab-quvvatlanmaydi (%s)", px.Currency, strings.Join(WordsCurrencies, ", "))
			}
		}
		var f FieldDef
		var found bool
		if px.Section != "" {
			f, found = sectionField(d, px.Section, px.Field)
		} else {
			f, found = findField(d.HeaderFields, px.Field)
		}
		if !found || !f.Type.IsNumeric() {
			return true, "words: son sarlavha maydoni yoki sum:bo'lim.maydon bo'lishi kerak"
		}
	}
	return true, ""
}

// linkPrintExtras — heading/footer (va tarjimalar) dagi kengaytirilgan o'rinbosarlar.
func linkPrintExtras(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		fel := el.withFile(fileOf["Document."+name])
		for i := range d.PrintForms {
			pf := d.PrintForms[i]
			for _, msg := range checkLayoutDoc(reg, d, &d.PrintForms[i]) {
				fel.addf("print_forms", "Document.%s: bosma shakl %s maketi: %s", name, pf.Name, msg)
			}
			texts := []string{pf.Heading, pf.Footer}
			for _, tr := range pf.Translations {
				texts = append(texts, tr.Heading, tr.Footer)
			}
			for _, text := range texts {
				for _, m := range printPlaceholderRe.FindAllStringSubmatch(text, -1) {
					handled, msg := checkPrintExtra(reg, d, m[1])
					if !handled && strings.Contains(m[1], ".") {
						msg = "sarlavhada tabel qismi ustuni bo'lmaydi (havola yo'li, const. yoki words: kutilgan)"
					}
					if msg != "" {
						fel.addf("print_forms", "Document.%s: bosma shakl %s: {%s} - %s", name, pf.Name, m[1], msg)
					}
				}
			}
		}
	}
}

// PrintPlaceholders — bosma shakl matnlaridagi barcha o'rinbosarlar (takrorsiz).
func PrintPlaceholders(texts ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, text := range texts {
		for _, m := range printPlaceholderRe.FindAllStringSubmatch(text, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	return out
}
