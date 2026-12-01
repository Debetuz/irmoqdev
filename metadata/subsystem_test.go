package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Podsistemalar va kind: app (2026-12-01).
func TestLoad_Subsystems(t *testing.T) {
	base := fstest.MapFS{
		"catalogs/items.yaml": &fstest.MapFile{Data: []byte("kind: catalog\nname: Items\nattributes:\n  - name: title\n    type: string\n")},
		"app.yaml":            &fstest.MapFile{Data: []byte("kind: app\nsynonyms: {ru: \"Тест\"}\n")},
		"subsystems/b.yaml":   &fstest.MapFile{Data: []byte("kind: subsystem\nname: B\nicon: cart\norder: 20\ngroups:\n  - name: g\n    items: [Catalog.Items]\n")},
		"subsystems/a.yaml":   &fstest.MapFile{Data: []byte("kind: subsystem\nname: A\nicon: home\norder: 10\ngroups:\n  - name: g\n    items: [Catalog.Items]\n")},
	}
	reg, err := LoadFS(base, ".")
	if err != nil {
		t.Fatalf("yuklash: %v", err)
	}
	ord := reg.SubsystemsOrdered()
	if len(ord) != 2 || ord[0].Name != "A" || ord[1].Name != "B" || reg.App == nil || reg.App.Synonyms["ru"] != "Тест" {
		t.Errorf("subsystems=%v app=%v", ord, reg.App)
	}
	bad := map[string]string{
		"kind: subsystem\nname: X\ngroups:\n  - name: g\n    items: [Catalog.Yoq]\n":                   "Catalog.Yoq topilmadi",
		"kind: subsystem\nname: X\ngroups:\n  - name: g\n    items: [Items]\n":                         "Tur.Nom",
		"kind: subsystem\nname: X\nicon: zzz\ngroups:\n  - name: g\n    items: [Catalog.Items]\n":      "noma'lum ikonka",
		"kind: subsystem\nname: X\ndashboard: Yoq\ngroups:\n  - name: g\n    items: [Catalog.Items]\n": "Dashboard.Yoq topilmadi",
		"kind: subsystem\nname: X\n": "kamida bitta guruh",
	}
	for yaml, want := range bad {
		fs := fstest.MapFS{"catalogs/items.yaml": base["catalogs/items.yaml"], "subsystems/x.yaml": &fstest.MapFile{Data: []byte(yaml)}}
		if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %q kutilgandi, olingani %v", want, want, err)
		}
	}
}
