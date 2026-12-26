package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

const draftDocYAML = `kind: document
name: Order
incomplete_drafts: true
header:
  - {name: partner, type: ref, ref: Catalog.Partners}
  - {name: title, type: string, length: 20}
  - {name: urgent, type: bool}
  - {name: note, type: string, length: 20, optional: true}
  - {name: reason, type: string, length: 20, optional: true, required_when: [{field: urgent, equals: true}]}
  - {name: total, type: decimal, precision: 18, scale: 2, formula: "sum(rows.amount)"}
tabular_sections:
  rows:
    - {name: item, type: ref, ref: Catalog.Partners}
    - {name: amount, type: decimal, precision: 18, scale: 2}
`

const draftPartners = "kind: catalog\nname: Partners\nattributes:\n  - {name: title, type: string, length: 50}\n"

func loadDraft(doc string) (*SchemaRegistry, error) {
	return LoadFS(fstest.MapFS{"o.yaml": {Data: []byte(doc)}, "p.yaml": {Data: []byte(draftPartners)}}, ".")
}

// Töliq bölmagan qoralama (0.59, A3): qoralama körinişida maydonlar ixtiyoriy, hujjatning özida qoida özgarmaydi.
func TestDocumentIncompleteDrafts(t *testing.T) {
	const post = "script_inline: |\n  x := 1\n"
	reg, err := loadDraft(draftDocYAML + post)
	if err != nil {
		t.Fatal(err)
	}
	d := reg.Documents["Order"]
	if !d.IncompleteDrafts {
		t.Fatal("incomplete_drafts öqilmadi")
	}
	v := d.DraftView()
	if v == d {
		t.Fatal("qoralama körinişi alohida bölişi kerak")
	}
	want := map[string]bool{"partner": true, "title": true, "urgent": false, "note": true, "reason": true, "total": false}
	for _, f := range v.HeaderFields {
		if f.Optional != want[f.Name] {
			t.Errorf("qoralama: %s optional %v, kutilgan %v", f.Name, f.Optional, want[f.Name])
		}
		if len(f.RequiredWhen) > 0 {
			t.Errorf("qoralama: %s da required_when qoldi", f.Name)
		}
		if h, ok := v.Header(f.Name); !ok || h.Optional != f.Optional {
			t.Errorf("Header(%s) boşqa taʼrif berdi", f.Name)
		}
	}
	for _, f := range v.TabularSections["rows"] {
		if !f.Optional {
			t.Errorf("qoralama: rows.%s majburiy qoldi", f.Name)
		}
	}
	// Asl hujjatga tegilmagan.
	if p, _ := d.Header("partner"); p.Optional || d.HeaderFields[0].Optional || d.TabularSections["rows"][0].Optional || len(d.HeaderFields[4].RequiredWhen) != 1 {
		t.Error("qoralama körinişi asl hujjatni özgartirdi")
	}

	// Kalitsiz hujjat: körinişi özi.
	reg, err = loadDraft(strings.Replace(draftDocYAML, "incomplete_drafts: true\n", "", 1) + post)
	if err != nil {
		t.Fatal(err)
	}
	if d := reg.Documents["Order"]; d.IncompleteDrafts || d.DraftView() != d {
		t.Error("kalitsiz hujjat özgarmasligi kerak")
	}

	// Ötkazilmaydigan hujjatda toliqlik heç qaçon tekşirilmasdi.
	for what, y := range map[string]string{"skriptsiz": draftDocYAML, "posting: false": draftDocYAML + post + "posting: false\n"} {
		if _, err := loadDraft(y); err == nil || !strings.Contains(err.Error(), "incomplete_drafts") {
			t.Errorf("%s: xato kutilgan edi, %v", what, err)
		}
	}
}
