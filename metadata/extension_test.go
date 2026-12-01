package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// B40 (2026-12-01): document_extension va sxema qatlamlari (OverlayFS).

const extBaseDoc = "kind: document\nname: Sale\nheader:\n  - name: note\n    type: string\n    length: 20\npost_registers: [Stock]\nscript_inline: |\n  x := 1\n"
const extReg = "kind: register\nname: Stock\ntype: balance\nlock_order: [code]\ndimensions:\n  - name: code\n    type: string\n    length: 10\nresources:\n  - name: qty\n    type: decimal\n    precision: 15\n    scale: 3\n"

func extFS(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for p, c := range files {
		fsys[p] = &fstest.MapFile{Data: []byte(c)}
	}
	return fsys
}

func TestDocumentExtension_Merge(t *testing.T) {
	reg, err := LoadFS(extFS(map[string]string{
		"documents/sale.yaml":   extBaseDoc,
		"registers/stock.yaml":  extReg,
		"registers/stock2.yaml": strings.Replace(extReg, "name: Stock", "name: Stock2", 1),
		"extensions/b.yaml":     "kind: document_extension\nname: B\nextends: Sale\npost_registers: [Stock2]\nscript_inline: |\n  y := 2\n",
		"extensions/a.yaml":     "kind: document_extension\nname: A\nextends: Sale\npost_registers: [Stock, Stock2]\nscript_inline: |\n  z := 3\n",
	}), ".")
	if err != nil {
		t.Fatal(err)
	}
	d := reg.Documents["Sale"]
	if len(d.Extensions) != 2 || d.Extensions[0].Name != "A" || d.Extensions[1].Name != "B" {
		t.Fatalf("kengaytmalar tartibi: %+v", d.Extensions)
	}
	if strings.Join(d.PostRegisters, ",") != "Stock,Stock2" || len(d.PostRegisterDefs()) != 2 {
		t.Errorf("post_registers birlashmadi: %v", d.PostRegisters)
	}
}

func TestDocumentExtension_Errors(t *testing.T) {
	for name, tc := range map[string]struct{ ext, want string }{
		"hujjat yo'q":   {"kind: document_extension\nname: X\nextends: Nope\nscript_inline: |\n  a := 1\n", "Document.Nope topilmadi"},
		"skript bo'sh":  {"kind: document_extension\nname: X\nextends: Sale\n", "script_inline bo'sh"},
		"extends bo'sh": {"kind: document_extension\nname: X\nscript_inline: |\n  a := 1\n", "extends"},
		"registr yo'q":  {"kind: document_extension\nname: X\nextends: Sale\npost_registers: [Nope]\nscript_inline: |\n  a := 1\n", "Register.Nope topilmadi"},
	} {
		_, err := LoadFS(extFS(map[string]string{
			"documents/sale.yaml":  extBaseDoc,
			"registers/stock.yaml": extReg,
			"extensions/x.yaml":    tc.ext,
		}), ".")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: xato = %v, kutilgan %q", name, err, tc.want)
		}
	}
}

func TestOverlayFS_ReplaceAndAdd(t *testing.T) {
	base := extFS(map[string]string{
		"documents/sale.yaml":  extBaseDoc,
		"registers/stock.yaml": extReg,
	})
	top := extFS(map[string]string{
		// asosdagi registrni almashtiradi (resurs nomi boshqa)
		"registers/stock.yaml": strings.Replace(extReg, "name: qty", "name: amount", 1),
		"extensions/x.yaml":    "kind: document_extension\nname: X\nextends: Sale\nscript_inline: |\n  a := 1\n",
	})
	reg, err := LoadFS(NewOverlayFS(base, top), ".")
	if err != nil {
		t.Fatal(err)
	}
	if reg.Registers["Stock"].Resources[0].Name != "amount" {
		t.Errorf("yuqori qatlamdagi fayl olinmadi: %+v", reg.Registers["Stock"].Resources)
	}
	if len(reg.Documents["Sale"].Extensions) != 1 {
		t.Errorf("qatlamdagi kengaytma qo'shilmadi")
	}
}
