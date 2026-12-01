package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// optional: true (2026-12-01): string — "", boshqa turlar — NULL; bool uchun rad etiladi.
func TestLoad_OptionalField(t *testing.T) {
	load := func(field string) (*SchemaRegistry, error) {
		return LoadFS(fstest.MapFS{
			"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: C\nattributes:\n  - name: title\n    type: string\n" + field)},
		}, ".")
	}
	reg, err := load("  - name: note\n    type: string\n    optional: true\n")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	c := reg.Catalogs["C"]
	if !c.Attributes[1].Optional || c.Attributes[0].Optional {
		t.Errorf("Optional = %v/%v", c.Attributes[0].Optional, c.Attributes[1].Optional)
	}
	for _, ok := range []string{"type: int", "type: decimal\n    precision: 10\n    scale: 2", "type: timestamp", "type: enum\n    values: [a, b]"} {
		if _, err := load("  - name: x\n    " + ok + "\n    optional: true\n"); err != nil {
			t.Errorf("%s optional: %v", ok, err)
		}
	}
	if _, err := load("  - name: flag\n    type: bool\n    optional: true\n"); err == nil || !strings.Contains(err.Error(), "bool") {
		t.Errorf("bool optional rad etilishi kerak edi: %v", err)
	}
}

// multiline (2026-12-01) — faqat string.
func TestLoad_MultilineField(t *testing.T) {
	load := func(field string) (*SchemaRegistry, error) {
		return LoadFS(fstest.MapFS{
			"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: C\nattributes:\n  - name: title\n    type: string\n" + field)},
		}, ".")
	}
	reg, err := load("  - name: note\n    type: string\n    multiline: true\n")
	if err != nil || !reg.Catalogs["C"].Attributes[1].Multiline {
		t.Fatalf("multiline: %v", err)
	}
	if _, err := load("  - name: n\n    type: int\n    multiline: true\n"); err == nil || !strings.Contains(err.Error(), "multiline") {
		t.Errorf("int multiline rad etilishi kerak edi: %v", err)
	}
}
