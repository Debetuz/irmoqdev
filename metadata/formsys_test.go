package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Tizim maydonlari formada (2026-12-20): hujjatda `field: date` va (numbering bölsa) `field: number` oddiy maydon kabi
// joylanadi - 1C'dagidek guruhga solib yonma-yon qöyiş mumkin.
func sysFS(numbering, form string) fstest.MapFS {
	return fstest.MapFS{
		"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Clients\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Pay\nheader:\n  - {name: client, type: ref, ref: Catalog.Clients}\n" +
			numbering + "form:\n" + form)},
	}
}

const sysNumbering = "numbering: {prefix: \"P-\"}\n"

func TestFormLayout_SystemFields(t *testing.T) {
	reg, err := LoadFS(sysFS(sysNumbering, `  layout:
    - group: head
      direction: horizontal
      hide_title: true
      items:
        - {field: date, width: 20}
        - {field: number, view: label}
    - {field: client}
`), ".")
	if err != nil {
		t.Fatal(err)
	}
	head := reg.Documents["Pay"].Form.Layout[0]
	if len(head.Items) != 2 || head.Items[0].Name != "date" || head.Items[0].Width != 20 || head.Items[1].Name != "number" || head.Items[1].View != FieldViewLabel {
		t.Fatalf("guruh: %+v", head)
	}
	// Tizim maydoni majburiy bölsa ham yaşiriş va faqat öqiş mumkin: qiymati doim bor.
	if _, err := LoadFS(sysFS(sysNumbering, "  layout:\n    - {field: date, hidden: true}\n    - {field: number, readonly: true}\n    - {field: client}\n"), "."); err != nil {
		t.Fatalf("hidden/readonly tizim maydoni: %v", err)
	}
	// Raqamlaşsiz hujjatda number - maydon emas (sarlavhada şu nomli maydon ham yöq).
	if _, err := LoadFS(sysFS("", "  layout:\n    - {field: date}\n    - {field: client}\n"), "."); err != nil {
		t.Fatalf("raqamlaşsiz date: %v", err)
	}
}

func TestFormLayout_SystemFieldsValidation(t *testing.T) {
	cases := []struct{ numbering, form, want string }{
		{"", "  layout:\n    - {field: number}\n", "\"number\" - bunday sarlavha maydoni yo'q"},
		{sysNumbering, "  layout:\n    - {field: date}\n    - {field: date}\n", "\"date\" maydoni formada takrorlangan"},
		{sysNumbering, "  layout:\n    - {field: date, view: radio}\n", "view radio faqat enum va bool"},
		{sysNumbering, "  layout:\n    - {field: number, multiline: 3}\n", "tizim maydoni - multiline"},
	}
	for _, c := range cases {
		if _, err := LoadFS(sysFS(c.numbering, c.form), "."); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q kutilgan:\n%s\nolingan: %v", c.want, c.form, err)
		}
	}
	// Maʼlumotnomada tizim maydoni yöq (hozirça faqat hujjat).
	fs := sysFS("", "  layout:\n    - {field: client}\n")
	fs["catalogs/c.yaml"] = &fstest.MapFile{Data: []byte("kind: catalog\nname: Clients\nattributes:\n  - {name: title, type: string, length: 50}\nform:\n  layout:\n    - {field: date}\n")}
	if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), "\"date\" - bunday sarlavha maydoni yo'q") {
		t.Errorf("maʼlumotnomada date: %v", err)
	}
}
