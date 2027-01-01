package sqlite

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
)

func backupFixture(t *testing.T) (dir, dbPath string, e *Engine, id string) {
	t.Helper()
	dir = testutil.TempDir(t)
	dbPath = filepath.Join(dir, "work.db")
	e, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := GenerateDDL(mustLoadDDLTestdata(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := ApplyDDL(ctx, e.DB(), ddl.Statements()); err != nil {
		t.Fatal(err)
	}
	id = newUUID()
	seedCatalogRow(t, ctx, e, "Items", id, map[string]any{"code": "A1", "title": "Olma"})
	return dir, dbPath, e, id
}

func TestBackupRestore_RoundTrip(t *testing.T) {
	dir, dbPath, e, id := backupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

	// Baza ochiq (WAL faol) holatda nusxa olinadi; papka berilsa nom vaqtdan hosil bo'ladi.
	out, err := Backup(ctx, dbPath, filepath.Join(dir, "zaxira")+string(filepath.Separator), now)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if filepath.Base(out) != "work-20261001-120000.db" {
		t.Errorf("nom: %s", out)
	}
	if _, err := Backup(ctx, dbPath, out, now); err == nil {
		t.Error("mavjud faylni ustidan yozmasligi kerak edi")
	}

	// Nusxadan keyin bazaga o'zgarish kiritamiz — tiklash uni qaytarishi kerak.
	seedCatalogRow(t, ctx, e, "Items", newUUID(), map[string]any{"code": "A2", "title": "Nok"})
	_ = e.Close()

	moved, err := Restore(ctx, out, dbPath, now)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if _, err := os.Stat(moved); err != nil {
		t.Errorf("eski baza chetga surilmagan: %v", err)
	}
	e2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer e2.Close()
	recs, err := e2.Find(ctx, storage.Query{Table: CatalogTable("Items")})
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].ID != id {
		t.Fatalf("tiklangan bazada 1 ta yozuv (%s) kutilgan: %d", id, len(recs))
	}
}

// Belgi yozilmasa (bu yerda bekor bölgan ctx) joriy bazaga tegilmaydi va yarim tayyor nusxa qolmaydi; yozilsa nusxa belgi bilan tiklanadi.
func TestRestoreMarked(t *testing.T) {
	dir, dbPath, e, _ := backupFixture(t)
	ctx := context.Background()
	out, err := Backup(ctx, dbPath, filepath.Join(dir, "nusxa.db"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_ = e.Close()
	before, _ := os.ReadFile(dbPath)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := markRestored(canceled, out, time.Now()); err == nil {
		t.Error("bekor bölgan belgi xatosiz")
	}
	if _, err := RestoreMarked(canceled, out, dbPath, time.Now()); err == nil {
		t.Error("bekor bölgan tiklaş ötdi")
	}
	if after, _ := os.ReadFile(dbPath); !bytes.Equal(before, after) {
		t.Error("yiqilgan tiklaş joriy bazaga tegdi")
	}
	// Nusxa nomi vaqtinça faylnikiga öxşaydi: tiklaş uni öçirib yubormaydi.
	named := dbPath + ".restoring"
	if err := os.Rename(out, named); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreMarked(ctx, named, dbPath, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(named); err != nil {
		t.Errorf("tanlangan nusxa öçib ketdi: %v", err)
	}
	if left, _ := filepath.Glob(dbPath + ".restoring-[0-9]*"); len(left) != 0 {
		t.Errorf("vaqtinça papka qoldi: %v", left)
	}
	e2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = e2.Close() }()
	if v, _, err := e2.Setting(ctx, storage.SettingRestored); v == "" || err != nil {
		t.Errorf("belgi: %q %v", v, err)
	}
}

func TestRestore_RejectsForeignFile(t *testing.T) {
	dir, dbPath, _, _ := backupFixture(t)
	foreign := filepath.Join(dir, "foreign.db")
	f, err := Open(foreign)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DB().Exec("CREATE TABLE x (a int)"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if _, err := Restore(context.Background(), foreign, dbPath, time.Now()); err == nil {
		t.Error("begona SQLite fayli rad etilishi kerak edi")
	}
	txt := filepath.Join(dir, "notdb.db")
	_ = os.WriteFile(txt, []byte("bu baza emas, oddiy matn fayli — SQLite sarlavhasi yo'q"), 0o644)
	if _, err := Restore(context.Background(), txt, dbPath, time.Now()); err == nil {
		t.Error("SQLite bo'lmagan fayl rad etilishi kerak edi")
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Error("rad etilgan tiklashda joriy baza tegilmasligi kerak")
	}
}

func TestRotate_KeepsNewest(t *testing.T) {
	dir := testutil.TempDir(t)
	for _, n := range []string{"work-20261001-100000.db", "work-20261002-100000.db", "work-20261003-100000.db", "other-20250101-000000.db"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644)
	}
	removed, err := Rotate(dir, "work", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || filepath.Base(removed[0]) != "work-20261001-100000.db" {
		t.Errorf("removed=%v", removed)
	}
	if _, err := os.Stat(filepath.Join(dir, "other-20250101-000000.db")); err != nil {
		t.Error("boshqa bazaning nusxasiga tegilmasligi kerak")
	}
}

// Nomi umumiy boşlanadigan bazalar (savdo va savdo-filial) bitta papkada: rotatsiya faqat öz bazasining
// nusxalarini sanaydi va öçiradi. Avval `savdo` uçun keep=2 da uning öz nusxalari ham yöqolardi.
func TestRotate_IgnoresOtherBasesWithSamePrefix(t *testing.T) {
	dir := filepath.Join(testutil.TempDir(t), "zaxira [1]") // Glob belgilari bor papka ham
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	all := []string{
		"savdo-20261219-100000.db", "savdo-20261220-100000.db", "savdo-20261221-100000.db",
		"savdo-filial-20261220-100000.db", "savdo-filial-20261221-100000.db", "savdo-qolda.db",
	}
	for _, n := range all {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := Rotate(dir, "savdo", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || filepath.Base(removed[0]) != all[0] {
		t.Errorf("faqat %s öçişi kerak edi: %v", all[0], removed)
	}
	for _, n := range all[1:] {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("%s öçmasligi kerak edi", n)
		}
	}
}
