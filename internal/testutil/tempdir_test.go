package testutil

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var dbInTempDir = regexp.MustCompile(`t\.TempDir\(\), "[^"]*\.db"`)

// SQLite fayli t.TempDir() da oçilmaydi (E2, 2026-12-27): TestSQLite_Formulas yuk ostida bir marta "The directory is not
// empty" bilan yiqilgan - baza yopilgan, lekin Windows (antivirus) faylni hali qöyib yubormagan edi.
func TestTempDir_UsedForDatabases(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && d.Name() != ".." && d.Name() != "." {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err == nil && dbInTempDir.Match(src) {
			t.Errorf("%s: SQLite fayli uçun t.TempDir() emas, testutil.TempDir(t) işlating", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
