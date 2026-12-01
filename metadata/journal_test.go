package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// kind: journal (2026-12-01).
func TestLoad_Journal(t *testing.T) {
	doc := "kind: document\nname: D\nheader:\n  - name: note\n    type: string\n"
	ok := fstest.MapFS{
		"documents/d.yaml": &fstest.MapFile{Data: []byte(doc)},
		"journals/j.yaml":  &fstest.MapFile{Data: []byte("kind: journal\nname: J\ndocuments: [D]\ncolumns: [note]\n")},
	}
	reg, err := LoadFS(ok, ".")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	if j := reg.Journals["J"]; j == nil || len(j.Documents) != 1 || j.Columns[0] != "note" {
		t.Errorf("Journal = %+v", reg.Journals["J"])
	}
	for yaml, want := range map[string]string{
		"kind: journal\nname: J\ndocuments: [Yoq]\n":               "Document.Yoq topilmadi",
		"kind: journal\nname: J\ndocuments: [D]\ncolumns: [yoq]\n": "sarlavha maydoni emas",
		"kind: journal\nname: J\n":                                 "kamida bitta hujjat",
	} {
		fs := fstest.MapFS{"documents/d.yaml": ok["documents/d.yaml"], "journals/j.yaml": &fstest.MapFile{Data: []byte(yaml)}}
		if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgandi, olingani %v", want, err)
		}
	}
	// SQL zaxira so'zi maydon nomi sifatida — rad.
	fs := fstest.MapFS{"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n  - name: order\n    type: string\n")}}
	if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), "SQL zaxira so'zi") {
		t.Errorf("order maydoni rad etilmadi: %v", err)
	}
}
