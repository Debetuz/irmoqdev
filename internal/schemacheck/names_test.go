package schemacheck

import "testing"

// C-F34: yöq konstanta YAML içidagi skriptda öz qatori bilan ogohlantiriladi.
func TestCheck_UnknownConstantName(t *testing.T) {
	ps := Check(fsOf(map[string]string{
		"catalogs/items.yaml": itemsYAML,
		"constants/main.yaml": "kind: constants\nconstants:\n  - {name: rate, type: string, length: 5}\n",
		"processors/p.yaml":   "kind: processor\nname: P\nscript_inline: |\n  x := constants.rate\n  y := constants.rato\n",
	}))
	one(t, ps, "processors/p.yaml", 5, 0, "warning", "constants.rato")
}
