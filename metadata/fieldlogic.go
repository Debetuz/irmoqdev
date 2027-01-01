package metadata

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Debetuz/irmoqdev/formula"
)

// Forma mantig'i (2026-12-07): hisoblanadigan maydonlar va shartli ko'rinish/majburiylik/faqat o'qish.
//
//	header:
//	  - {name: kind, type: enum, values: [goods, service]}
//	  - {name: warehouse, type: ref, ref: Catalog.Warehouses, optional: true,
//	     visible_when: [{field: kind, equals: goods}], required_when: [{field: kind, equals: goods}]}
//	  - {name: total, type: decimal, precision: 18, scale: 2, formula: "sum(rows.amount)"}
//	tabular_sections:
//	  rows:
//	    - {name: amount, type: decimal, precision: 18, scale: 2, formula: "quantity * price"}
//
// `formula` — faqat HUJJAT maydonlarida (sarlavha va tabel qismi ustunlari), faqat decimal/int maydon uchun.
// Ustun formulasi shu qatorning OLDIN e'lon qilingan son ustunlariga; sarlavha formulasi oldin e'lon qilingan
// sarlavha son maydonlariga va `sum(qism.ustun)`ga murojaat qiladi (tartib - sikl bo'lmasligi uchun). Qiymatni
// SERVER har yozuvda hisoblaydi (mijoz yuborgan qiymat e'tiborsiz) va maydon shkalasiga yaxlitlaydi.
//
// `visible_when` / `required_when` / `readonly_when` — hujjat sarlavhasi va ma'lumotnoma rekvizitlarida; shartlar
// shu obyektning boshqa maydonlariga (VA bilan). required_when serverda tekshiriladi (faqat `optional: true`
// maydonda ma'noli), visible_when optional, formula, bool va xususiyatlar (ChartOfCharacteristics) maydonida (boşqa
// yashirin majburiy maydonni to'ldirib bo'lmasdi), readonly_when - faqat interfeys.

// Shart operatorlari.
const (
	CondEquals    = "equals"
	CondNotEquals = "not_equals"
	CondIn        = "in"
	CondEmpty     = "empty" // qiymat bo'sh (Values[0] == "true") yoki to'ldirilgan ("false")
	// Taqqoslash (2026-12-07, kelishuv chegaralari: summa >= 1 000 000) - faqat son maydonlar.
	CondGt  = "gt"
	CondGte = "gte"
	CondLt  = "lt"
	CondLte = "lte"
)

// FieldCondition — bitta shart.
type FieldCondition struct {
	Field  string
	Op     string
	Values []string
}

type rawFieldCondition struct {
	Field     string `yaml:"field"`
	Equals    any    `yaml:"equals"`
	NotEquals any    `yaml:"not_equals"`
	In        []any  `yaml:"in"`
	Empty     *bool  `yaml:"empty"`
	Gt        any    `yaml:"gt"`
	Gte       any    `yaml:"gte"`
	Lt        any    `yaml:"lt"`
	Lte       any    `yaml:"lte"`
}

func scalarString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case bool:
		return strconv.FormatBool(x), true
	case int:
		return strconv.Itoa(x), true
	case int64:
		return strconv.FormatInt(x, 10), true
	case float64:
		// YAML son literali (masalan 0.5) - matn ko'rinishida solishtiriladi (decimal maydonda aniq tenglik).
		return strconv.FormatFloat(x, 'f', -1, 64), true
	}
	return "", false
}

