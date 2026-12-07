package metadata

// Şartli rang (2026-12-07, P2; 1C "Условное оформление"): ma'lumotnoma va hujjat YAML'ida
//
//	list_format:
//	  - when: [{field: quantity, lt: 0}]   # shartlar (VA), visible_when bilan bir xil sintaksis
//	    style: danger                      # danger | warn | ok | muted | bold
//	    field: quantity                    # ixtiyoriy: faqat shu ustun; yo'q bo'lsa - butun qator
//	  - section: rows                      # ixtiyoriy: hujjat tabel qismi qatorlari (formada)
//	    when: [{field: quantity, empty: true}]
//	    style: warn
//
// Ro'yxatda shartlar sarlavha (rekvizit) maydonlariga, hujjatda yana `posted` (o'tkazilgan) ga qo'yiladi.
// Faqat ko'rinish: bazaga, ruxsatlarga ta'siri yo'q.

import "fmt"

// ListStyles — ruxsat etilgan uslublar.
var ListStyles = []string{"danger", "warn", "ok", "muted", "bold"}

// ListFormatRule — bitta qoida.
type ListFormatRule struct {
	Section string
	Field   string
	Style   string
	When    []FieldCondition
}

type rawListFormat struct {
	Section string              `yaml:"section"`
	Field   string              `yaml:"field"`
	Style   string              `yaml:"style"`
	When    []rawFieldCondition `yaml:"when"`
}

// parseListFormat — header: ro'yxat maydonlari; sections: hujjat tabel qismlari (ma'lumotnomada nil).
func parseListFormat(el errorList, owner string, raw []rawListFormat, header []FieldDef, sections map[string][]FieldDef, document bool) []ListFormatRule {
	var out []ListFormatRule
	for i, rr := range raw {
		p := fmt.Sprintf("list_format[%d]", i)
		fields := header
		if document {
			fields = append(append([]FieldDef{}, header...), FieldDef{Name: "posted", Type: TypeBool})
		}
		if rr.Section != "" {
			cols, ok := sections[rr.Section]
			if !ok {
				el.addf(p+".section", "%s: list_format: %q tabel qismi yo'q", owner, rr.Section)
				continue
			}
			fields = cols
		}
		if !containsString(ListStyles, rr.Style) {
			el.addf(p+".style", "%s: list_format: style %q noma'lum (danger, warn, ok, muted, bold)", owner, rr.Style)
			continue
		}
		if len(rr.When) == 0 {
			el.addf(p+".when", "%s: list_format: when (shart) majburiy", owner)
			continue
		}
		if rr.Field != "" {
			if _, ok := findField(fields, rr.Field); !ok {
				el.addf(p+".field", "%s: list_format: %q maydoni yo'q", owner, rr.Field)
				continue
			}
		}
		conds := parseConditions(el, p+".when", rr.When)
		bad := false
		for j, c := range conds {
			g, ok := findField(fields, c.Field)
			if !ok {
				el.addf(fmt.Sprintf("%s.when[%d].field", p, j), "%s: list_format: %q maydoni yo'q", owner, c.Field)
				bad = true
				continue
			}
			if msg := condFieldProblem(g, c); msg != "" {
				el.addf(fmt.Sprintf("%s.when[%d]", p, j), "%s: list_format: %s", owner, msg)
				bad = true
			}
		}
		if !bad {
			out = append(out, ListFormatRule{Section: rr.Section, Field: rr.Field, Style: rr.Style, When: conds})
		}
	}
	return out
}
