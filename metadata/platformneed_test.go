package metadata

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/version"
)

func loadFiles(files map[string]string) (*SchemaRegistry, error) {
	m := fstest.MapFS{}
	for k, v := range files {
		m[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return LoadFS(m, ".")
}

const futureCatalog = "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50, kelajak: true}\n"

// Yangiroq platforma talab qilinsa - faqat şu xabar: nomaʼlum kalitlar (app.yaml'ning özida ham) sanab çiqilmaydi.
func TestLoad_NewerPlatformBeforeUnknownKeys(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"boşqa faylda":   {"app.yaml": aboutApp + "min_platform: \"99.0\"\n", "catalogs/items.yaml": futureCatalog},
		"app.yaml özida": {"app.yaml": aboutApp + "min_platform: \"99.0\"\nkelajak: {a: 1}\n"},
		"yangi kind":     {"app.yaml": aboutApp + "min_platform: \"99.0\"\n", "x.yaml": "kind: kelajak_turi\nname: X\n"},
		"nashr qatlami":  {"app.yaml": aboutApp, "app_edition.yaml": "kind: app_edition\nmin_platform: \"99.0\"\nkelajak: 1\n"},
		"qöştirnoqsiz":   {"app.yaml": aboutApp + "min_platform: 99.0\n", "catalogs/items.yaml": futureCatalog},
	} {
		_, err := loadFiles(files)
		es, ok := err.(SchemaErrors)
		if !ok || len(es) != 1 || !strings.Contains(es[0].Msg, "IRMOQ 99.0") || !strings.Contains(es[0].Msg, version.Version) {
			t.Errorf("%s: bitta aniq xabar kutilgan: %v", name, err)
		}
	}
}

// min_platform past yozilgan (GishtZavod hodisasi): xato nomaʼlum kalitni, qatorini va mumkin bölgan sababni aytadi.
func TestLoad_UnknownKeyHintsNewerPlatform(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"kalit": {"app.yaml": aboutApp + "min_platform: \"0.1\"\n", "catalogs/items.yaml": futureCatalog},
		"kind":  {"x.yaml": "kind: kelajak_turi\nname: X\n"},
	} {
		_, err := loadFiles(files)
		if err == nil || !strings.Contains(err.Error(), "platformani yangilang") || !strings.Contains(err.Error(), "IRMOQ "+version.Version) {
			t.Errorf("%s: %v", name, err)
		}
		if name == "kalit" && (!strings.Contains(err.Error(), `4-qator: noma'lum kalit "kelajak"`) || strings.Contains(err.Error(), "not found in type")) {
			t.Errorf("kalit xabari: %v", err)
		}
	}
	// Boşqa turdagi xatoda platforma haqida gap yöq.
	if _, err := loadFiles(map[string]string{"catalogs/items.yaml": "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: strin}\n"}); err == nil || strings.Contains(err.Error(), "platformani yangilang") {
		t.Errorf("oddiy xato: %v", err)
	}
}

func TestLoad_NeededPlatform(t *testing.T) {
	cat := "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"
	reg, err := loadFiles(map[string]string{"catalogs/items.yaml": cat})
	if err != nil || reg.NeededPlatform.Version != "0.6.2" {
		t.Fatalf("asosiy kalitlar: %+v %v", reg, err)
	}
	reg, err = loadFiles(map[string]string{"catalogs/items.yaml": cat + "form:\n  layout:\n    - {group: G, items: [{field: title, view: input}]}\n"})
	if err != nil {
		t.Fatal(err)
	}
	if n := reg.NeededPlatform; n.Version != "0.55.0" || n.Key != "view" || n.File != "catalogs/items.yaml" {
		t.Errorf("view: %+v", n)
	}
}

// Kalit emas, skriptdagi yangi nom ham versiya talab qiladi: eski platformada u faqat işlayotganda yiqilardi.
func TestLoad_NeededPlatform_ScriptNames(t *testing.T) {
	cat := "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"
	proc := func(script string) string {
		return "kind: processor\nname: Job\nscript_inline: |\n  " + script + "\n"
	}
	for _, c := range []struct {
		name, file, body, want string
	}{
		{"skript", "processors/job.yaml", proc(`log(string(len(query.privileged.find("Catalog.Items", {}))))`), "0.61.0"},
		{"boşliq bilan", "processors/job.yaml", proc(`log(string(len(query . privileged.find("Catalog.Items", {}))))`), "0.61.0"},
		{"izohda", "processors/job.yaml", proc(`log("x") // query.privileged kerak emas`), "0.6.2"},
		{"matnda", "processors/job.yaml", proc(`log("query.privileged")`), "0.6.2"},
		{"modul", "modules/util.tengo", "export { n: func(query) { return len(query.privileged.find(\"Catalog.Items\", {})) } }\n", "0.61.0"},
	} {
		reg, err := loadFiles(map[string]string{"catalogs/items.yaml": cat, c.file: c.body})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		n := reg.NeededPlatform
		if c.want == "0.61.0" && (n.Version != c.want || n.Key != "query.privileged" || n.File != c.file) {
			t.Errorf("%s: %+v", c.name, n)
		}
		if c.want != "0.61.0" && n.Key == "query.privileged" {
			t.Errorf("%s: skriptda işlatilmagan: %+v", c.name, n)
		}
	}
}

