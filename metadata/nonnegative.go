package metadata

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// Qoldiq manfiy bölmasin (2026-12-19): qoldiq registri (register, type: balance) resursida `non_negative: true`.
// Qoidaning mazmunini konfiguratsiya YAML'da özi eʼlon qiladi, platforma uni har yozuvda bajaradi (ötkaziş, bekor
// qiliş): şu amal qoldiqni kamaytirgan kalitda natija manfiy bölsa, butun amal rad etiladi (storage.CheckNonNegative).
// 1C UT'dagi "Контроль остатков" bilan bir xil maʼno - jorij (yakuniy) qoldiq tekşiriladi. `non_negative: false` -
// manfiy qoldiq ongli ravişda ruxsat (masalan qarzlar); eʼlon qilinmagan resurs uçun `irmoq check` maslahat beradi.

// rejectNonNegative - qoldiq registridan boşqa joyda (aylanma registr, hisob-kitob, buxgalteriya) non_negative
// maʼnosiz: u yerda qoldiq yöq.
func rejectNonNegative(el errorList, owner string, fields []FieldDef) {
	for i, f := range fields {
		if f.NonNegative != nil {
			el.addf(fmt.Sprintf("resources[%d].non_negative", i), "%s: %q: non_negative faqat qoldiq registri (register, type: balance) resursida", owner, f.Name)
		}
	}
}

// NonNegativeResources - `non_negative: true` eʼlon qilingan resurslar nomlari (tartib - eʼlon tartibi).
func (r *RegisterDef) NonNegativeResources() []string {
	var out []string
	for _, f := range r.Resources {
		if f.NonNegative != nil && *f.NonNegative {
			out = append(out, f.Name)
		}
	}
	return out
}

// rawNonNegative - YAML'dagi `non_negative`: `true`, `false` yoki `{unless: <bool konstanta>}`.
type rawNonNegative struct {
	Set    bool
	Value  bool
	Unless string
	Err    string
}

func (r *rawNonNegative) UnmarshalYAML(n *yaml.Node) error {
	r.Set = true
	const want = "non_negative: true | false | {unless: <bool konstanta nomi>}"
	switch n.Kind {
	case yaml.ScalarNode:
		if err := n.Decode(&r.Value); err != nil {
			r.Err = want
		}
	case yaml.MappingNode:
		var m map[string]string
		if err := n.Decode(&m); err != nil || len(m) != 1 || m["unless"] == "" {
			r.Err = want
			return nil
		}
		r.Value, r.Unless = true, m["unless"]
	default:
		r.Err = want
	}
	return nil
}

func (r rawNonNegative) ptr() *bool {
	if !r.Set || r.Err != "" {
		return nil
	}
	v := r.Value
	return &v
}

// NonNegativeRule - bitta resursning qoidasi: Unless bo'sh bo'lmasa, shu bool konstanta yoqilganda tekshirilmaydi.
type NonNegativeRule struct {
	Resource      string
	Unless        string
	UnlessDefault bool // konstanta bazada hali saqlanmagan bo'lsa
}

// NonNegativeRules - `non_negative: true` yoki `{unless: ...}` e'lon qilingan resurslar (e'lon tartibida).
func (r *RegisterDef) NonNegativeRules() []NonNegativeRule {
	var out []NonNegativeRule
	for _, f := range r.Resources {
		if f.NonNegative != nil && *f.NonNegative {
			out = append(out, NonNegativeRule{Resource: f.Name, Unless: f.NonNegativeUnless, UnlessDefault: f.NonNegativeUnlessDefault})
		}
	}
	return out
}

// linkNonNegativeUnless - `unless` konstantasi mavjud va bool bo'lishi kerak (yuklashda, fail-fast).
func linkNonNegativeUnless(el errorList, reg *SchemaRegistry, owner string, fields []FieldDef) {
	for i, f := range fields {
		if f.NonNegativeUnless == "" {
			continue
		}
		c, ok := reg.Constant(f.NonNegativeUnless)
		switch {
		case !ok:
			el.addf(fmt.Sprintf("resources[%d].non_negative.unless", i), "%s: %q: konstanta %q topilmadi (constants/*.yaml)", owner, f.Name, f.NonNegativeUnless)
		case c.Field.Type != TypeBool:
			el.addf(fmt.Sprintf("resources[%d].non_negative.unless", i), "%s: %q: konstanta %q bool bo'lishi kerak (turi: %s)", owner, f.Name, f.NonNegativeUnless, c.Field.Type)
		default:
			fields[i].NonNegativeUnlessDefault = c.HasDefault && c.Default == "true"
		}
	}
}
