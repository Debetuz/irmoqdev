package apicmd

import (
	"os"
	"path/filepath"
	"testing"
)

// Foydalanuvchilar fayli: baza yonidagi <baza>.auth.json ustun; sxema papkasidagi eski auth.json - faqat u bo'lsa.
func TestSqliteAuthPath(t *testing.T) {
	dir := t.TempDir()
	schema := filepath.Join(dir, "schema")
	_ = os.MkdirAll(schema, 0o755)
	db := filepath.Join(dir, "Savdo.db")
	if got := sqliteAuthPath(db, schema); got != db+".auth.json" {
		t.Fatalf("yangi o'rnatish: %q", got)
	}
	_ = os.WriteFile(filepath.Join(schema, "auth.json"), []byte("{}"), 0o600)
	if got := sqliteAuthPath(db, schema); got != "" {
		t.Fatalf("eski sxema auth.json: %q", got)
	}
	_ = os.WriteFile(db+".auth.json", []byte("{}"), 0o600)
	if got := sqliteAuthPath(db, schema); got != db+".auth.json" {
		t.Fatalf("baza yonidagi fayl ustun bo'lishi kerak: %q", got)
	}
}
