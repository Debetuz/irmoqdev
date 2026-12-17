package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// search_fields (2026-12-17): xato holatlari va standart (kalitsiz) holat.
func TestSearchFields_Validation(t *testing.T) {
	doc := func(extra string) fstest.MapFS {
		return fstest.MapFS{"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n" +
			"  - {name: title, type: string, length: 50}\n  - {name: qty, type: int}\n" +
			"tabular_sections:\n  rows:\n    - {name: note, type: string, length: 50}\n    - {name: n, type: int}\n" + extra)}}
	}
	reg, err := LoadFS(doc(""), ".")
	if err != nil {
		t.Fatal(err)
	}
	if d := reg.Documents["D"]; d.SearchSet || d.SearchFields != nil {
		t.Errorf("kalitsiz - standart: %+v", d.SearchFields)
	}
	reg, err = LoadFS(doc("search_fields: [TITLE, Rows.Note]\n"), ".")
	if err != nil {
		t.Fatal(err)
	}
	if d := reg.Documents["D"]; !d.SearchSet || len(d.SearchFields) != 2 || d.SearchFields[1].String() != "rows.note" || d.SearchFields[0].Field != "title" {
		t.Errorf("nomlar sxemadagidek bo'lishi kerak: %+v", d.SearchFields)
	}
	if reg, err = LoadFS(doc("search_fields: []\n"), "."); err != nil || !reg.Documents["D"].SearchSet || len(reg.Documents["D"].SearchFields) != 0 {
		t.Errorf("bo'ş ro'yxat - qidiruv öçiq: %v", err)
	}
	for _, bad := range []string{
		"search_fields: [qty]",          // son
		"search_fields: [nope]",         // noma'lum
		"search_fields: [rows.n]",       // tabel qismida son
		"search_fields: [rows.nope]",    // noma'lum ustun
		"search_fields: [lines.note]",   // noma'lum tabel qismi
		"search_fields: [title, Title]", // takror
		"search_fields: [number]",       // raqamlanmaydigan hujjat
	} {
		if _, err := LoadFS(doc(bad+"\n"), "."); err == nil || !strings.Contains(err.Error(), "search_fields") {
			t.Errorf("%s: search_fields xatosi kutilgan, olingan: %v", bad, err)
		}
	}
	cat := fstest.MapFS{"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: C\nattributes:\n  - {name: title, type: string, length: 50}\nsearch_fields: [title.x]\n")}}
	if _, err := LoadFS(cat, "."); err == nil || !strings.Contains(err.Error(), "search_fields") {
		t.Errorf("ma'lumotnomada tabel qismi yöli: %v", err)
	}
}
