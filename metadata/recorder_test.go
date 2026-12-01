package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Hujjatga bo'ysunuvchi ma'lumot registri (recorder: true, post_info_registers)
// — 2026-09-14.

const (
	recItemsYAML = "kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n"
	recInfoYAML  = "kind: information_register\nname: SetPrices\nrecorder: true\n" +
		"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
		"fields:\n  - name: price\n    type: decimal\n    precision: 18\n    scale: 2\n"
	recPlainYAML = "kind: information_register\nname: Plain\n" +
		"dimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\n" +
		"fields:\n  - name: note\n    type: string\n"
)

func recorderFS(docYAML string) fstest.MapFS {
	return fstest.MapFS{
		"catalogs/items.yaml":              &fstest.MapFile{Data: []byte(recItemsYAML)},
		"information_registers/set.yaml":   &fstest.MapFile{Data: []byte(recInfoYAML)},
		"information_registers/plain.yaml": &fstest.MapFile{Data: []byte(recPlainYAML)},
		"documents/price_setting.yaml":     &fstest.MapFile{Data: []byte(docYAML)},
	}
}

func TestLink_PostInfoRegisters(t *testing.T) {
	reg, err := LoadFS(recorderFS("kind: document\nname: PriceSetting\nheader:\n  - name: number\n    type: string\npost_info_registers: [SetPrices]\nscript_inline: \"x := 1\"\n"), ".")
	if err != nil {
		t.Fatalf("yuklashda kutilmagan xato: %v", err)
	}
	if !reg.InformationRegisters["SetPrices"].Recorder || reg.InformationRegisters["Plain"].Recorder {
		t.Fatalf("Recorder bayrog'i noto'g'ri: SetPrices=%v Plain=%v", reg.InformationRegisters["SetPrices"].Recorder, reg.InformationRegisters["Plain"].Recorder)
	}
	defs := reg.Documents["PriceSetting"].PostInfoRegisterDefs()
	if len(defs) != 1 || defs[0] != reg.InformationRegisters["SetPrices"] {
		t.Fatalf("PostInfoRegisterDefs() = %v, kutilgani [SetPrices pointer]", defs)
	}
}

func TestLink_PostInfoRegisters_Errors(t *testing.T) {
	header := "kind: document\nname: PriceSetting\nheader:\n  - name: number\n    type: string\n"
	cases := []struct{ name, doc, want string }{
		{"registr topilmadi", header + "post_info_registers: [Yoq]\nscript_inline: \"x := 1\"\n", "InformationRegister.Yoq topilmadi"},
		{"recorder emas", header + "post_info_registers: [Plain]\nscript_inline: \"x := 1\"\n", "recorder: true"},
		{"skript yo'q", header + "post_info_registers: [SetPrices]\n", "Tengo skripti yo'q"},
		{"takrorlangan", header + "post_info_registers: [SetPrices, SetPrices]\nscript_inline: \"x := 1\"\n", "takrorlangan"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadFS(recorderFS(tc.doc), ".")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%q o'z ichiga olgan xato kutilgandi, olingani: %v", tc.want, err)
			}
		})
	}
}
