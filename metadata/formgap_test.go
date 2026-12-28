package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// form.gap (2026-12-28): faqat hujjat formasida va AppFormGaps dagi qiymat; ui.form_gap ham şu röyxatdan.
func TestLoad_FormGap(t *testing.T) {
	load := func(app, doc, cat string) (*SchemaRegistry, error) {
		return LoadFS(fstest.MapFS{
			"app.yaml":         &fstest.MapFile{Data: []byte("kind: app\n" + app)},
			"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n  - {name: note, type: string, length: 10}\n" + doc)},
			"catalogs/c.yaml":  &fstest.MapFile{Data: []byte("kind: catalog\nname: C\nattributes:\n  - {name: note, type: string, length: 10}\n" + cat)},
		}, ".")
	}
	reg, err := load("ui: {form_gap: 8}\n", "form: {gap: 0}\n", "")
	if err != nil {
		t.Fatal(err)
	}
	if g := reg.Documents["D"].Form.Gap; reg.UI().FormGap != "8" || g == nil || *g != 0 {
		t.Errorf("form_gap %q, gap %v", reg.UI().FormGap, g)
	}
	for _, x := range []struct{ app, doc, cat, want string }{
		{"ui: {form_gap: 7}\n", "", "", "ui.form_gap"},
		{"", "form: {gap: 7}\n", "", "form.gap 7"},
		{"", "", "form: {gap: 6}\n", "faqat hujjat formasida"},
	} {
		if _, err := load(x.app, x.doc, x.cat); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%q kutilgandi, olingani %v", x.want, err)
		}
	}
}
