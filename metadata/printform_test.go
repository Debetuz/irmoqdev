package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Bosma shakllar (2026-09-18): YAML tahlili va validatsiya.

const printDocBase = `kind: document
name: Sale
header:
  - name: customer
    type: string
    length: 50
tabular_sections:
  rows:
    - name: item
      type: string
      length: 50
`

func printSchema(t *testing.T, extra string) (*SchemaRegistry, error) {
	t.Helper()
	return LoadFS(fstest.MapFS{
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(printDocBase + extra)},
	}, ".")
}

func TestLoadFS_PrintForms_OK(t *testing.T) {
	reg, err := printSchema(t, `numbering:
  prefix: "S-"
print_forms:
  - name: Invoice
    title: Hisob-faktura
    heading: "Hisob-faktura {number}"
    fields: [customer]
    sections: [rows]
    footer: "Xaridor: {customer}"
  - name: Short
`)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	pf := reg.Documents["Sale"].PrintForms
	if len(pf) != 2 || pf[0].Name != "Invoice" || pf[0].Heading != "Hisob-faktura {number}" {
		t.Fatalf("PrintForms: %+v", pf)
	}
	if pf[1].Title != "Short" {
		t.Errorf("sarlavha standarti nom bo'lishi kerak: %q", pf[1].Title)
	}
}

func TestLoadFS_PrintForms_NotDeclared(t *testing.T) {
	reg, err := printSchema(t, "")
	if err != nil || len(reg.Documents["Sale"].PrintForms) != 0 {
		t.Fatalf("bosma shaklsiz hujjat: %v", err)
	}
}

func TestLoadFS_PrintForms_Validation(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"takror nom", "print_forms:\n  - name: A\n  - name: A\n", "takrorlangan"},
		{"noto'g'ri nom", "print_forms:\n  - name: \"1x\"\n", "identifikator"},
		{"noma'lum maydon", "print_forms:\n  - name: A\n    fields: [zzz]\n", "sarlavha maydoni emas"},
		{"takror maydon", "print_forms:\n  - name: A\n    fields: [customer, customer]\n", "takrorlangan"},
		{"noma'lum tabel qismi", "print_forms:\n  - name: A\n    sections: [zzz]\n", "tabel qismi yo'q"},
		{"noma'lum o'rinbosar", "print_forms:\n  - name: A\n    heading: \"X {zzz}\"\n", "{zzz}"},
		{"number raqamlashsiz", "print_forms:\n  - name: A\n    heading: \"X {number}\"\n", "{number}"},
		{"footer o'rinbosar", "print_forms:\n  - name: A\n    footer: \"{zzz}\"\n", "{zzz}"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := printSchema(t, c.body)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("xato %q kutilgandi, olingani: %v", c.want, err)
			}
		})
	}
}
