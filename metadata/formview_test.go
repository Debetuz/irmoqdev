package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Maydon körinişi (`view:`, 2026-12-20): input (standart), label, radio.
func viewFS(form string) fstest.MapFS {
	return fstest.MapFS{
		"catalogs/c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Clients\nattributes:\n  - {name: title, type: string, length: 50}\n")},
		"documents/d.yaml": &fstest.MapFile{Data: []byte(`kind: document
name: Pay
header:
  - {name: client, type: ref, ref: Catalog.Clients}
  - {name: amount, type: decimal, precision: 18, scale: 2}
  - {name: kind, type: enum, values: [cash, bank]}
  - {name: paid, type: bool}
  - {name: note, type: string, length: 500, optional: true}
  - {name: client2, type: ref, ref: Catalog.Clients, optional: true}
form:
` + form)},
	}
}

func TestFormLayout_View(t *testing.T) {
	reg, err := LoadFS(viewFS(`  layout:
    - {field: client}
    - {field: kind, view: radio}
    - {field: paid, view: radio}
    - {field: note, view: label}
    - {field: client2, view: label, width: 20, title_position: top}
    - {field: amount, view: input}
`), ".")
	if err != nil {
		t.Fatal(err)
	}
	l := reg.Documents["Pay"].Form.Layout
	want := []string{FieldViewInput, FieldViewRadio, FieldViewRadio, FieldViewLabel, FieldViewLabel, FieldViewInput}
	if len(l) != len(want) {
		t.Fatalf("daraxt: %+v", l)
	}
	for i, w := range want {
		if l[i].View != w {
			t.Errorf("%s: view %q, kutilgan %q", l[i].Name, l[i].View, w)
		}
	}
	if l[4].Width != 20 || l[4].TitlePosition != "top" {
		t.Errorf("label boşqa xossalarni saqlamadi: %+v", l[4])
	}
}

func TestFormLayout_ViewValidation(t *testing.T) {
	cases := map[string]string{
		"  layout:\n    - {field: client, view: radio}\n":                    "view radio faqat enum va bool",
		"  layout:\n    - {field: amount, view: radio}\n":                    "view radio faqat enum va bool",
		"  layout:\n    - {field: note, view: radio}\n":                      "view radio faqat enum va bool",
		"  layout:\n    - {field: kind, view: switch}\n":                     "view \"switch\" (input, label yoki radio)",
		"  layout:\n    - {field: note, view: label, readonly: true}\n":      "readonly ortiqça",
		"  layout:\n    - {field: note, view: label, multiline: 3}\n":        "multiline faqat view input",
		"  layout:\n    - {field: amount, view: label}\n":                    "majburiy maydon",
		"  layout:\n    - {field: client, view: label}\n":                    "majburiy maydon",
		"  layout:\n    - {group: g, view: label, items: [{field: note}]}\n": "faqat field'da",
		"  layout:\n    - {label: x, view: label}\n":                         "faqat field'da",
	}
	for form, want := range cases {
		if _, err := LoadFS(viewFS(form), "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q kutilgan:\n%s\nolingan: %v", want, form, err)
		}
	}
	// bool majburiy bölsa ham label bölişi mumkin (qiymati doim bor - false), enum radio majburiy bölsa ham.
	if _, err := LoadFS(viewFS("  layout:\n    - {field: paid, view: label}\n    - {field: kind, view: radio}\n"), "."); err != nil {
		t.Fatalf("bool label / enum radio: %v", err)
	}
}

// view yozilmagan forma - aniq "input" (eski formalar özgarmaydi).
func TestFormLayout_ViewDefault(t *testing.T) {
	reg, err := LoadFS(viewFS("  layout:\n    - {field: client}\n    - {field: kind}\n"), ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range reg.Documents["Pay"].Form.Layout {
		if it.View != FieldViewInput {
			t.Fatalf("%s: view %q, kutilgan input", it.Name, it.View)
		}
	}
	// Konfigurator röyxati uçun: turga mos körinişlar.
	if !FieldViewAllowed(FieldViewRadio, FieldDef{Type: TypeEnum}) || FieldViewAllowed(FieldViewRadio, FieldDef{Type: TypeString}) ||
		!FieldViewAllowed(FieldViewLabel, FieldDef{Type: TypeTimestamp}) || FieldViewAllowed("switch", FieldDef{Type: TypeBool}) {
		t.Fatal("FieldViewAllowed")
	}
}
