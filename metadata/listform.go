package metadata

import (
	"fmt"
	"regexp"
)

// ListFormDef — röyxat formasi (0.31, Forma muharriri 2): ustunlar tartibi va standart yaşirin ustunlar. Foydalanuvçi
// öz sozlamasini (ustunlar dialogi) bermagan bo'lsa şu ishlaydi; "Сбросить" - şunga qaytadi. Faqat taqdimot.
// Kalit - maydon nomi yoki o'rnatilgan ustun (date, number, posted, state, created_at) yoki jami kaliti ("qism.maydon").
type ListFormDef struct {
	Columns []string
	Hidden  []string
}

type rawListForm struct {
	Columns []string `yaml:"columns"`
	Hidden  []string `yaml:"hidden"`
}

var listColKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)?$`)

var listBuiltinCols = map[string]bool{"date": true, "number": true, "posted": true, "state": true, "created_at": true}

func parseListForm(el errorList, who string, raw *rawListForm, fields []FieldDef) *ListFormDef {
	if raw == nil {
		return nil
	}
	known := map[string]bool{}
	for _, f := range fields {
		known[f.Name] = true
	}
	check := func(key string, list []string) {
		seen := map[string]bool{}
		for i, k := range list {
			p := fmt.Sprintf("list_form.%s[%d]", key, i)
			switch {
			case !listColKeyRe.MatchString(k):
				el.addf(p, "%s: ustun kaliti %q noto'g'ri", who, k)
			case !known[k] && !listBuiltinCols[k] && !containsDot(k):
				el.addf(p, "%s: %q - bunday ustun yo'q (maydon, date, number, posted, state, created_at yoki jami kaliti)", who, k)
			case seen[k]:
				el.addf(p, "%s: %q takrorlangan", who, k)
			}
			seen[k] = true
		}
	}
	check("columns", raw.Columns)
	check("hidden", raw.Hidden)
	return &ListFormDef{Columns: raw.Columns, Hidden: raw.Hidden}
}

func containsDot(s string) bool {
	for _, r := range s {
		if r == '.' {
			return true
		}
	}
	return false
}
