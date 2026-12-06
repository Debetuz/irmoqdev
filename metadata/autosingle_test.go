package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// auto_single (2026-12-06, 1C "Несколько организаций"): faqat ma'lumotnomaga havola maydonida; standart - false.
func TestAutoSingle(t *testing.T) {
	base := "kind: catalog\nname: Orgs\nattributes:\n  - {name: title, type: string, length: 50}\n"
	ok := fstest.MapFS{
		"catalogs/orgs.yaml": &fstest.MapFile{Data: []byte(base)},
		"catalogs/wh.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Wh\nattributes:\n" +
			"  - {name: title, type: string, length: 50}\n  - {name: org, type: ref, ref: Catalog.Orgs, auto_single: true}\n")},
		"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n" +
			"  - {name: org, type: ref, ref: Catalog.Orgs, auto_single: true}\n  - {name: wh, type: ref, ref: Catalog.Wh}\n" +
			"tabular_sections:\n  rows:\n    - {name: org2, type: ref, ref: Catalog.Orgs, auto_single: true}\n")},
	}
	reg, err := LoadFS(ok, ".")
	if err != nil {
		t.Fatal(err)
	}
	d := reg.Documents["D"]
	if !d.HeaderFields[0].AutoSingle || d.HeaderFields[1].AutoSingle {
		t.Errorf("sarlavha: %+v", d.HeaderFields)
	}
	if !d.TabularSections["rows"][0].AutoSingle {
		t.Error("tabel qismi maydoni: auto_single o'qilmadi")
	}
	if f := reg.Catalogs["Wh"].Attributes; !f[1].AutoSingle || f[0].AutoSingle {
		t.Errorf("ma'lumotnoma rekviziti: %+v", f)
	}

	for name, field := range map[string]string{
		"string":   "{name: x, type: string, length: 5, auto_single: true}",
		"document": "{name: x, type: ref, ref: Document.D, auto_single: true}",
	} {
		bad := fstest.MapFS{
			"catalogs/orgs.yaml": &fstest.MapFile{Data: []byte(base)},
			"documents/d.yaml":   &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n  - " + field + "\n")},
		}
		if _, err := LoadFS(bad, "."); err == nil || !strings.Contains(err.Error(), "auto_single") {
			t.Errorf("%s: auto_single xatosi kutilgan, olingan: %v", name, err)
		}
	}
}
