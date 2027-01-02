package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

func TestMessageHint(t *testing.T) {
	hint := func(syn, msg string) string {
		t.Helper()
		dir := testutil.TempDir(t)
		if err := os.MkdirAll(filepath.Join(dir, "catalogs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "catalogs", "items.yaml"), []byte("kind: catalog\nname: Items\nsynonyms: "+syn+
			"\nattributes:\n  - {name: title, type: string, length: 50}\nbefore_write: |\n  if object.title == \"a\" {\n      reject("+msg+")\n  }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		reg, err := metadata.LoadDirs(dir)
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		messageHint(&b, reg, []string{dir})
		return b.String()
	}
	const two = `{ru: "Товары", en: "Items"}`
	if out := hint(two, `"Nom notöğri"`); !strings.Contains(out, "1 ta xabar") || !strings.Contains(out, "catalogs/items.yaml:8") {
		t.Errorf("maslahat: %q", out)
	}
	if out := hint(two, `{ru: "Неверное имя", en: "Wrong name"}`); out != "" {
		t.Errorf("tarjima qilingan xabar: %q", out)
	}
	if out := hint(`{ru: "Товары"}`, `"Неверное имя"`); out != "" {
		t.Errorf("bir tilli konfiguratsiya: %q", out)
	}
}
