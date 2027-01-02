package autobackup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// fakeRunner - har çaqiruvda keyingi kunning nusxasini (foydalanuvçilar fayli bilan) yaratadi.
func fakeRunner(t *testing.T, keep int) *Runner {
	t.Helper()
	day, n := time.Date(2027, 1, 1, 3, 0, 0, 0, time.Local), 0
	return &Runner{Dir: testutil.TempDir(t), Prefix: "app-", Ext: ".db", Every: 24 * time.Hour, KeepLast: keep,
		Do: func(_ context.Context, d string, _ time.Time) (string, error) {
			at := day.AddDate(0, 0, n)
			n++
			p := filepath.Join(d, "app-"+at.Format(sqlite.BackupStamp)+".db")
			for _, f := range []string{p, AuthFile(p)} {
				if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
					return "", err
				}
			}
			return p, os.Chtimes(p, at, at)
		}}
}

// Tekşiruvdan ötmagan nusxa eskilarini siqib çiqarmaydi (O144): avval rotatsiya, keyin tekşiruv bölganda keep_last kunda butun
// nusxa qolmasdi.
func TestRunner_BadCopyKeepsGoodOnes(t *testing.T) {
	r := fakeRunner(t, 3)
	broken, good := false, map[string]bool{}
	r.Verify = func(_ context.Context, p string) (string, error) {
		if broken {
			return "", errors.New("buzuq")
		}
		good[filepath.Base(p)] = true
		return "ok", nil
	}
	left := func() (all, ok int) {
		files, err := r.Files()
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if good[f.Name] {
				ok++
			}
		}
		return len(files), ok
	}
	for i := 0; i < 8; i++ {
		broken = i >= 4
		if _, err := r.Now(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := left(); ok != 3 {
		t.Errorf("tekşirilgan nusxalar: %d, kutilgan 3", ok)
	}
	broken = false // tuzaldi: yana eng yangi 3 tasi qoladi
	if _, err := r.Now(context.Background()); err != nil {
		t.Fatal(err)
	}
	if all, ok := left(); all != 3 || ok != 3 {
		t.Errorf("tuzalgandan keyin: %d nusxa, %d tekşirilgan", all, ok)
	}
	// Öçirilgan nusxaning foydalanuvçilar fayli ham öçadi, qolganlarniki qoladi.
	if got, _ := filepath.Glob(filepath.Join(r.Dir, "*"+AuthFile(""))); len(got) != 3 {
		t.Errorf("foydalanuvçilar fayllari: %v", got)
	}
}

// Kompyuter soati orqaga surilsa hozirgina tekşirilgan nusxa "eng eski" bölib qoladi - u baribir öçmaydi.
func TestRunner_ClockBackKeepsNewCopy(t *testing.T) {
	r := fakeRunner(t, 1)
	future := filepath.Join(r.Dir, "app-20300101-000000.db")
	at := time.Date(2030, 1, 1, 0, 0, 0, 0, time.Local)
	if err := os.WriteFile(future, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(future, at, at); err != nil {
		t.Fatal(err)
	}
	p, err := r.Now(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Errorf("yangi nusxa öçib ketdi: %v", err)
	}
}

// Foydalanuvçilar fayli nusxa bilan birga olinadi: usiz tiklangan baza parolsiz oçilardi (O144).
func TestForSQLite_CarriesUsers(t *testing.T) {
	ctx, dir := context.Background(), testutil.TempDir(t)
	db, auth := filepath.Join(dir, "savdo.db"), filepath.Join(dir, "users.json")
	e, err := sqlite.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	r := ForSQLite(db, &metadata.BackupDef{Every: time.Hour, KeepLast: 2}, func() string { return auth })
	p, err := r.Now(ctx) // foydalanuvçilar hali yöq: nusxa baribir olinadi
	if err != nil {
		t.Fatalf("foydalanuvçisiz: %v", err)
	}
	if _, err := os.Stat(AuthFile(p)); err == nil {
		t.Error("yöq fayl nusxalandi")
	}
	if err := os.WriteFile(auth, []byte(`{"users":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond) // nusxa nomida soniya bor
	if p, err = r.Now(ctx); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(AuthFile(p)); err != nil || string(data) != `{"users":{}}` {
		t.Errorf("nusxadagi foydalanuvçilar: %s %v", data, err)
	}
}

// Diskda joy yetmasa nusxa boşlanmaydi va sababi holatda aytiladi: disk tölsa bazaning özi ham yozolmay qoladi (O144).
func TestRunner_LowSpace(t *testing.T) {
	r := fakeRunner(t, 3)
	r.Need = func() int64 { return 1 << 30 }
	r.free = func(string) (int64, error) { return 1 << 30, nil }
	_, err := r.Now(context.Background())
	if err == nil || !strings.Contains(err.Error(), "joy") {
		t.Fatalf("joy yöq: %v", err)
	}
	st, err := r.Status()
	if err != nil || len(st.Files) != 0 || st.LastError == "" || st.Free != 1<<30 || st.Need != 3<<30 || !st.LowSpace {
		t.Errorf("holat: %+v %v", st, err)
	}
	r.free = func(string) (int64, error) { return 5 << 30, nil }
	if _, err := r.Now(context.Background()); err != nil {
		t.Errorf("joy yetarli: %v", err)
	}
	if st, _ = r.Status(); st.LowSpace || st.LastError != "" {
		t.Errorf("holat: %+v", st)
	}
	r.free = func(string) (int64, error) { return 0, errors.New("bilib bölmadi") }
	if _, err := r.Now(context.Background()); err != nil {
		t.Errorf("joyni bilib bölmaslik nusxaga tösiq emas: %v", err)
	}
}

// Yaroqsiz nusxa belgisi diskda: dastur qayta yoqilgaç ham u tekşirilgan nusxani siqib çiqarmaydi (O144).
func TestRunner_BadCopyAfterRestart(t *testing.T) {
	for _, reason := range []string{"tekşiruv", "foydalanuvçilar fayli"} {
		r := fakeRunner(t, 2)
		auth := filepath.Join(r.Dir, "users.json")
		if err := os.WriteFile(auth, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		broken, good := false, map[string]bool{}
		restart := func() {
			r = &Runner{Dir: r.Dir, Prefix: r.Prefix, Ext: r.Ext, KeepLast: 2, Do: r.Do}
			r.Auth = func() string {
				if broken && reason != "tekşiruv" {
					return r.Dir // papka: nusxalab bölmaydi
				}
				return auth
			}
			r.Verify = func(_ context.Context, p string) (string, error) {
				if broken {
					return "", errors.New("buzuq")
				}
				good[filepath.Base(p)] = true
				return "ok", nil
			}
		}
		for i := range 5 { // 2 tasi butun, 2 tasi yaroqsiz, oxirgisi yana butun - har safar dastur qayta yoqiladi
			broken = i == 2 || i == 3
			restart()
			if _, err := r.Now(context.Background()); (err != nil) != (broken && reason != "tekşiruv") {
				t.Fatalf("%s %d: %v", reason, i, err)
			}
		}
		files, err := r.Files()
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if !good[f.Name] {
				t.Errorf("%s: yaroqsiz %s qoldi, butuni öçdi", reason, f.Name)
			}
		}
		if len(files) != 2 {
			t.Errorf("%s: %d nusxa, kutilgan 2", reason, len(files))
		}
		if got, _ := filepath.Glob(filepath.Join(r.Dir, "app-*.bad")); len(got) != 0 {
			t.Errorf("%s: öçgan nusxaning belgisi qoldi: %v", reason, got)
		}
	}
}

// Tugagani haqida çaqiruv: holat yangilangandan keyin, xatoda ham (O144).
func TestRunner_Done(t *testing.T) {
	r, fail, got := fakeRunner(t, 2), true, [][]string{}
	do := r.Do
	r.Do = func(ctx context.Context, d string, at time.Time) (string, error) {
		if fail {
			return "", errors.New("disk uzildi")
		}
		return do(ctx, d, at)
	}
	r.Done = func() { got = append(got, r.Problems()) }
	_, _ = r.Now(context.Background())
	fail = false
	_, _ = r.Now(context.Background())
	if len(got) != 2 || len(got[0]) != 1 || !strings.Contains(got[0][0], "disk uzildi") || len(got[1]) != 0 {
		t.Errorf("tugaş çaqiruvlari: %q", got)
	}
}

func TestRotate_KeepsNewest(t *testing.T) {
	dir := testutil.TempDir(t)
	for _, n := range []string{"work-20261001-100000.db", "work-20261002-100000.db", "work-20261003-100000.db", "other-20250101-000000.db"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644)
	}
	removed, err := (&Runner{Dir: dir, Prefix: "work-", Ext: ".db", KeepLast: 2}).rotate("")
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
	removed, err := (&Runner{Dir: dir, Prefix: "savdo-", Ext: ".db", KeepLast: 2}).rotate("")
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
