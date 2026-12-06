package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// documents.<Nom>.add ishlovda (2026-12-07): bufer, id qaytariladi, `post` faqat ishlovda.

func processorDocSchema(t *testing.T, script string) (*metadata.SchemaRegistry, *metadata.ProcessorDef) {
	t.Helper()
	reg, err := metadata.LoadFS(fstest.MapFS{
		"items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 30\n")},
		"sale.yaml":  &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - name: note\n    type: string\n    length: 30\ntabular_sections:\n  rows:\n    - name: item\n      type: ref\n      ref: Catalog.Items\n")},
		"p.yaml":     &fstest.MapFile{Data: []byte("kind: processor\nname: P\nscript_inline: |\n" + indentScript(script))},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := reg.Processor("P")
	return reg, p
}

func TestRunProcessor_Documents(t *testing.T) {
	reg, p := processorDocSchema(t, `it := catalogs.Items.add({title: "A"})
d := documents.Sale.add({header: {note: "n1"}, sections: {rows: [{item: it}]}, post: true})
documents.Sale.add({header: {note: "n2"}})
log(it, d)`)
	res, err := RunProcessor(reg, ProcessorContext{Processor: p})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Creates) != 1 || len(res.Documents) != 2 {
		t.Fatalf("creates %+v, documents %+v", res.Creates, res.Documents)
	}
	it, d := res.Creates[0].ID, res.Documents[0]
	if it == "" || d.ID == "" || !d.Post || res.Documents[1].Post {
		t.Errorf("id/post: %+v %+v", res.Creates[0], res.Documents)
	}
	if len(res.Log) != 1 || res.Log[0] != it+" "+d.ID {
		t.Errorf("skript qaytargan id'lar: %v", res.Log)
	}
	rows, _ := d.Sections["rows"].([]interface{})
	if len(rows) != 1 || rows[0].(map[string]interface{})["item"] != it {
		t.Errorf("hujjat yangi elementga havola qilishi kerak: %+v", d.Sections)
	}
}

func TestRunProcessor_DocumentsErrors(t *testing.T) {
	cases := map[string]string{
		"noma'lum hujjat": `documents.Nope.add({header: {}})`,
		"noma'lum kalit":  `documents.Sale.add({header: {}, zzz: 1})`,
		"post bool emas":  `documents.Sale.add({header: {}, post: "ha"})`,
		"header map emas": `documents.Sale.add({header: 1})`,
	}
	for name, script := range cases {
		reg, p := processorDocSchema(t, script)
		if res, err := RunProcessor(reg, ProcessorContext{Processor: p}); err == nil || res != nil {
			t.Errorf("%s: xato kutilgan, %v %v", name, res, err)
		}
	}
}

// HTTP servisda `post` yo'q: javob va idempotentlik kaliti bitta tranzaksiyada, o'tkazish - alohida.
func TestHTTPService_DocumentsNoPost(t *testing.T) {
	reg, err := metadata.LoadFS(fstest.MapFS{
		"sale.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: Sale\nheader:\n  - name: note\n    type: string\n    length: 30\n")},
		"svc.yaml": &fstest.MapFile{Data: []byte("kind: http_service\nname: S\nhandlers:\n  - method: POST\n    path: a\n" +
			"    script_inline: |\n      documents.Sale.add({header: {note: \"x\"}, post: true})\n")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	svc := reg.HTTPServices["S"]
	_, err = RunHTTPService(reg, HTTPServiceContext{Service: svc, Handler: &svc.Handlers[0], Request: HTTPRequest{Method: "POST"}})
	if err == nil || !strings.Contains(err.Error(), `noma'lum kalit "post"`) {
		t.Errorf("post HTTP servisda rad etilishi kerak: %v", err)
	}
}
