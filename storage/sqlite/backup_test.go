package sqlite

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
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
	if err := settle(canceled, out, time.Now(), true); err == nil {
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

// crashed - elektr öçgan kompyuterdagi baza: fayllari işlab turgan paytdagi holatda köçirilgan, yozuvlarning köpi hali -wal da.
func crashed(t *testing.T, from, to string) {
	t.Helper()
	for _, suffix := range []string{"", "-wal"} {
		b, err := os.ReadFile(from + suffix)
		if err != nil || len(b) == 0 {
			t.Fatalf("%s: %d bayt, %v", suffix, len(b), err)
		}
		if err := os.WriteFile(to+suffix, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func itemCount(t *testing.T, path string) (n int) {
	t.Helper()
	e, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = e.Close() }()
	if err := e.DB().QueryRow("SELECT count(*) FROM catalog_items").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Buzilgan .db qölda öçirilgan yoki nomi almaştirilgan, -wal esa qolgan (O129): SQLite uni tiklangan nusxa ustiga yozib, yomon maʼlumotni
// qaytarardi, butunlik tekşiruvi ham "ok" derdi. Eski fayllar öçirilmaydi, çetga suriladi.
func TestRestore_StaleWAL(t *testing.T) {
	dir, work, e, _ := backupFixture(t)
	ctx, now := context.Background(), time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	out, err := Backup(ctx, work, filepath.Join(dir, "nusxa.db"), now)
	if err != nil {
		t.Fatal(err)
	}
	good := itemCount(t, out)
	for range 5 {
		seedCatalogRow(t, ctx, e, "Items", newUUID(), map[string]any{"code": newUUID(), "title": "yomon"})
	}
	for _, left := range [][]string{{"-wal"}, {"-wal", "-shm"}, {"-journal"}, {"", "-wal"}} {
		db := filepath.Join(dir, "crash"+strings.Join(left, "")+".db")
		crashed(t, work, db)
		if left[0] != "" {
			if err := os.Remove(db); err != nil {
				t.Fatal(err)
			}
		}
		for _, suffix := range left {
			if suffix == "-shm" || suffix == "-journal" {
				if err := os.WriteFile(db+suffix, []byte("eski"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		moved, err := Restore(ctx, out, db, now)
		if err != nil {
			t.Fatalf("%v: %v", left, err)
		}
		if (moved != "") != (left[0] == "") {
			t.Errorf("%v: çetga surilgan baza %q", left, moved)
		}
		for _, suffix := range left {
			if _, err := os.Stat(db + ".before-restore-20261001-120000" + suffix); err != nil {
				t.Errorf("%v: eski %q saqlanmagan: %v", left, suffix, err)
			}
			if _, err := os.Stat(db + suffix); suffix != "" && err == nil {
				t.Errorf("%v: eski %q tiklangan baza yonida qoldi", left, suffix)
			}
		}
		if n := itemCount(t, db); n != good {
			t.Errorf("%v: tiklangan bazada %d yozuv, nusxada %d", left, n, good)
		}
	}

	// -wal ni surib bölmasa tiklaş ötmaydi va joriy baza joyiga qaytadi.
	db := filepath.Join(dir, "band.db")
	crashed(t, work, db)
	before, _ := os.ReadFile(db)
	busy := filepath.Join(db+".before-restore-20261001-120000-wal", "x")
	if err := os.MkdirAll(busy, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(ctx, out, db, now); err == nil {
		t.Error("eski -wal surilmagan, tiklaş esa ötdi")
	}
	if after, err := os.ReadFile(db); err != nil || !bytes.Equal(before, after) {
		t.Errorf("joriy baza joyiga qaytmadi: %v", err)
	}
	_ = e.Close()
}

// Nusxaning öz yonida -wal bor (masalan ".before-restore-..." dan qaytiş): undagi yozuvlar ham tiklanadi.
func TestRestore_BackupWithWAL(t *testing.T) {
	dir, work, e, _ := backupFixture(t)
	for range 3 {
		seedCatalogRow(t, context.Background(), e, "Items", newUUID(), map[string]any{"code": newUUID(), "title": "oxirgi"})
	}
	old := filepath.Join(dir, "eski.db")
	crashed(t, work, old)
	want := 4 // backupFixture dagi bitta va uçtasi
	_ = e.Close()
	db := filepath.Join(dir, "yangi.db")
	if _, err := Restore(context.Background(), old, db, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := itemCount(t, db); n != want {
		t.Errorf("tiklangan bazada %d yozuv, kutilgan %d", n, want)
	}
	if n := itemCount(t, old); n != want {
		t.Errorf("nusxaning özi özgardi: %d yozuv", n)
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
