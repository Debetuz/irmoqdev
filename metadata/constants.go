package metadata

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

// Konstantalar (2026-12-01, Savdo 4-bosqich; OneBase `constants/` namunasi).
// 2026-08-21'dagi "konstantalar metadata'dan tashqarida" qarori Savdo rejasi (P3)
// tasdiqlanishi bilan bekor qilindi: konstantalar — `kind: constants` fayllari,
// har biri oddiy maydon (FieldDef) + ixtiyoriy `default`. Bazada bitta qatorli
// `constants` jadvali (har konstanta — o'z ustuni, NULL — qiymat berilmagan).
// Fayl yo'q bo'lsa jadval ham yo'q (pay-as-you-go).

// ConstantsTable — konstantalar jadvali nomi va uning yagona qatori id'si.
const (
	ConstantsTable = "constants"
	ConstantsRowID = "00000000-0000-0000-0000-000000000001"
)

// ConstantDef — bitta konstanta: maydon ta'rifi va standart qiymat (matn
// ko'rinishida; qiymat bazada berilmagan bo'lsa shu ishlatiladi).
type ConstantDef struct {
	Field      FieldDef
	Default    string
	HasDefault bool
	// Feature - funksional opsiya (2026-12-12, features.go); nil - oddiy konstanta.
	Feature *FeatureDef
}

type rawConstants struct {
	Kind      string        `yaml:"kind"`
	Constants []rawConstant `yaml:"constants"`
}

type rawConstant struct {
	rawField `yaml:",inline"`
	Default  any         `yaml:"default"`
	Feature  *rawFeature `yaml:"feature"`
}

// parseConstants — bitta `kind: constants` faylini o'qiydi. Standart qiymat faqat
// skalyar turlarda (string, int, decimal, bool, enum) va maydon turiga mos bo'lishi shart.
func parseConstants(el errorList, rc rawConstants) []ConstantDef {
	raws := make([]rawField, len(rc.Constants))
	for i, c := range rc.Constants {
		raws[i] = c.rawField
	}
	fields := parseFields(el, "constants", raws)
	if len(fields) != len(rc.Constants) {
		return nil // parseFields xato yig'di
	}
	out := make([]ConstantDef, 0, len(fields))
	for i, f := range fields {
		if f.Optional {
			el.addf(fmt.Sprintf("constants[%d].optional", i), "%q: konstanta doim ixtiyoriy (bo'sh bo'lishi mumkin), optional kerak emas", f.Name)
		}
		c := ConstantDef{Field: f, Feature: parseFeature(el, fmt.Sprintf("constants[%d].feature", i), "Constant."+f.Name, rc.Constants[i].Feature)}
		if d := rc.Constants[i].Default; d != nil {
			s := fmt.Sprint(d)
			if err := checkConstantDefault(f, s); err != nil {
				el.addf(fmt.Sprintf("constants[%d].default", i), "%q: %v", f.Name, err)
			} else {
				c.Default, c.HasDefault = s, true
			}
		}
		out = append(out, c)
	}
	return out
}

func checkConstantDefault(f FieldDef, s string) error {
	switch f.Type {
	case TypeString:
		if err := CheckText(s); err != nil {
			return err
		}
		if n := len([]rune(s)); f.Length > 0 && n > f.Length {
			return fmt.Errorf("standart qiymat juda uzun (%d belgi, ruxsat: %d)", n, f.Length)
		}
		return f.CheckPattern(s)
	case TypeInt64:
		_, err := strconv.ParseInt(s, 10, 64)
		return err
	case TypeDecimal:
		if err := DecimalTextOK(s); err != nil {
			return err
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return fmt.Errorf("decimal emas: %q", s)
		}
		if !d.Equal(d.Round(int32(f.Scale))) {
			return fmt.Errorf("%s - kasr xonasi %d tadan köp (scale)", s, f.Scale)
		}
		if !f.DecimalFits(s) {
			return fmt.Errorf("%s - maydonga sig'maydi (precision %d, scale %d)", s, f.Precision, f.Scale)
		}
		return nil
	case TypeBool:
		if s != "true" && s != "false" {
			return fmt.Errorf("true yoki false bo'lishi kerak")
		}
		return nil
	case TypeEnum:
		for _, v := range f.Values {
			if v == s {
				return nil
			}
		}
		return fmt.Errorf("%q qiymatlar ro'yxatida yo'q (%s)", s, strings.Join(f.Values, ", "))
	}
	return fmt.Errorf("default faqat string/int/decimal/bool/enum konstantada")
}

// Constant — konstantani nomi bo'yicha topadi.
func (r *SchemaRegistry) Constant(name string) (ConstantDef, bool) {
	for _, c := range r.Constants {
		if c.Field.Name == name {
			return c, true
		}
	}
	return ConstantDef{}, false
}
