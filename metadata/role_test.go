package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

func roleSchema(t *testing.T, role string) (*SchemaRegistry, error) {
	t.Helper()
	return LoadFS(fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 50\n")},
		"roles/r.yaml":        &fstest.MapFile{Data: []byte(role)},
	}, ".")
}

func TestRole_OK_AndCan(t *testing.T) {
	reg, err := roleSchema(t, "kind: role\nname: Clerk\ndescription: x\npermissions:\n  catalogs:\n    Items: [read, write]\n  reports:\n    \"*\": [run]\n  system: [query]\n")
	if err != nil {
		t.Fatalf("yuklanmadi: %v", err)
	}
	r := reg.Roles["Clerk"]
	if r == nil {
		t.Fatal("rol yo'q")
	}
	if !r.Can(PermCatalogs, "items", ActionWrite) { // katta-kichik harfga sezgir emas
		t.Error("Items yozish ruxsati kutilgan")
	}
	if r.Can(PermCatalogs, "Items", ActionPost) || r.Can(PermDocuments, "Sale", ActionRead) {
		t.Error("ruxsat berilmagan amal/guruhga ruxsat bo'lmasligi kerak")
	}
	if !r.Can(PermReports, "Anything", ActionRun) { // "*"
		t.Error("\"*\" barcha hisobotlarga ruxsat berishi kerak")
	}
	if !r.CanSystem(SystemQuery) {
		t.Error("system: query kutilgan")
	}
}

func TestRole_Errors(t *testing.T) {
	cases := map[string]struct{ yaml, want string }{
		"admin nomi":      {"kind: role\nname: admin\n", "ichki rol nomi"},
		"noma'lum amal":   {"kind: role\nname: R\npermissions:\n  catalogs:\n    Items: [delete]\n", "amali noma'lum"},
		"post katalogda":  {"kind: role\nname: R\npermissions:\n  catalogs:\n    Items: [post]\n", "amali noma'lum"},
		"obyekt yo'q":     {"kind: role\nname: R\npermissions:\n  catalogs:\n    Nope: [read]\n", "obyekti yo'q"},
		"system noma'lum": {"kind: role\nname: R\npermissions:\n  system: [root]\n", "noma'lum"},
	}
	for name, c := range cases {
		_, err := roleSchema(t, c.yaml)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q kutilgan, olingan: %v", name, c.want, err)
		}
	}
}

func TestRole_RowAccess(t *testing.T) {
	load := func(role string) error {
		_, err := LoadFS(fstest.MapFS{
			"catalogs/c.yaml":  &fstest.MapFile{Data: []byte("kind: catalog\nname: C\nattributes:\n  - name: owner\n    type: string\n    length: 20\n  - name: qty\n    type: int\n")},
			"documents/d.yaml": &fstest.MapFile{Data: []byte("kind: document\nname: D\nheader:\n  - name: owner\n    type: string\n    length: 20\n")},
			"roles/r.yaml":     &fstest.MapFile{Data: []byte(role)},
		}, ".")
		return err
	}
	base := "kind: role\nname: R\npermissions:\n  documents:\n    D: [read]\n  catalogs:\n    C: [read]\n"
	if err := load(base + "row_access:\n  documents:\n    D:\n      - {field: owner, user_attr: wh}\n  catalogs:\n    C:\n      - {field: owner, value: x}\n"); err != nil {
		t.Fatalf("to'g'ri sxema: %v", err)
	}
	bad := map[string]string{
		"maydon yo'q":      "row_access:\n  documents:\n    D:\n      - {field: nope, value: x}\n",
		"son maydoni":      "row_access:\n  catalogs:\n    C:\n      - {field: qty, value: \"1\"}\n",
		"ikkalasi ham":     "row_access:\n  documents:\n    D:\n      - {field: owner, value: x, user_attr: wh}\n",
		"hech biri":        "row_access:\n  documents:\n    D:\n      - {field: owner}\n",
		"obyekt yo'q":      "row_access:\n  documents:\n    Nope:\n      - {field: owner, value: x}\n",
		"ruxsatsiz obyekt": "row_access:\n  documents:\n    D:\n      - {field: owner, value: x}\n",
	}
	for name, ra := range bad {
		role := base
		if name == "ruxsatsiz obyekt" {
			role = "kind: role\nname: R\npermissions:\n  catalogs:\n    C: [read]\n"
		}
		if err := load(role + ra); err == nil {
			t.Errorf("%s: xato kutilgandi", name)
		}
	}
}

func TestRole_RowAccess_Registers(t *testing.T) {
	_, err := LoadFS(fstest.MapFS{
		"items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 20\n")},
		"stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nresources:\n  - name: qty\n    type: decimal\n    precision: 18\n    scale: 3\nlock_order: [item]\n")},
		"r.yaml":     &fstest.MapFile{Data: []byte("kind: role\nname: R\npermissions:\n  registers:\n    Stock: [read]\nrow_access:\n  registers:\n    Stock:\n      - {field: item, user_attr: it}\n")},
	}, ".")
	if err != nil {
		t.Fatalf("o'lchov bo'yicha qoida: %v", err)
	}
	_, err = LoadFS(fstest.MapFS{
		"items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n    length: 20\n")},
		"stock.yaml": &fstest.MapFile{Data: []byte("kind: register\nname: Stock\ntype: balance\ndimensions:\n  - name: item\n    type: ref\n    ref: Catalog.Items\nresources:\n  - name: qty\n    type: decimal\n    precision: 18\n    scale: 3\nlock_order: [item]\n")},
		"r.yaml":     &fstest.MapFile{Data: []byte("kind: role\nname: R\npermissions:\n  registers:\n    Stock: [read]\nrow_access:\n  registers:\n    Stock:\n      - {field: qty, value: \"1\"}\n")},
	}, ".")
	if err == nil {
		t.Error("resurs bo'yicha qoida rad etilishi kerak (faqat o'lchovlar)")
	}
}

func TestRole_HiddenFields(t *testing.T) {
	load := func(role string) error {
		_, err := LoadFS(fstest.MapFS{
			"c.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: C\nattributes:\n  - name: a\n    type: string\n    length: 20\n")},
			"r.yaml": &fstest.MapFile{Data: []byte("kind: role\nname: R\npermissions:\n  catalogs:\n    C: [read]\n" + role)},
		}, ".")
		return err
	}
	if err := load("hidden_fields:\n  catalogs:\n    C: [a]\n"); err != nil {
		t.Fatalf("to'g'ri: %v", err)
	}
	for name, hf := range map[string]string{
		"maydon yo'q":    "hidden_fields:\n  catalogs:\n    C: [zzz]\n",
		"obyekt yo'q":    "hidden_fields:\n  catalogs:\n    X: [a]\n",
		"noma'lum guruh": "hidden_fields:\n  registers:\n    C: [a]\n",
		"bo'sh ro'yxat":  "hidden_fields:\n  catalogs:\n    C: []\n",
	} {
		if err := load(hf); err == nil {
			t.Errorf("%s: xato kutilgandi", name)
		}
	}
}
