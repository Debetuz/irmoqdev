package metadata

import (
	"testing"
	"testing/fstest"
)

func TestRole_RowAccess_LedgerSubconto(t *testing.T) {
	load := func(rule string) error {
		_, err := LoadFS(fstest.MapFS{
			"sub.yaml":   &fstest.MapFile{Data: []byte("kind: subconto_type\nname: Cp\nallowed_refs: [Catalog.C]\n")},
			"cat.yaml":   &fstest.MapFile{Data: []byte("kind: catalog\nname: C\nattributes:\n  - name: title\n    type: string\n    length: 20\n")},
			"chart.yaml": &fstest.MapFile{Data: []byte("kind: chart_of_accounts\nname: Ch\naccounts:\n  - {name: a1, code: \"1\", title: x}\n  - {name: a2, code: \"2\", title: y}\n")},
			"ar.yaml":    &fstest.MapFile{Data: []byte("kind: accounting_register\nname: J\nchart: Ch\nresources:\n  - name: amount\n    type: decimal\n    precision: 18\n    scale: 2\n")},
			"r.yaml":     &fstest.MapFile{Data: []byte("kind: role\nname: R\npermissions:\n  accounting_registers:\n    J: [read]\nrow_access:\n  accounting_registers:\n    J:\n      - " + rule + "\n")},
		}, ".")
		return err
	}
	for _, ok := range []string{`{subconto_attr: {Cp: customer}}`, `{subconto: {Cp: "x"}}`, `{accounts: [a1]}`} {
		if err := load(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{`{subconto: {Zzz: "x"}}`, `{subconto: {Cp: "x"}, accounts: [a1]}`, `{subconto: {Cp: "x", Dp: "y"}}`, `{}`} {
		if err := load(bad); err == nil {
			t.Errorf("%s: xato kutilgandi", bad)
		}
	}
}
