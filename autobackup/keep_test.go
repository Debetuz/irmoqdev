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
	if err != nil || len(st.Files) != 0 || st.LastError == "" || st.Free != 1<<30 || st.Need != 2<<30 || !st.LowSpace {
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
