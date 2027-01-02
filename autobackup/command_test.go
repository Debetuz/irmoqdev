package autobackup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

func liveDB(t *testing.T) (dir, db, auth string) {
	t.Helper()
	dir = testutil.TempDir(t)
	db = filepath.Join(dir, "savdo.db")
	e, err := sqlite.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.DB().Exec("CREATE TABLE IF NOT EXISTS irmoq_meta (key TEXT PRIMARY KEY, value TEXT)")
	if cerr := e.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
	return dir, db, filepath.Join(dir, "users.json")
}

// -backup -backup-keep: foydalanuvçilar fayli nusxalanmasa nusxa yarim - eskilari (yagona butun nusxa) öçmaydi (O144).
func TestCommand_KeepsOldWhenUsersFail(t *testing.T) {
	ctx := context.Background()
	dir, db, auth := liveDB(t)
	to := filepath.Join(dir, "zaxira")
	if err := os.MkdirAll(to, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auth, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Command(ctx, db, auth, to, 1, ""); err != nil {
		t.Fatal(err)
	}
	first, _ := filepath.Glob(filepath.Join(to, "savdo-*.db"))
	if len(first) != 1 {
		t.Fatalf("nusxalar: %v", first)
	}
	time.Sleep(1100 * time.Millisecond)                      // nusxa nomida soniya bor
	if err := Command(ctx, db, dir, to, 1, ""); err == nil { // papka: nusxalab bölmaydi
		t.Error("yarim nusxa xatosiz ötdi")
	}
	if _, err := os.Stat(first[0]); err != nil {
		t.Errorf("butun nusxa öçib ketdi: %v", err)
	}
	time.Sleep(1100 * time.Millisecond)
	if err := Command(ctx, db, auth, to, 1, ""); err != nil {
		t.Fatal(err)
	}
	left, _ := filepath.Glob(filepath.Join(to, "*"))
	if len(left) != 2 { // eng yangisi va uning foydalanuvçilar fayli
		t.Errorf("keep=1 dan keyin: %v", left)
	}
}

// -restore: nusxadagi foydalanuvçilar fayli öqilmasa baza ham almaşmaydi - aks holda yangi baza eski parollar bilan (yoki ularsiz)
// oçilardi (O144).
func TestCommand_RestoreAllOrNothing(t *testing.T) {
	ctx := context.Background()
	dir, db, _ := liveDB(t)
	if err := os.WriteFile(AuthFile(db), []byte("joriy"), 0o600); err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(dir, "nusxa.db")
	if _, err := sqlite.Backup(ctx, db, copyPath, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(AuthFile(copyPath), 0o755); err != nil { // öqilmaydi
		t.Fatal(err)
	}
	if err := Command(ctx, db, "", "", 0, copyPath); err == nil {
		t.Error("foydalanuvçilar fayli öqilmadi, tiklaş esa ötdi")
	}
	if got, _ := filepath.Glob(filepath.Join(dir, "*before-restore*")); len(got) != 0 {
		t.Errorf("baza almaşib bölgan: %v", got)
	}
	if err := os.Remove(AuthFile(copyPath)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(AuthFile(copyPath), []byte("nusxadagi"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Command(ctx, db, "", "", 0, copyPath); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(AuthFile(db)); err != nil || string(b) != "nusxadagi" {
		t.Errorf("tiklangan foydalanuvçilar: %q %v", b, err)
	}
	old, _ := filepath.Glob(AuthFile(db) + ".before-restore-*")
	if len(old) != 1 {
		t.Fatalf("joriy foydalanuvçilar saqlanmadi: %v", old)
	}
	if b, _ := os.ReadFile(old[0]); string(b) != "joriy" {
		t.Errorf("çetga surilgani: %q", b)
	}
	if got, _ := filepath.Glob(filepath.Join(dir, "*.restoring*")); len(got) != 0 {
		t.Errorf("vaqtinça fayl qoldi: %v", got)
	}
}
