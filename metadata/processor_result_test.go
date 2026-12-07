package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Ishlovning fayl parametri va natija jadvali (2026-12-08).
func TestLoad_ProcessorFileAndResult(t *testing.T) {
	load := func(y string) (*SchemaRegistry, error) {
		return LoadFS(fstest.MapFS{
			"c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 30}\n")},
			"p.yaml": &fstest.MapFile{Data: []byte(y)},
		}, ".")
	}
	reg, err := load("kind: processor\nname: P\nparams:\n  - {name: f, type: file}\n  - {name: n, type: int}\n" +
		"result:\n  - {name: item, type: ref, ref: Catalog.Items}\n  - {name: sum, type: decimal, precision: 15, scale: 2}\nscript_inline: \"log(1)\"\n")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := reg.Processor("P")
	if f, _ := p.Param("f"); f.Format != FormatFile || f.Type != TypeString {
		t.Errorf("file param: %+v", f)
	}
	if n, _ := p.Param("n"); n.Format != "" {
		t.Errorf("int param: %+v", n)
	}
	if _, ok := p.Result[0].RefCatalog(); len(p.Result) != 2 || !ok {
		t.Errorf("result: %+v", p.Result)
	}
	for y, want := range map[string]string{
		"kind: processor\nname: P\nparams:\n  - {name: f, type: file, length: 10}\nscript_inline: x\n":      "type: file bilan",
		"kind: processor\nname: P\nbackground: true\nresult:\n  - {name: a, type: int}\nscript_inline: x\n": "background bilan",
		"kind: processor\nname: P\nresult:\n  - {name: a, type: file}\nscript_inline: x\n":                  "file",
		"kind: catalog\nname: X\nattributes:\n  - {name: a, type: file}\n":                                  "file",
		"kind: catalog\nname: X\nattributes:\n  - {name: a, type: string, length: 10, format: file}\n":      "format",
		"kind: processor\nname: P\nresult:\n  - {name: a, type: ref, ref: Catalog.Yoq}\nscript_inline: x\n": "Yoq",
	} {
		if _, err := load(y); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %q kutilgan, olingani %v", y, want, err)
		}
	}
}
