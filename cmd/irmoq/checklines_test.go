package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/metadata"
)

// C-F37: `irmoq check` sxema xatosini `fayl:qator:ustun` bilan çiqaradi.
func TestPrintSchemaError_Lines(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "catalogs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "catalogs", "items.yaml"), []byte("kind: catalog\nname: Items\nattributes:\n  - name: order\n    type: string\n    length: 9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := metadata.LoadDirs(dir)
	if err == nil {
		t.Fatal("xato kutilgan")
	}
	var b bytes.Buffer
	printSchemaError(&b, []string{dir}, err)
	if !strings.Contains(b.String(), "XATO (sxema): catalogs/items.yaml:4:5: ") || !strings.Contains(b.String(), "Sxemada 1 ta xato.") {
		t.Fatalf("qator körinmaydi:\n%s", b.String())
	}
}