// checkSchemaKeys - st ning yaml kalitlari; nomsiz içki struct kaliti "rawApp.backup.every" körinişida yoziladi.
func checkSchemaKeys(t *testing.T, file, owner string, st *ast.StructType) {
	t.Helper()
	for _, fl := range st.Fields.List {
		if fl.Tag == nil {
			continue
		}
		tag, _ := strconv.Unquote(fl.Tag.Value)
		key, _, _ := strings.Cut(reflect.StructTag(tag).Get("yaml"), ",")
		if key == "" || key == "-" {
			continue
		}
		k := owner + "." + key
		if v := schemaKeys()[k]; v == "" {
			t.Errorf("metadata/schema_keys.txt da yöq: qöşing \"%s <kalit çiqadigan IRMOQ versiyasi>\" (%s)", k, file)
		} else if !appVersionRe.MatchString(v) {
			t.Errorf("%s: notöğri versiya %q", k, v)
		}
		inner := fl.Type
		for {
			switch x := inner.(type) {
			case *ast.StarExpr:
				inner = x.X
				continue
			case *ast.ArrayType:
				inner = x.Elt
				continue
			case *ast.MapType:
				inner = x.Value
				continue
			}
			break
		}
		if in, ok := inner.(*ast.StructType); ok {
			checkSchemaKeys(t, file, k, in)
		}
	}
}

// Har xom struct kaliti schema_keys.txt da bölişi şart: yangi kalit qöşgan dasturçi versiyasini yozadi.
func TestSchemaKeys_Complete(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(token.NewFileSet(), f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range af.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, sp := range gd.Specs {
				ts, ok := sp.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if st, ok := ts.Type.(*ast.StructType); ok {
					checkSchemaKeys(t, f, ts.Name.Name, st)
				}
			}
		}
	}
}

// Kalit eski, qiymati yangi: 0.59 dagi rol amallarini 0.58 "amali noma'lum" deb rad etadi - maslahat şuni ham köradi.
// Nomsiz içki guruhlar va turli köriniş (matn yoki xarita) dagi kalitlar ham hisobga olinadi.
func TestLoad_NeededPlatformValuesAndNested(t *testing.T) {
	cat := "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"
	doc := "kind: document\nname: Sale\nheader:\n  - {name: note, type: string, length: 50}\n"
	role := func(acts string) string {
		return "kind: role\nname: Seller\npermissions:\n  documents: {Sale: [" + acts + "]}\n"
	}
	for name, c := range map[string]struct{ file, body, ver, key string }{
		"post":          {"roles/r.yaml", role("read, write, post"), "0.6.2", ""},
		"create":        {"roles/r.yaml", role("read, create"), "0.45.0", "create"},
		"post_only":     {"roles/r.yaml", role("read, post_only"), "0.59.0", "post_only"},
		"unpost":        {"roles/r.yaml", role("read, unpost"), "0.59.0", "unpost"},
		"edit_posted":   {"roles/r.yaml", role("read, write, edit_posted"), "0.59.0", "edit_posted"},
		"backdate":      {"roles/r.yaml", role("read, backdate"), "0.59.0", "backdate"},
		"system: ai":    {"roles/r.yaml", "kind: role\nname: Seller\npermissions:\n  system: [ai]\n", "0.9.0", "ai"},
		"jurnal ustuni": {"journals/j.yaml", "kind: journal\nname: J\ndocuments: [Sale]\ncolumns:\n  - {name: note, from: {Sale: note}}\n", "0.16.0", "name"},
	} {
		reg, err := loadFiles(map[string]string{"catalogs/items.yaml": cat, "documents/sale.yaml": doc, c.file: c.body})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if n := reg.NeededPlatform; n.Version != c.ver || (c.key != "" && n.Key != c.key) {
			t.Errorf("%s: %+v, kutilgan %s %s", name, n, c.ver, c.key)
		}
	}
	for k := range nodeShapes {
		if schemaKeys()[k] == "" {
			t.Errorf("nodeShapes: %q degan kalit yöq", k)
		}
	}
}

// Rolga yangi amal qöşgan dasturçi uning versiyasini ham yozadi.
func TestSchemaKeys_RoleActions(t *testing.T) {
	for group, acts := range roleActions {
		for _, a := range acts {
			if schemaKeys()["rawRolePerms."+group+"="+a] == "" {
				t.Errorf("metadata/schema_keys.txt da yöq: qöşing \"rawRolePerms.%s=%s <versiya>\"", group, a)
			}
		}
	}
	for _, a := range []string{SystemQuery, SystemAI, SystemBIAuthor} {
		if schemaKeys()["rawRolePerms.system="+a] == "" {
			t.Errorf("metadata/schema_keys.txt da yöq: rawRolePerms.system=%s", a)
		}
	}
}
