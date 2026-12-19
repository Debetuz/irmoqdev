package main

import (
	"fmt"
	"io"
	"sort"

	"github.com/Debetuz/irmoqdev/metadata"
)

// nonNegativeHint - qoldiq registri resursi uçun `non_negative` eʼlon qilinmagan bölsa, `irmoq check` maslahat beradi
// (2026-12-19). Yangi dasturçi yoki SI agent "qoldiq manfiy bölmasin" qoidasini ötkaziş skriptida qöl bilan yozişni
// (va bekor qilişda umuman) unutadi: kirim bekor qilinsa qoldiq jimgina manfiy böladi. Tanlovni aniq yozişga undaydi:
// tovar, kassa - true; qarzlar - false. Xato emas: buyruq kodi özgarmaydi; `non_negative: false` ham javob.
func nonNegativeHint(w io.Writer, reg *metadata.SchemaRegistry) {
	if reg == nil {
		return
	}
	var missing []string
	for name, r := range reg.Registers {
		if r.Kind != metadata.KindBalance {
			continue
		}
		for _, f := range r.Resources {
			if f.NonNegative == nil {
				missing = append(missing, name+"."+f.Name)
			}
		}
	}
	if len(missing) == 0 {
		return
	}
	sort.Strings(missing)
	fmt.Fprintln(w, "MASLAHAT: qoldiq registri resurslarida qoldiq manfiy bölişi mumkinmi - eʼlon qilinmagan:")
	for _, m := range missing {
		fmt.Fprintf(w, "  - %s\n", m)
	}
	fmt.Fprintln(w, "  Tovar, kassa, bank qoldig'i bölsa - resursga `non_negative: true` yozing: platforma ötkazişda ham, bekor")
	fmt.Fprintln(w, "  qilişda ham tekşiradi (kirimni bekor qiliş qoldiqni manfiy qilmaydi). Manfiy bölişi normal bölsa (qarzlar,")
	fmt.Fprintln(w, "  hisob-kitoblar) - `non_negative: false` deb aniq yozing.")
}
