package autobackup

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
)

func TestRunner_NowRotateStart(t *testing.T) {
	dir := testutil.TempDir(t)
	n := 0
	r := &Runner{Dir: dir, Prefix: "app-", Ext: ".db", Every: 50 * time.Millisecond, KeepLast: 2,
		Do: func(ctx context.Context, d string, now time.Time) (string, error) {
			n++
			p := filepath.Join(d, "app-"+now.Add(time.Duration(n)*time.Second).Format("20060102-150405")+".db")
			if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
				return "", err
			}
			// mtime farqli bo'lsin
			_ = os.Chtimes(p, now.Add(time.Duration(n)*time.Second), now.Add(time.Duration(n)*time.Second))
			return p, nil
		}}
	for i := 0; i < 3; i++ {
		if _, err := r.Now(context.Background()); err != nil {
			t.Fatalf("Now: %v", err)
		}
	}
	st, err := r.Status()
	if err != nil || len(st.Files) != 2 || st.LastError != "" || st.LastFile == "" {
		t.Fatalf("holat: %+v %v", st, err)
	}
	// Begona fayllarga tegilmaydi.
	_ = os.WriteFile(filepath.Join(dir, "other.txt"), []byte("y"), 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.Start(ctx, 10*time.Millisecond) // eng yangi fayl kelajakda (mtime +3s) — kutadi
	time.Sleep(100 * time.Millisecond)
	if n != 3 {
		t.Errorf("muddati kelmagan zaxira bajarildi: %d", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "other.txt")); err != nil {
		t.Errorf("begona fayl o'chdi")
	}
}

// Umumiy papkada nomi öxşaş baza nusxalari röyxatga tuşmaydi, yuklab olinmaydi va öçirilmaydi.
func TestRunner_IgnoresOtherBases(t *testing.T) {
	dir := testutil.TempDir(t)
	r := ForSQLite(filepath.Join(testutil.TempDir(t), "savdo.db"), &metadata.BackupDef{Directory: dir, KeepLast: 1}, nil)
	base := time.Now().Add(-time.Hour)
	put := func(name string, age time.Duration) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, base.Add(-age), base.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	put("savdo-20261219-100000.db", 3*time.Minute)
	put("savdo-20261220-100000.db", 2*time.Minute)
	put("savdo-filial-20261220-100000.db", time.Minute)
	put("savdo-filial-20261221-100000.db", 0)
	if _, err := r.rotate(""); err != nil {
		t.Fatal(err)
	}
	files, err := r.Files()
	if err != nil || len(files) != 1 || files[0].Name != "savdo-20261220-100000.db" {
		t.Errorf("savdo nusxalari: %+v %v", files, err)
	}
	for _, n := range []string{"savdo-filial-20261220-100000.db", "savdo-filial-20261221-100000.db"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("boşqa baza nusxasi öçdi: %s", n)
		}
		if _, err := r.FilePath(n); err == nil {
			t.Errorf("boşqa baza nusxasi berilmasligi kerak: %s", n)
		}
	}
}

// PostgreSQL: har baza nusxasi öz nomi bilan.
func TestForPostgres_PrefixPerDatabase(t *testing.T) {
	for dsn, want := range map[string]string{
		"postgres://u:p@h:5432/savdo?sslmode=disable":           "irmoq-pg-savdo-",
		"postgresql://u@h/savdo-filial":                         "irmoq-pg-savdo-filial-",
		"host=h user=u password=p dbname=savdo sslmode=disable": "irmoq-pg-savdo-",
		"host=h dbname = 'mening baza' user=u":                  "irmoq-pg-mening+baza-",
		"postgres://u@h/?dbname=ombor":                          "irmoq-pg-ombor-",
		"postgres://ali@h/":                                     "irmoq-pg-ali-",
	} {
		if got := ForPostgres(dsn, &metadata.BackupDef{}, nil).Prefix; got != want {
			t.Errorf("%s: %q, kutilgan %q", dsn, got, want)
		}
	}
}

// O162: pg_dump buyruq satrida parol yöq - u muhit özgaruvçisida ketadi.
func TestPGDump_PasswordNotInArgs(t *testing.T) {
	for dsn, want := range map[string]struct{ rest, password string }{
		"host=h user=u password=sirli dbname=d":              {"host=h user=u  dbname=d", "sirli"},
		`host=h password='ikki so\'z' dbname=d`:              {"host=h  dbname=d", "ikki so'z"},
		`application_name='a password=b' password = a\ b`:    {"application_name='a password=b'", "a b"},
		"host=h dbname=d":                                    {"host=h dbname=d", ""},
		"postgres://u:p%40r%20x%27@h:5433/d?sslmode=disable": {"", "p@r x'"},
	} {
		cmd := pgDump(context.Background(), "pg_dump", "f", dsn)
		args := strings.Join(cmd.Args, "\n")
		if want.password != "" && (strings.Contains(args, want.password) || !slices.Contains(cmd.Env, "PGPASSWORD="+want.password)) {
			t.Errorf("%s: parol: %s", dsn, args)
		}
		if got := cmd.Args[len(cmd.Args)-1]; want.rest != "" && got != want.rest {
			t.Errorf("%s: %q, kerak %q", dsn, got, want.rest)
		}
	}
	rest, _ := splitPassword("postgres://u:p@h:5433/d?sslmode=disable")
	for _, part := range []string{"user=", "host=", "port=", "5433", "dbname=", "sslmode="} {
		if !strings.Contains(rest, part) {
			t.Errorf("manzil buzildi: %q", rest)
		}
	}
}
