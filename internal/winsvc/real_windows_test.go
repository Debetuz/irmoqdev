package winsvc

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/secfile"
	"github.com/Debetuz/irmoqdev/internal/vault"
)

// TestMain - TestRealService örnatgan xizmat şu test dasturining özi: u öz papkasiga va qöşni papkaga yozib köradi.
func TestMain(m *testing.M) {
	if code, ok := ServiceMain(os.Args[1:], func(ctx context.Context, args []string) int {
		who, _ := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "whoami.exe")).Output()
		db, dsn := args[1], "-"
		if strings.HasPrefix(db, "@") { // PostgreSQL: ulaniş satri faylini xizmat özi öqiydi
			dsn, _ = secfile.Arg(db)
			db = filepath.Join(filepath.Dir(db[1:]), "x.db")
		}
		inside := secfile.WriteFile(db+".auth.json", []byte("yangi"))
		outside := os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(db)), "begona.txt"), nil, 0o644)
		_ = os.WriteFile(db, fmt.Appendf(nil, "%s|%v|%v|%s|%s", bytes.TrimSpace(who), inside, outside != nil, dsn, serviceSecret(filepath.Dir(db))), 0o644)
		<-ctx.Done()
		return 0
	}); ok {
		os.Exit(code)
	}
	os.Exit(m.Run())
}

// serviceSecret - xizmat içida: foydalanuvçi şifrlagan sirni oçadi va özinikini yozadi (O208).
func serviceSecret(dir string) string {
	v, err := vault.Open("")
	if err != nil {
		return err.Error()
	}
	if err := os.WriteFile(filepath.Join(dir, "xizmat.sir"), []byte(v.Seal("x", "xizmatniki")), 0o644); err != nil {
		return err.Error()
	}
	sealed, err := os.ReadFile(filepath.Join(dir, "foydalanuvchi.sir"))
	if err != nil {
		return "-" // kaliti yöq foydalanuvçi örnatgan
	}
	got, err := v.Unseal("x", string(sealed))
	if err != nil {
		return err.Error()
	}
	return got
}

// Haqiqiy xizmat: öz hisobida işga tuşadi, faqat öz papkasiga yozadi, öçirilgaç ruxsatlar qaytadi. Administrator huquqi kerak,
// şuning uçun faqat CI'da (IRMOQ_SERVICETEST=1).
func TestRealService(t *testing.T) {
	if os.Getenv("IRMOQ_SERVICETEST") != "1" {
		t.Skip("IRMOQ_SERVICETEST=1 va administrator huquqi kerak")
	}
	root := t.TempDir()
	// Oddiy foydalanuvçilar guruhining yoziş huquqi yöq papka: qöşni papkaga yoziş faqat ruxsat yöqligidan yiqiladi.
	if out, err := exec.Command("icacls", root, "/inheritance:r", "/grant:r", "*S-1-5-32-544:(OI)(CI)F", "*S-1-5-18:(OI)(CI)F", "*S-1-5-32-545:(OI)(CI)RX").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	dir := filepath.Join(root, "dastur")
	exe, db := filepath.Join(dir, "svc.exe"), filepath.Join(dir, "x.db")
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string][]byte{exe: self, db + ".auth.json": []byte("eski")} {
		if err := os.WriteFile(path, data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for i, dsn := range []string{"", "host=h password=sirli"} {
		realService(t, fmt.Sprintf("irmoqtest%d-%d", os.Getpid(), i), exe, db, dsn)
	}
}

func realService(t *testing.T, name, exe, db, dsn string) {
	_ = os.Remove(db)
	before := accessOf(t, db+".auth.json")
	t.Setenv(vault.EnvKey, "")
	t.Setenv("AppData", t.TempDir())
	sealed, wantSecret := filepath.Join(filepath.Dir(db), "foydalanuvchi.sir"), "-"
	_ = os.Remove(sealed)
	if dsn == "" { // ikkinçi örnatişda foydalanuvçining kaliti yöq: uni xizmatning özi tuzadi
		v, err := vault.Open("")
		if err != nil {
			t.Fatal(err)
		}
		wantSecret = "foydalanuvçiniki"
		if err := os.WriteFile(sealed, []byte(v.Seal("x", wantSecret)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	in := Installation{Name: name, Display: name, Exe: exe, Args: []string{"-db", db}, DSN: dsn}
	wantDSN := "-"
	if dsn != "" {
		in.Args, wantDSN = []string{"-db", "@" + dsnFile(exe, name)}, dsn
	}
	var err error
	if in.Dirs, err = accessDirs(exe, in.Args); err != nil {
		t.Fatal(err)
	}
	if err := Install(in); err != nil {
		t.Fatal(err)
	}
	installed := true
	defer func() {
		if installed {
			_ = Uninstall(name)
		}
	}()
	if err := Start(name); err != nil {
		t.Fatal(err)
	}
	var got []byte
	for i := 0; i < 100 && len(got) == 0; i++ {
		time.Sleep(100 * time.Millisecond)
		got, _ = os.ReadFile(db)
	}
	if want := strings.ToLower(serviceAccount(name)) + "|<nil>|true|" + wantDSN + "|" + wantSecret; strings.ToLower(string(got)) != want {
		t.Errorf("xizmat: %q, kerak %q", got, want)
	}
	if acl := accessOf(t, db+".auth.json"); !strings.HasPrefix(acl, "P") || strings.Count(acl, "(A;") != 3 {
		t.Errorf("foydalanuvçilar fayli yopiq emas: %s", acl)
	}
	if acl := accessOf(t, keyFile(exe, name)); !strings.HasPrefix(acl, "P") || strings.Count(acl, "(A;") != 3 {
		t.Errorf("sirlar kaliti yopiq emas: %s", acl)
	}
	if err := Uninstall(name); err != nil {
		t.Fatal(err)
	}
	installed = false
	// Xizmatda kiritilgan sir endi foydalanuvçida oçiladi.
	v, err := vault.Open("")
	if err != nil {
		t.Fatal(err)
	}
	own, _ := os.ReadFile(filepath.Join(filepath.Dir(db), "xizmat.sir"))
	if got, err := v.Unseal("x", string(own)); got != "xizmatniki" || err != nil {
		t.Errorf("xizmat siri: %q %v", got, err)
	}
	if _, err := os.Stat(keyFile(exe, name)); !os.IsNotExist(err) {
		t.Errorf("xizmatning sirlar kaliti qoldi: %v", err)
	}
	if dsn == "" {
		if acl := accessOf(t, db+".auth.json"); acl != before {
			t.Errorf("ruxsat qaytmadi:\n%s\n%s", before, acl)
		}
	} else if _, err := os.Stat(dsnFile(exe, name)); !os.IsNotExist(err) {
		t.Errorf("ulaniş satri fayli qoldi: %v", err)
	}
}
