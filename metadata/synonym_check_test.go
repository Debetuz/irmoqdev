package metadata

import (
	"testing"
	"testing/fstest"
)

// Nomi yo'q elementlar (2026-12-06): hujjat, maydon va tabel qismi; tillar zanjiri lang -> en.
func TestMissingNames(t *testing.T) {
	fs := fstest.MapFS{
		"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nsynonyms: {ru: \"Док\"}\n" +
			"header:\n  - {name: a, type: string, length: 10, synonyms: {en: \"A\"}}\n  - {name: b, type: string, length: 10}\n" +
			"tabular_sections:\n  rows:\n    - {name: q, type: string, length: 5, synonyms: {ru: \"К\"}}\n")},
	}
	reg, err := LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	collect := func(lang string) map[string]bool {
		got := map[string]bool{}
		for _, m := range reg.MissingNames(lang) {
			got[m.Object+"|"+m.What+"|"+m.Name] = true
		}
		return got
	}
	got := collect("ru")
	for _, want := range []string{"Document.D|field|b", "Document.D|section|rows"} {
		if !got[want] {
			t.Errorf("%s topilmadi: %v", want, got)
		}
	}
	for _, not := range []string{"Document.D|object|", "Document.D|field|a", "Document.D.rows|field|q"} {
		if got[not] {
			t.Errorf("%s ortiqcha (nomi bor): %v", not, got)
		}
	}
	// uz-Latn: hujjat nomi ham yo'q (ru bor, en yo'q), "q" ham; "a" - en zaxirasi bilan bor.
	got = collect("uz-Latn")
	if !got["Document.D|object|"] || !got["Document.D.rows|field|q"] || got["Document.D|field|a"] {
		t.Errorf("uz-Latn: %v", got)
	}
}
