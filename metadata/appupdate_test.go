package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// app.yaml `update:` (B74 / B50e): mahsulot nomi, kanal manzili va ochiq kalitlar tekshiriladi.
func TestLoad_AppUpdate(t *testing.T) {
	load := func(app string) (*SchemaRegistry, error) {
		return LoadFS(fstest.MapFS{"app.yaml": &fstest.MapFile{Data: []byte(app)}}, ".")
	}
	reg, err := load("kind: app\n")
	if err != nil || reg.UpdateProduct() != "" {
		t.Fatalf("update yo'q: %v %q", err, reg.UpdateProduct())
	}
	const key = "gesyDFAJ4bnuq6DGtYutlMSrlvhWDwM7XKOmVJvEj1Q="
	reg, err = load("kind: app\nupdate:\n  product: savdo\n  url: https://example.uz/savdo/latest.update.json\n  public_keys: [\"" + key + "\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	if reg.UpdateProduct() != "savdo" || reg.App.Update.URL == "" || len(reg.App.Update.PublicKeys) != 1 {
		t.Fatalf("update: %+v", reg.App.Update)
	}
	for _, c := range []struct{ yaml, want string }{
		{"update:\n  product: Savdo\n", "update.product"},
		{"update:\n  url: https://x.uz/a.json\n", "update.product"},
		{"update:\n  product: savdo\n  url: ftp://x.uz/a.json\n", "update.url"},
		{"update:\n  product: savdo\n  public_keys: [\"abc\"]\n", "update.public_keys"},
	} {
		if _, err := load("kind: app\n" + c.yaml); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v", c.yaml, err)
		}
	}
}