func parseConditions(el errorList, path string, raw []rawFieldCondition) []FieldCondition {
	var out []FieldCondition
	for i, rc := range raw {
		p := fmt.Sprintf("%s[%d]", path, i)
		c := FieldCondition{Field: rc.Field}
		n := 0
		if rc.Equals != nil {
			n++
			c.Op = CondEquals
			s, ok := scalarString(rc.Equals)
			if !ok {
				el.addf(p+".equals", "qiymat oddiy (matn, son, true/false) bo'lishi kerak")
			}
			c.Values = []string{s}
		}
		if rc.NotEquals != nil {
			n++
			c.Op = CondNotEquals
			s, ok := scalarString(rc.NotEquals)
			if !ok {
				el.addf(p+".not_equals", "qiymat oddiy (matn, son, true/false) bo'lishi kerak")
			}
			c.Values = []string{s}
		}
		if rc.In != nil {
			n++
			c.Op = CondIn
			if len(rc.In) == 0 {
				el.addf(p+".in", "ro'yxat bo'sh")
			}
			for _, v := range rc.In {
				s, ok := scalarString(v)
				if !ok {
					el.addf(p+".in", "qiymatlar oddiy (matn, son, true/false) bo'lishi kerak")
				}
				c.Values = append(c.Values, s)
			}
		}
		if rc.Empty != nil {
			n++
			c.Op = CondEmpty
			c.Values = []string{strconv.FormatBool(*rc.Empty)}
		}
		for _, cmp := range []struct {
			op string
			v  any
		}{{CondGt, rc.Gt}, {CondGte, rc.Gte}, {CondLt, rc.Lt}, {CondLte, rc.Lte}} {
			if cmp.v == nil {
				continue
			}
			n++
			c.Op = cmp.op
			s, ok := scalarString(cmp.v)
			if _, err := decimal.NewFromString(s); !ok || err != nil {
				el.addf(p+"."+cmp.op, "qiymat son bo'lishi kerak")
			}
			c.Values = []string{s}
		}
		if rc.Field == "" || !identRe.MatchString(rc.Field) {
			el.addf(p+".field", "field (shu obyekt maydoni) majburiy va identifikator bo'lishi kerak")
		}
		if n != 1 {
			el.addf(p, "shartda equals, not_equals, in, empty, gt, gte, lt, lte dan AYNAN bittasi bo'lishi kerak")
		}
		out = append(out, c)
	}
	return out
}

// parseFieldLogic — parseFields ichidan: formula sintaksisi va shartlar tuzilmasi (kontekst tekshiruvi -
// checkFieldLogic, Link'dan keyin).
func parseFieldLogic(el errorList, p string, f *FieldDef, rf rawField) {
	if rf.Formula != "" {
		e, err := formula.Parse(rf.Formula)
		if err != nil {
			el.addf(p+".formula", "%s: %v", rf.Name, err)
		} else {
			f.Formula = e
		}
	}
	f.VisibleWhen = parseConditions(el, p+".visible_when", rf.VisibleWhen)
	f.RequiredWhen = parseConditions(el, p+".required_when", rf.RequiredWhen)
	f.ReadonlyWhen = parseConditions(el, p+".readonly_when", rf.ReadonlyWhen)
}

func hasFieldLogic(f FieldDef) bool {
	return f.Formula != nil || len(f.VisibleWhen) > 0 || len(f.RequiredWhen) > 0 || len(f.ReadonlyWhen) > 0
}

func numericField(f FieldDef) bool { return f.Type == TypeDecimal || f.Type == TypeInt64 }

// condFieldTypes — shartda ishlatiladigan maydon turlari.
func condFieldOK(f FieldDef) bool {
	switch f.Type {
	case TypeString, TypeEnum, TypeRef, TypeBool, TypeInt64, TypeDecimal:
		_, chars := f.RefChartOfCharacteristics()
		return !chars
	}
	return false
}

