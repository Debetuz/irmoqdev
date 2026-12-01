package businesslogic

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/metadata"
)

// Umumiy skript modullari (2026-12-01): sxemadagi modules/*.tengo -> import("nom").
func TestRun_SchemaModules(t *testing.T) {
	fs := fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")},
		"modules/calc.tengo":  &fstest.MapFile{Data: []byte("double := func(x) { return x + x }\nexport {double: double}\n")},
	}
	reg, err := metadata.LoadFS(fs, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	if _, ok := reg.Modules["calc"]; !ok {
		t.Fatalf("Modules = %v", reg.Modules)
	}
	if _, err := Run(reg, `c := import("calc"); if c.double(decimal("2.5")) != decimal("5") { reject("xato") }`, ScriptContext{}); err != nil {
		t.Errorf("modul chaqiruvi: %v", err)
	}
	if _, err := Run(reg, `import("yoq")`, ScriptContext{}); err == nil || !strings.Contains(err.Error(), "yoq") {
		t.Errorf("noma'lum modul: %v", err)
	}
	// Modul matni sxema versiyasiga kiradi.
	fs["modules/calc.tengo"] = &fstest.MapFile{Data: []byte("export {}\n")}
	reg2, err := metadata.LoadFS(fs, ".")
	if err != nil || reg2.Version == reg.Version {
		t.Errorf("versiya o'zgarmadi: %v", err)
	}
	fs["modules/bad-name.tengo"] = &fstest.MapFile{Data: []byte("export {}\n")}
	if _, err := metadata.LoadFS(fs, "."); err == nil {
		t.Errorf("noto'g'ri modul nomi rad etilmadi")
	}
}
