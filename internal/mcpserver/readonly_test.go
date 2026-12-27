package mcpserver

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// `irmoq mcp -db` bazaga tegmaydi: fayl bayt-bayt özgarmaydi, WAL rejimiga ham ötmaydi, WAL bazasi ham oçiladi.
func TestMCP_QueryLeavesDatabaseUntouched(t *testing.T) {
	reg, err := metadata.LoadDir(demoDir)
	if err != nil {
		t.Fatal(err)
	}
	ddl, err := sqlite.GenerateDDL(reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"DELETE", "WAL"} {
		path := filepath.Join(testutil.TempDir(t), "m #1.db")
		eng, err := sqlite.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := sqlite.ApplyDDL(context.Background(), eng.DB(), ddl.Statements()); err != nil {
			t.Fatal(err)
		}
		eng.DB().SetMaxOpenConns(1)
		var got string
		if err := eng.DB().QueryRow("PRAGMA journal_mode = " + mode).Scan(&got); err != nil || !strings.EqualFold(got, mode) {
			t.Fatalf("%s: %q %v", mode, got, err)
		}
		_ = eng.Close()
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		res := session(t, Options{SchemaDirs: []string{demoDir}, DBPath: path},
			call(1, "query", `{"query":"SELECT COUNT(*) AS n FROM Catalog.Units AS u"}`))
		if txt, isErr := text(t, res["1"]); isErr || !strings.Contains(txt, `"row_count":1`) {
			t.Fatalf("%s: %q", mode, txt)
		}
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, after) {
			t.Errorf("%s: baza fayli özgardi", mode)
		}
	}
}

// Öqiş ulanişi: yoziş rad etiladi, yöq fayl yaratilmaydi, işlab turgan dastur bilan birga işlaydi.
func TestSQLiteOpenReadOnly(t *testing.T) {
	dir := testutil.TempDir(t)
	missing := filepath.Join(dir, "yoq.db")
	if eng, err := sqlite.OpenReadOnly(missing); err == nil {
		_ = eng.Close()
		t.Error("yöq baza oçilmasligi kerak")
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("yöq fayl yaratildi")
	}
	path := filepath.Join(dir, "m.db")
	live, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	exec := func(db *sql.DB, q string) error { _, err := db.Exec(q); return err }
	if err := exec(live.DB(), "CREATE TABLE t(a)"); err != nil {
		t.Fatal(err)
	}
	ro, err := sqlite.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if err := exec(ro.DB(), "INSERT INTO t VALUES (1)"); err == nil {
		t.Error("yoziş rad etilişi kerak")
	}
	if err := exec(live.DB(), "INSERT INTO t VALUES (2)"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := ro.DB().QueryRow("SELECT count(*) FROM t").Scan(&n); err != nil || n != 1 {
		t.Errorf("işlab turgan baza: %d %v", n, err)
	}
}
