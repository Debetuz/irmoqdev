package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Forma joylashuvi (2026-09-18, "Forma dizayneri"): YAML tahlili va
// validatsiya (sof presentation-darajasidagi, storage'ga ta'sir qilmaydi).

func formDocSchema(t *testing.T, form string) (*SchemaRegistry, error) {
	t.Helper()
	doc := `kind: document
name: Sale
header:
  - name: customer
    type: string
    length: 50
  - name: warehouse
    type: string
    length: 50
  - name: comment
    type: string
    length: 200
tabular_sections:
  rows:
    - name: item
      type: string
      length: 50
    - name: quantity
      type: decimal
      precision: 18
      scale: 3
    - name: price
      type: decimal
      precision: 18
      scale: 2
` + form
	return LoadFS(fstest.MapFS{
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(doc)},
	}, ".")
}

func TestLoadFS_Form_NotDeclared(t *testing.T) {
	reg, err := formDocSchema(t, "")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	d, _ := reg.Document("Sale")
	if d.Form != nil {
		t.Errorf("Form nil bo'lishi kerak edi: %+v", d.Form)
	}
}

func TestLoadFS_Form_GroupsAndSections(t *testing.T) {
	form := `form:
  groups:
    - title: "Xaridor"
      fields: [customer, warehouse]
      columns: 2
    - title: "Izoh"
      fields: [comment]
  sections:
    rows:
      columns: [item, quantity, price]
`
	reg, err := formDocSchema(t, form)
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	d, _ := reg.Document("Sale")
	if d.Form == nil {
		t.Fatal("Form nil")
	}
	if len(d.Form.Groups) != 2 {
		t.Fatalf("2 ta guruh kutilgandi, olingani %d", len(d.Form.Groups))
	}
	g0 := d.Form.Groups[0]
	if g0.Title != "Xaridor" || g0.Columns != 2 || len(g0.Fields) != 2 {
		t.Errorf("groups[0]: %+v", g0)
	}
	g1 := d.Form.Groups[1]
	if g1.Columns != 1 {
		t.Errorf("groups[1].Columns standart 1 bo'lishi kerak edi: %d", g1.Columns)
	}
	sec, ok := d.Form.Sections["rows"]
	if !ok || len(sec.Columns) != 3 {
		t.Errorf("sections[rows]: %+v (ok=%v)", sec, ok)
	}
}

func TestLoadFS_Form_Validation(t *testing.T) {
	cases := []struct {
		name string
		form string
		want string
	}{
		{
			"noma'lum sarlavha maydoni",
			"form:\n  groups:\n    - fields: [notfound]\n",
			"bunday sarlavha maydoni yo'q",
		},
		{
			"tabel qismi maydoni guruhga qo'yilgan",
			"form:\n  groups:\n    - fields: [item]\n",
			"bunday sarlavha maydoni yo'q",
		},
		{
			"maydon ikki guruhda takrorlangan",
			"form:\n  groups:\n    - fields: [customer]\n    - fields: [customer]\n",
			"takrorlangan",
		},
		{
			"bo'sh guruh",
			"form:\n  groups:\n    - title: Bo'sh\n",
			"maydonlari bo'sh",
		},
		{
			"columns chegaradan tashqari",
			"form:\n  groups:\n    - fields: [customer]\n      columns: 9\n",
			"ruxsat etilgan oraliq",
		},
		{
			"noma'lum tabel qismi",
			"form:\n  sections:\n    notfound:\n      columns: [item]\n",
			"bunday tabel qismi yo'q",
		},
		{
			"noma'lum ustun",
			"form:\n  sections:\n    rows:\n      columns: [notfound]\n",
			"bunday ustun yo'q",
		},
		{
			"ustun takrorlangan",
			"form:\n  sections:\n    rows:\n      columns: [item, item]\n",
			"takrorlangan",
		},
		{
			"bo'sh columns",
			"form:\n  sections:\n    rows:\n      columns: []\n",
			"bo'sh",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := formDocSchema(t, c.form)
			if err == nil {
				t.Fatalf("xato kutilgandi (%s)", c.want)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("xato matnida %q kutilgandi, olingani: %v", c.want, err)
			}
		})
	}
}

func TestLoadFS_Form_Catalog(t *testing.T) {
	cat := `kind: catalog
name: Items
attributes:
  - name: title
    type: string
    length: 100
  - name: unit
    type: string
    length: 20
form:
  groups:
    - title: "Asosiy"
      fields: [title, unit]
`
	reg, err := LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte(cat)},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	c, _ := reg.Catalog("Items")
	if c.Form == nil || len(c.Form.Groups) != 1 || len(c.Form.Groups[0].Fields) != 2 {
		t.Errorf("Catalog.Form: %+v", c.Form)
	}
}
