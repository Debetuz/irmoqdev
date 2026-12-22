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
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				for _, fl := range st.Fields.List {
					if fl.Tag == nil {
						continue
					}
					tag, _ := strconv.Unquote(fl.Tag.Value)
					key, _, _ := strings.Cut(reflect.StructTag(tag).Get("yaml"), ",")
					if key == "" || key == "-" {
						continue
					}
					k := ts.Name.Name + "." + key
					if v := schemaKeys()[k]; v == "" {
						t.Errorf("metadata/schema_keys.txt da yöq: qöşing \"%s <kalit çiqadigan IRMOQ versiyasi>\" (%s)", k, f)
					} else if !appVersionRe.MatchString(v) {
						t.Errorf("%s: notöğri versiya %q", k, v)
					}
				}
			}
		}
	}
}