// checkFieldLogic — Link'dan keyin: formula havolalari va shartlar kontekstda.
func checkFieldLogic(el errorList, reg *SchemaRegistry, fileOf map[string]string) {
	checkConds := func(fel errorList, obj, path string, group []FieldDef, i int) {
		f := group[i]
		byName := map[string]FieldDef{}
		for k, g := range group {
			if k != i {
				byName[strings.ToLower(g.Name)] = g
			}
		}
		for _, set := range []struct {
			key   string
			conds []FieldCondition
		}{{"visible_when", f.VisibleWhen}, {"required_when", f.RequiredWhen}, {"readonly_when", f.ReadonlyWhen}} {
			for j, c := range set.conds {
				cp := fmt.Sprintf("%s[%d].%s[%d]", path, i, set.key, j)
				g, ok := byName[strings.ToLower(c.Field)]
				if !ok {
					fel.addf(cp+".field", "%s: %q - shu obyektning boshqa maydoni bo'lishi kerak", obj, c.Field)
				} else if msg := condFieldProblem(g, c); msg != "" {
					fel.addf(cp, "%s: %s", obj, msg)
				}
			}
		}
		_, chars := f.RefChartOfCharacteristics()
		neverEmpty := f.Type == TypeBool || chars // bularda optional bölmaydi: bayroqça har doim true/false, xususiyatlar özi ixtiyoriy
		if len(f.VisibleWhen) > 0 && !f.Optional && f.Formula == nil && !neverEmpty {
			fel.addf(fmt.Sprintf("%s[%d].visible_when", path, i), "%s: %q yashirilishi mumkin - optional: true bo'lishi kerak (yashirin majburiy maydonni to'ldirib bo'lmaydi)", obj, f.Name)
		}
		if len(f.RequiredWhen) > 0 && !f.Optional {
			fel.addf(fmt.Sprintf("%s[%d].required_when", path, i), "%s: %q allaqachon majburiy - required_when faqat optional: true maydonda", obj, f.Name)
		}
	}
	// checkFormula — ifoda havolalari: oddiy nom - shu guruhning OLDIN e'lon qilingan son maydoni; sum(qism.ustun) -
	// faqat sarlavhada, hujjat tabel qismining son ustuni.
	checkFormula := func(fel errorList, obj, path string, group []FieldDef, i int, doc *DocumentDef) {
		f := group[i]
		p := fmt.Sprintf("%s[%d].formula", path, i)
		if !numericField(f) {
			fel.addf(p, "%s: formula faqat decimal yoki int maydon uchun (%q: %s)", obj, f.Name, f.Type)
			return
		}
		for _, r := range f.Formula.Refs() {
			if r.Section != "" {
				if doc == nil {
					fel.addf(p, "%s: sum(%s.%s) faqat hujjat sarlavhasi formulasida", obj, r.Section, r.Name)
					continue
				}
				cols, ok := doc.TabularSections[r.Section]
				if !ok {
					fel.addf(p, "%s: tabel qismi %q yo'q", obj, r.Section)
					continue
				}
				found := false
				for _, c := range cols {
					if c.Name == r.Name && numericField(c) {
						found = true
					}
				}
				if !found {
					fel.addf(p, "%s: %s.%s - son ustuni yo'q", obj, r.Section, r.Name)
				}
				continue
			}
			found := false
			for k := 0; k < i; k++ {
				if group[k].Name == r.Name {
					if !numericField(group[k]) {
						fel.addf(p, "%s: %q son maydon emas (%s)", obj, r.Name, group[k].Type)
					}
					found = true
				}
			}
			if !found {
				fel.addf(p, "%s: %q - shu guruhda OLDIN e'lon qilingan son maydon bo'lishi kerak", obj, r.Name)
			}
		}
	}

	for _, name := range sortedKeys(reg.Documents) {
		d := reg.Documents[name]
		fel := el.withFile(fileOf["Document."+name])
		obj := "Document." + name
		for i, f := range d.HeaderFields {
			if f.Formula != nil {
				checkFormula(fel, obj, "header", d.HeaderFields, i, d)
			}
			checkConds(fel, obj, "header", d.HeaderFields, i)
		}
		for _, sec := range d.TabularOrder {
			cols := d.TabularSections[sec]
			for i, f := range cols {
				if f.Formula != nil {
					checkFormula(fel, obj, "tabular_sections."+sec, cols, i, nil)
				}
				if len(f.VisibleWhen)+len(f.RequiredWhen)+len(f.ReadonlyWhen) > 0 {
					fel.addf(fmt.Sprintf("tabular_sections.%s[%d]", sec, i), "%s: visible_when/required_when/readonly_when tabel qismi ustunida hozircha yo'q", obj)
				}
			}
		}
	}
	for _, name := range sortedKeys(reg.Catalogs) {
		c := reg.Catalogs[name]
		fel := el.withFile(fileOf["Catalog."+name])
		for i, f := range c.Attributes {
			if f.Formula != nil {
				fel.addf(fmt.Sprintf("attributes[%d].formula", i), "Catalog.%s: formula faqat hujjat maydonlarida", name)
			}
			checkConds(fel, "Catalog."+name, "attributes", c.Attributes, i)
		}
	}
	// Boshqa obyektlarda - xato (jim e'tiborsiz qoldirilmaydi).
	other := func(obj string, groups ...[]FieldDef) {
		for _, g := range groups {
			for _, f := range g {
				if hasFieldLogic(f) {
					el.withFile(fileOf[obj]).addf(f.Name, "%s: formula/visible_when/required_when/readonly_when faqat hujjat va ma'lumotnoma maydonlarida", obj)
				}
			}
		}
	}
	for n, r := range reg.Registers {
		other("Register."+n, r.Dimensions, r.Resources, r.Attributes)
	}
	for n, r := range reg.InformationRegisters {
		other("InformationRegister."+n, r.Dimensions, r.Fields)
	}
	for n, t := range reg.Tasks {
		other("Task."+n, t.HeaderFields)
	}
	for n, p := range reg.Processors {
		other("Processor."+n, p.Params)
	}
	for n, c := range reg.ChartsOfCharacteristics {
		other("ChartOfCharacteristics."+n, c.Characteristics)
	}
	for n, r := range reg.AccountingRegisters {
		other("AccountingRegister."+n, r.Resources, r.Attributes)
	}
	for n, r := range reg.CalculationRegisters {
		other("CalculationRegister."+n, r.Resources, r.Attributes)
	}
	for _, c := range reg.Constants {
		other("Constant."+c.Field.Name, []FieldDef{c.Field})
	}
}

