package schemacheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func fsOf(m map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for k, v := range m {
		out[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return out
}

const itemsYAML = "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 100}\n"

func one(t *testing.T, ps []Problem, path string, line, col int, sev, msg string) {
	t.Helper()
	if len(ps) != 1 {
		t.Fatalf("1 ta muammo kutilgan: %+v", ps)
	}
	p := ps[0]
	if p.Path != path || p.Line != line || (col > 0 && p.Column != col) || p.Severity != sev || !strings.Contains(p.Message, msg) {
		t.Fatalf("kutilgan %s:%d:%d %s %q, olindi %+v", path, line, col, sev, msg, p)
	}
}

func TestCheck_SchemaErrorLine(t *testing.T) {
	ps := Check(fsOf(map[string]string{
		"catalogs/items.yaml": itemsYAML,
		"documents/sale.yaml": "kind: document\nname: Sale\nheader:\n  - name: number\n    type: string\n    length: 20\n  - name: item\n    type: ref\n    ref: Catalog.Itemz\n",
	}))
	one(t, ps, "documents/sale.yaml", 9, 5, "error", "Itemz")
}

func TestCheck_YAMLErrorLine(t *testing.T) {
	ps := Check(fsOf(map[string]string{"catalogs/items.yaml": itemsYAML + "atributes: []\n"}))
	if len(ps) == 2 && ps[0].Path == "" { // umumiy izoh: kalit yangiroq platformaniki bölişi mumkin
		ps = ps[1:]
	}
	one(t, ps, "catalogs/items.yaml", 5, 1, "error", "atributes")
}

func TestCheck_ScriptSyntaxAndUnknownName(t *testing.T) {
	doc := "kind: processor\nname: P\nscript_inline: |\n  x := 1\n\n  if x == 1 {\n    lgo(\"a\")\n    y = 2\n  }\n"
	ps := Check(fsOf(map[string]string{"catalogs/items.yaml": itemsYAML, "processors/p.yaml": doc}))
	if len(ps) != 2 || ps[0].Line != 7 || ps[0].Column != 5 || ps[0].Name != "lgo" || ps[0].Severity != "warning" || ps[1].Line != 8 || ps[1].Name != "y" {
		t.Fatalf("lgo (7-qator) va y (8-qator) kutilgan: %+v", ps)
	}
	bad := "kind: processor\nname: P\nscript_inline: |\n  x := 1\n  if x == {\n  }\n"
	ps = Check(fsOf(map[string]string{"catalogs/items.yaml": itemsYAML, "processors/p.yaml": bad}))
	if len(ps) == 0 || ps[0].Severity != "error" || ps[0].Line < 5 || ps[0].Line > 6 {
		t.Fatalf("sintaksis xatosi 5-6-qatorda kutilgan: %+v", ps)
	}
}

func TestCheck_ModuleSeesNoGlobals(t *testing.T) {
	files := map[string]string{
		"catalogs/items.yaml": itemsYAML,
		"modules/calc.tengo":  "sum := func(a, b) {\n\treturn a + movements\n}\nexport {sum: sum}\n",
		"processors/p.yaml":   "kind: processor\nname: P\nscript_inline: |\n  c := import(\"calc\")\n  log(c.sum(1, 2))\n",
	}
	// Xato faqat modulning özida, uni ulagan işlovda emas.
	one(t, Check(fsOf(files)), "modules/calc.tengo", 2, 0, "error", "movements")
	if ps := Check(fsOf(files), "processors/p.yaml"); len(ps) != 0 {
		t.Fatalf("işlovda muammo yöq: %+v", ps)
	}
}

// Repodagi hamma konfiguratsiya toza: yolg'on ogohlantiriş Konfiguratorni keraksiz qiladi.
func TestCheck_RepoConfigsClean(t *testing.T) {
	dirs, _ := filepath.Glob("../../configs/*")
	ex, _ := filepath.Glob("../../examples/*")
	n := 0
	for _, d := range append(dirs, ex...) {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			continue
		}
		n++
		fsys, err := DirFS(d)
		if err != nil {
			t.Errorf("%s: %v", d, err)
			continue
		}
		for _, p := range Check(fsys) {
			t.Errorf("%s: %+v", d, p)
		}
	}
	if n < 2 {
		t.Fatalf("konfiguratsiyalar topilmadi: %d", n)
	}
}
