package metadata

import "fmt"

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