// condFieldProblem — shart maydon turiga mosmi (bo'sh - mos).
func condFieldProblem(g FieldDef, c FieldCondition) string {
	switch {
	case !condFieldOK(g):
		return fmt.Sprintf("%q shartda ishlatilmaydi (turi: %s)", c.Field, g.Type)
	case isCompareOp(c.Op) && !numericField(g):
		return fmt.Sprintf("%q: %s faqat son maydon uchun", c.Field, c.Op)
	case g.Type == TypeEnum && c.Op != CondEmpty:
		for _, v := range c.Values {
			if !containsString(g.Values, v) {
				return fmt.Sprintf("%q enum qiymatlarida %q yo'q", c.Field, v)
			}
		}
	case g.Type == TypeBool && (c.Op == CondEquals || c.Op == CondNotEquals || c.Op == CondIn):
		for _, v := range c.Values {
			if v != "true" && v != "false" {
				return fmt.Sprintf("%q - bool, qiymat true yoki false", c.Field)
			}
		}
	}
	return ""
}

func isCompareOp(op string) bool {
	return op == CondGt || op == CondGte || op == CondLt || op == CondLte
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// ValueString — maydon qiymatining shartlarda solishtiriladigan matni (nil - "").
func ValueString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case time.Time:
		return x.Format(time.RFC3339Nano)
	case fmt.Stringer:
		return x.String()
	}
	return fmt.Sprint(v)
}

// Match — shart bajariladimi. values — shu obyektning maydon qiymatlari (nomi bo'yicha), fields - turlar uchun.
func (c FieldCondition) Match(values map[string]any, fields []FieldDef) bool {
	var f FieldDef
	for _, g := range fields {
		if strings.EqualFold(g.Name, c.Field) {
			f = g
			break
		}
	}
	var raw any
	for k, v := range values {
		if strings.EqualFold(k, c.Field) {
			raw = v
			break
		}
	}
	s := ValueString(raw)
	eq := func(want string) bool {
		if f.Type == TypeDecimal || f.Type == TypeInt64 {
			a, err1 := decimal.NewFromString(s)
			b, err2 := decimal.NewFromString(want)
			if err1 == nil && err2 == nil {
				return a.Equal(b)
			}
		}
		if f.Type == TypeRef || f.Type == TypeUUID {
			return strings.EqualFold(s, want)
		}
		return s == want
	}
	switch c.Op {
	case CondEquals:
		return eq(c.Values[0])
	case CondNotEquals:
		return !eq(c.Values[0])
	case CondIn:
		for _, v := range c.Values {
			if eq(v) {
				return true
			}
		}
		return false
	case CondEmpty:
		empty := s == "" || (f.Type == TypeBool && s == "false")
		return empty == (c.Values[0] == "true")
	case CondGt, CondGte, CondLt, CondLte:
		a, err1 := decimal.NewFromString(s)
		if s == "" {
			a, err1 = decimal.Zero, nil // bo'sh son - nol
		}
		b, err2 := decimal.NewFromString(c.Values[0])
		if err1 != nil || err2 != nil {
			return false
		}
		k := a.Cmp(b)
		switch c.Op {
		case CondGt:
			return k > 0
		case CondGte:
			return k >= 0
		case CondLt:
			return k < 0
		default:
			return k <= 0
		}
	}
	return false
}

// ConditionsMet — barcha shartlar bajariladimi (VA; bo'sh ro'yxat - false emas, chaqiruvchi tekshiradi).
func ConditionsMet(conds []FieldCondition, values map[string]any, fields []FieldDef) bool {
	for _, c := range conds {
		if !c.Match(values, fields) {
			return false
		}
	}
	return true
}
