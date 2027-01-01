package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

func linkSchema(t *testing.T, script string) (*metadata.SchemaRegistry, *metadata.ProcessorDef) {
	t.Helper()
	fs := fstest.MapFS{
		"c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Counterparties\nattributes:\n  - {name: title, type: string, length: 100}\n")},
		"d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - {name: customer, type: ref, ref: Catalog.Counterparties}\n  - {name: note, type: string, length: 50, optional: true}\n")},
		"r.yaml": &fstest.MapFile{Data: []byte("kind: report\nname: SalesByCustomer\nsource: Document.Sale\ncolumns: [customer]\n")},
		"p.yaml": &fstest.MapFile{Data: []byte("kind: processor\nname: P\nscript_inline: |\n" + indentScript(script))},
	}
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := reg.Processor("P")
	return reg, p
}

func TestLinks_BuildAndOpen(t *testing.T) {
	script := `log(link.list("Document.Sale", {customer: "a b&c", posted: "true"}))
log(link.report("SalesByCustomer", {customer: "x1"}))
log(link.report("SalesByCustomer", {customer__in: "x1,x2"}))
log(link.form("Document.Sale", "id-1"))
log(link.list("Catalog.Counterparties"))
open_list("Document.Sale", {customer: "c1"})
open_form("Catalog.Counterparties", "e1")
notify("ali", "Yangi buyurtma", link.form("Document.Sale", "d9"))`
	reg, p := linkSchema(t, script)
	res, err := RunProcessor(reg, ProcessorContext{Processor: p})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"#/document/Sale?customer=a+b%26c&posted=true", "#/report/SalesByCustomer?customer=x1", "#/report/SalesByCustomer?customer__in=x1%2Cx2", "#/document/Sale/id-1", "#/catalog/Counterparties"}
	if strings.Join(res.Log, "|") != strings.Join(want, "|") {
		t.Fatalf("log:\n%v\n%v", res.Log, want)
	}
	if len(res.Open) != 2 || res.Open[0].Href != "#/document/Sale?customer=c1" || res.Open[1].Href != "#/catalog/Counterparties/e1" {
		t.Fatalf("open: %+v", res.Open)
	}
	if len(res.Notifications) != 1 || res.Notifications[0].Link != "#/document/Sale/d9" {
		t.Fatalf("notify: %+v", res.Notifications)
	}
}

func TestLinks_Errors(t *testing.T) {
	cases := map[string]string{
		`link.list("Document.Nope")`:                            "sxemada yo'q",
		`link.list("Document.Sale", {nope: "1"})`:               `"nope" filtri yo'q`,
		`link.list("Sale")`:                                     "Document.X",
		`link.report("Document.Sale")`:                          "sxemada yo'q",
		`link.list("Report.SalesByCustomer")`:                   "Document.X",
		`link.form("Document.Sale", "")`:                        "böş bo'lmagan",
		`link.list("Document.Sale", "x")`:                       "xarita",
		`notify("ali", "x", "http://evil")`:                     `"#/..."`,
		`for i := 0; i < 6; i++ { open_list("Document.Sale") }`: "5 ta sahifa",
	}
	for src, want := range cases {
		reg, p := linkSchema(t, src)
		_, err := RunProcessor(reg, ProcessorContext{Processor: p})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", src, err)
		}
	}
}
