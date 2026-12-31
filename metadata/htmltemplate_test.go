package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

const htmlCatalog = `kind: catalog
name: Clients
attributes:
  - {name: title, type: string, length: 50}
  - {name: tin, type: string, length: 9}
`

func htmlDoc(printForm, form string) string {
	return `kind: document
name: Bill
header:
  - {name: client, type: ref, ref: Catalog.Clients}
  - {name: note, type: string, length: 50}
tabular_sections:
  rows:
    - {name: qty, type: decimal, precision: 15, scale: 3}
print_forms:
  - name: Form
` + printForm + form
}

func loadHTML(t *testing.T, doc, cat string) (*SchemaRegistry, error) {
	t.Helper()
	return LoadFS(fstest.MapFS{"bill.yaml": &fstest.MapFile{Data: []byte(doc)}, "clients.yaml": &fstest.MapFile{Data: []byte(cat)}}, ".")
}

func TestHTMLTemplate(t *testing.T) {
	ok := `    html: |
      <h1>{{.Title}} {{.Header.note}} {{.Header.date}}</h1>
      {{with index .Header "client.tin"}}<i>{{.}}</i>{{end}}
      {{range .Sections.rows}}<p>{{.n}} {{.qty}} {{$.Header.client}}</p>{{end}}
`
	form := `form:
  html:
    - name: Info
      title: Ma'lumot
      template: "<b>{{.Header.note}}</b>"
`
	cat := htmlCatalog + "form:\n  html:\n    - {name: Card, template: \"{{.Header.tin}}\"}\n"
	reg, err := loadHTML(t, htmlDoc(ok, form), cat)
	if err != nil {
		t.Fatal(err)
	}
	pf := reg.Documents["Bill"].PrintForms[0]
	if pf.HTML == nil || len(pf.HTML.Extras) != 1 || pf.HTML.Extras[0] != "client.tin" {
		t.Fatalf("html = %+v", pf.HTML)
	}
	if b := reg.Documents["Bill"].Form.FormHTMLBlock("info"); b == nil || b.HTML == nil || b.Title != "Ma'lumot" {
		t.Fatalf("forma bloki: %+v", b)
	}
	if b := reg.Catalogs["Clients"].Form.FormHTMLBlock("Card"); b == nil || b.HTML == nil {
		t.Fatalf("ma'lumotnoma bloki: %+v", b)
	}

	for pfText, want := range map[string]string{
		"    html: \"{{.Header.nope}}\"\n":                                                        `"nope" - bunday maydon yo'q`,
		"    html: \"{{.Header.number}}\"\n":                                                      `"number" - bunday maydon yo'q`, // raqamlash yo'q
		"    html: \"{{range .Sections.rows}}{{.price}}{{end}}\"\n":                               `"price" - rows tabel qismida`,
		"    html: \"{{range .Sections.lines}}{{end}}\"\n":                                        `"lines" - bunday tabel qismi yo'q`,
		"    html: \"{{.Foo}}\"\n":                                                                `"Foo" - noma'lum nom`,
		"    html: \"{{index .Header \\\"client.nope\\\"}}\"\n":                                   `client.nope`,
		"    html: \"{{.Header.note\"\n":                                                          "HTML shablon",
		"    html: \" \"\n":                                                                       "bo'sh",
		"    html: \"x\"\n    layout: {columns: [10], areas: [{name: a, rows: [{cells: []}]}]}\n": "birga ishlatilmaydi",
	} {
		_, err := loadHTML(t, htmlDoc(pfText, ""), htmlCatalog)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: kutilgan %q, olindi %v", pfText, want, err)
		}
	}
	for f, want := range map[string]string{
		"form:\n  html:\n    - {name: \"a b\", template: x}\n":                         "lotin harf",
		"form:\n  html:\n    - {name: A, template: x}\n    - {name: a, template: y}\n": "takrorlangan",
		"form:\n  html:\n    - {name: A, template: \"{{.Header.qty}}\"}\n":             `"qty" - bunday maydon yo'q`,
	} {
		_, err := loadHTML(t, htmlDoc("    html: x\n", f), htmlCatalog)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: kutilgan %q, olindi %v", f, want, err)
		}
	}
	// Ma'lumotnomada ham havola yo'li tekşiriladi (0.67 gaça umuman yöq edi).
	_, err = loadHTML(t, htmlDoc("    html: x\n", ""), htmlCatalog+"form:\n  html:\n    - {name: C, template: \"{{index .Header \\\"title.x\\\"}}\"}\n")
	if err == nil || !strings.Contains(err.Error(), "ma'lumotnomaga havola emas") {
		t.Errorf("ma'lumotnoma extra: %v", err)
	}
}
