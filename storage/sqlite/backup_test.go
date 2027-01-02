package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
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
	for i, left := range [][]string{{"-wal"}, {"-wal", "-shm"}, {"-journal"}, {"", "-wal"}} {
		db := filepath.Join(dir, fmt.Sprintf("crash%d.db", i))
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
	rename = func(from, to string) error {
		if strings.HasSuffix(to, "-wal") {
			return os.ErrPermission
		}
		return os.Rename(from, to)
	}
	defer func() { rename = os.Rename }()
	if _, err := Restore(ctx, out, db, now); err == nil {
		t.Error("eski -wal surilmagan, tiklaş esa ötdi")
	}
	rename = os.Rename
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

// Bir soniyada ikkinçi tiklaş oldingi çetga surilgan bazaning (yoki yolg'iz qolgan -wal ning) ustiga yozmaydi (O129).
func TestRestore_KeepsEarlierAside(t *testing.T) {
	dir, work, e, _ := backupFixture(t)
	ctx, now := context.Background(), time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	out, err := Backup(ctx, work, filepath.Join(dir, "nusxa.db"), now)
	if err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(dir, "asosiy.db")
	crashed(t, work, db)
	_ = e.Close()
	first := db + ".before-restore-20261001-120000"
	if err := os.WriteFile(first+"-wal", []byte("oldingi"), 0o644); err != nil { // oldin faqat -wal surilgan
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for range 3 {
		moved, err := Restore(ctx, out, db, now)
		if err != nil {
			t.Fatal(err)
		}
		if moved == "" || moved == first || seen[moved] {
			t.Errorf("çetga surilgan nom band: %q", moved)
		}
		seen[moved] = true
	}
	if b, err := os.ReadFile(first + "-wal"); err != nil || string(b) != "oldingi" {
		t.Errorf("oldingi -wal özgardi: %q %v", b, err)
	}
	for p := range seen {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("çetga surilgan baza yöq: %v", err)
		}
	}
}

// hotJournal - yarim tranzaksiya paytida uzilgan (DELETE jurnalli) baza nusxasi: sahifalar faylga yozilgan, qaytariladigani -journal da.
func hotJournal(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dst)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	for _, q := range []string{"PRAGMA journal_mode = DELETE", "PRAGMA cache_size = 1", "PRAGMA cache_spill = 1", "BEGIN IMMEDIATE",
		"UPDATE catalog_items SET title = 'yarim'", "CREATE TABLE axlat (x)",
		"WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 3000) INSERT INTO axlat SELECT randomblob(500) FROM n"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	half := map[string][]byte{}
	for _, suffix := range []string{"", "-journal"} {
		if half[suffix], err = os.ReadFile(dst + suffix); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec("ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	for suffix, b := range half {
		if err := os.WriteFile(dst+suffix, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Nusxaning yonida -wal yoki -journal qolgan: tiklaş sinovi va tiklaşning özi bir xil holatni köradi, yarim tranzaksiya qaytariladi (O129).
func TestRestore_PendingJournal(t *testing.T) {
	dir, work, e, _ := backupFixture(t)
	ctx := context.Background()
	if _, err := e.DB().Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	hot := filepath.Join(dir, "jurnal.db")
	hotJournal(t, work, hot)
	seedCatalogRow(t, ctx, e, "Items", newUUID(), map[string]any{"code": "oxirgi", "title": "faqat wal da"})
	wal := filepath.Join(dir, "wal.db")
	crashed(t, work, wal)
	_ = e.Close()
	for src, want := range map[string]int{hot: 1, wal: 2} {
		if rep, err := VerifyRestore(ctx, src, nil); err != nil {
			t.Errorf("%s: sinov: %+v %v", filepath.Base(src), rep, err)
		}
		db := filepath.Join(dir, "yangi-"+filepath.Base(src))
		if _, err := Restore(ctx, src, db, time.Now()); err != nil {
			t.Errorf("%s: tiklaş: %v", filepath.Base(src), err)
			continue
		}
		if n := itemCount(t, db); n != want {
			t.Errorf("%s: %d yozuv, kutilgan %d", filepath.Base(src), n, want)
		}
	}

	// Jurnali yöqolgan yarim nusxa (sahifasi buzuq) sinovdan ötmaydi.
	f, err := os.OpenFile(hot, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt(bytes.Repeat([]byte{0x5a}, 4096), 4096*2)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(hot + "-journal"); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyRestore(ctx, hot, nil); err == nil {
		t.Error("jurnalsiz yarim nusxa sinovdan ötdi")
	}
}
