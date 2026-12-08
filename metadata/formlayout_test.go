package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Forma muharriri 2 (0.31): form.layout daraxti.
func layoutFS(form string) fstest.MapFS {
	return fstest.MapFS{
		"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Clients\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"documents/d.yaml": &fstest.MapFile{Data: []byte(`kind: document
name: Pay
header:
  - {name: client, type: ref, ref: Catalog.Clients}
  - {name: amount, type: decimal, precision: 18, scale: 2}
  - {name: note, type: string, length: 500, optional: true}
  - {name: paid, type: bool}
tabular_sections:
  rows:
    - {name: what, type: string, length: 50}
    - {name: sum, type: decimal, precision: 18, scale: 2}
form:
` + form)},
	}
}

func TestFormLayout_OK(t *testing.T) {
	reg, err := LoadFS(layoutFS(`  layout:
    - group: head
      direction: horizontal
      synonyms: {ru: "Шапка"}
      items:
        - group: left
          items:
            - {field: client, width: 30, hint: "Kim to'ladi"}
            - {field: amount, title_position: top}
        - group: right
          collapsible: true
          items:
            - {field: note, multiline: 4, readonly: true}
            - {label: "Izoh ixtiyoriy", style: note}
    - pages: tabs
      items:
        - page: lines
          title: Qatorlar
          items:
            - {section: rows, columns: [sum, what]}
        - page: extra
          items:
            - {field: paid, hidden: true}
`), ".")
	if err != nil {
		t.Fatal(err)
	}
	l := reg.Documents["Pay"].Form.Layout
	if len(l) != 2 || l[0].Direction != "horizontal" || len(l[0].Items) != 2 || l[0].Items[0].Items[0].Width != 30 ||
		l[0].Items[1].Items[0].Multiline != 4 || l[0].Items[1].Items[1].Text != "Izoh ixtiyoriy" || l[1].Items[0].Items[0].SectionColumns[0] != "sum" ||
		!l[1].Items[1].Items[0].Hidden || l[0].Items[0].Columns != 1 {
		t.Fatalf("daraxt: %+v", l)
	}
}

func TestFormLayout_Validation(t *testing.T) {
	cases := map[string]string{
		"  layout:\n    - {field: client, group: x}\n":                            "element turi bitta",
		"  layout:\n    - {field: nope}\n":                                        "\"nope\" - bunday sarlavha",
		"  layout:\n    - {field: client}\n    - {field: client}\n":               "takrorlangan",
		"  layout:\n    - {page: p}\n":                                            "page faqat pages",
		"  layout:\n    - {group: g, direction: diagonal}\n":                      "direction",
		"  layout:\n    - {field: amount, hidden: true}\n":                        "majburiy maydon",
		"  layout:\n    - {field: client, multiline: 3}\n":                        "multiline faqat matn",
		"  layout:\n    - {section: nope}\n":                                      "tabel qismi yo'q",
		"  layout:\n    - {section: rows, columns: [zz]}\n":                       "\"zz\"",
		"  layout:\n    - {group: g}\n    - {group: G}\n":                         "nomi \"G\" takrorlangan",
		"  layout:\n    - {field: client, cols: 2}\n":                             "faqat group",
		"  layout:\n    - {field: client}\n  groups:\n    - {fields: [amount]}\n": "birga yozilmaydi",
		"  layout:\n    - {label: x, style: big}\n":                               "style",
	}
	for form, want := range cases {
		if _, err := LoadFS(layoutFS(form), "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgan:\n%s\nolingan: %v", want, form, err)
		}
	}
}

// Buyruqlar paneli (0.31): kalitlar va form_commands / bosma şakl borligi tekşiriladi.
func TestCommandPanel(t *testing.T) {
	fs := layoutFS("  layout:\n    - {field: client}\n")
	doc := string(fs["documents/d.yaml"].Data)
	ok := doc + "form_commands:\n  - {name: Recalc, script: \"x := 1\"}\ncommand_panel:\n  order: [post, save, cmd:Recalc]\n  hidden: [copy]\n  more: [history, attachments]\n"
	fs["documents/d.yaml"].Data = []byte(ok)
	reg, err := LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	if cp := reg.Documents["Pay"].CommandPanel; cp == nil || cp.Order[2] != "cmd:Recalc" || cp.More[0] != "history" {
		t.Fatalf("panel: %+v", cp)
	}
	for bad, want := range map[string]string{
		"command_panel:\n  order: [fly]\n":         "noma'lum",
		"command_panel:\n  order: [cmd:Nope]\n":    "form_commands",
		"command_panel:\n  hidden: [print:Nope]\n": "bosma şakl",
		"command_panel:\n  more: [save, save]\n":   "takrorlangan",
	} {
		fs2 := layoutFS("  layout:\n    - {field: client}\n")
		fs2["documents/d.yaml"].Data = []byte(string(fs2["documents/d.yaml"].Data) + bad)
		if _, err := LoadFS(fs2, "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgan, olingan: %v", want, err)
		}
	}
}
