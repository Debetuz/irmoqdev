package metadata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Paketlar (2026-12-12): app.yaml `packages:`, qidiruv, requires, şartnoma, dastur paket faylini almaştirişi.

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const pkgItems = "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n  - {name: ikpu, type: string, length: 20}\n"

func pkgTree(t *testing.T, app map[string]string) (root, appDir string) {
	t.Helper()
	root = t.TempDir()
	writeTree(t, root, map[string]string{
		"packages/fiscal/package.yaml":            "kind: package\nname: fiscal\nversion: 1.0.0\n",
		"packages/fiscal/modules/fiscal.tengo":    "export { name: \"base\" }\n",
		"packages/kassa/package.yaml":             "kind: package\nname: kassa\nversion: 1.0.0\nrequires: [fiscal]\ncontract:\n  catalogs: {Items: [ikpu]}\n  modules: [kassa_stock]\n",
		"packages/kassa/catalogs/terminals.yaml":  "kind: catalog\nname: PosTerminals\nattributes:\n  - {name: title, type: string, length: 50}\n",
		"packages/kassa/modules/kassa_note.tengo": "export { v: 1 }\n",
	})
	appDir = filepath.Join(root, "configs", "shop")
	writeTree(t, appDir, app)
	return root, appDir
}

func TestPackages_LoadAndOverride(t *testing.T) {
	root, appDir := pkgTree(t, map[string]string{
		"app.yaml":                  "kind: app\npackages: [kassa]\n",
		"catalogs/items.yaml":       pkgItems,
		"modules/kassa_stock.tengo": "export { out: func(x) { return x } }\n",
		"modules/fiscal.tengo":      "export { name: \"app\" }\n", // dastur paket faylini almaştiradi
	})
	reg, err := LoadDir(appDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Catalogs["PosTerminals"]; !ok {
		t.Fatal("paketdagi ma'lumotnoma yuklanmadi")
	}
	if len(reg.Packages) != 2 || reg.Packages[0].Name != "fiscal" || reg.Packages[1].Name != "kassa" {
		t.Fatalf("paketlar tartibi: %+v", reg.Packages)
	}
	if !strings.Contains(reg.Modules["fiscal"], "app") || reg.Modules["kassa_note"] == "" {
		t.Fatalf("modullar: %v", reg.Modules)
	}
	all, _, err := ExpandLayers([]string{appDir})
	if err != nil || len(all) != 3 || all[0] != filepath.Join(root, "packages", "fiscal") {
		t.Fatalf("qatlamlar: %v %v", all, err)
	}
}

func TestPackages_Errors(t *testing.T) {
	cases := []struct {
		name string
		app  map[string]string
		want string
	}{
		{"contract field", map[string]string{"app.yaml": "kind: app\npackages: [kassa]\n",
			"catalogs/items.yaml": "kind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n", "modules/kassa_stock.tengo": "export {}\n"}, `"ikpu" maydonini kutadi`},
		{"contract catalog", map[string]string{"app.yaml": "kind: app\npackages: [kassa]\n", "modules/kassa_stock.tengo": "export {}\n"}, "Catalog.Items ni kutadi"},
		{"contract module", map[string]string{"app.yaml": "kind: app\npackages: [kassa]\n", "catalogs/items.yaml": pkgItems}, "modules/kassa_stock.tengo"},
		{"not found", map[string]string{"app.yaml": "kind: app\npackages: [nope]\n", "catalogs/items.yaml": pkgItems}, `"nope" topilmadi`},
		{"bad name", map[string]string{"app.yaml": "kind: app\npackages: [Kassa]\n", "catalogs/items.yaml": pkgItems}, "kiçik lotin"},
	}
	for _, c := range cases {
		_, appDir := pkgTree(t, c.app)
		_, err := LoadDir(appDir)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: xato %v (%q kutilgan)", c.name, err, c.want)
		}
	}
}

func TestPackages_CycleAndPlatform(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"packages/a/package.yaml": "kind: package\nname: a\nrequires: [b]\n",
		"packages/b/package.yaml": "kind: package\nname: b\nrequires: [a]\n",
		"packages/c/package.yaml": "kind: package\nname: c\nmin_platform: \"99.0\"\n",
		"app1/app.yaml":           "kind: app\npackages: [a]\n",
		"app1/catalogs/x.yaml":    pkgItems,
		"app2/app.yaml":           "kind: app\npackages: [c]\n",
		"app2/catalogs/x.yaml":    pkgItems,
	})
	if _, err := LoadDir(filepath.Join(root, "app1")); err == nil || !strings.Contains(err.Error(), "halqa") {
		t.Errorf("halqa: %v", err)
	}
	if _, err := LoadDir(filepath.Join(root, "app2")); err == nil || !strings.Contains(err.Error(), "99.0") {
		t.Errorf("platforma: %v", err)
	}
}

func TestPackages_NoneIsUnchanged(t *testing.T) {
	_, appDir := pkgTree(t, map[string]string{"catalogs/items.yaml": pkgItems})
	all, pkgs, err := ExpandLayers([]string{appDir})
	if err != nil || len(all) != 1 || len(pkgs) != 0 {
		t.Fatalf("paketsiz: %v %v %v", all, pkgs, err)
	}
}
