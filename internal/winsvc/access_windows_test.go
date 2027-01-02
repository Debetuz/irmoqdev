package winsvc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/Debetuz/irmoqdev/internal/secfile"
	"github.com/Debetuz/irmoqdev/internal/vault"
)

func accessOf(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	_, rights, _ := strings.Cut(sd.String(), "D:") // egasi va guruhisiz
	return strings.TrimPrefix(rights, "AI")
}

// Xizmat hisobi papkadagi hamma faylga yozadi, parol xeşlari fayli esa papka ruxsatlaridan uziladi; öçirilganda hammasi qaytadi.
func TestOpenCloseAccess(t *testing.T) {
	dir := t.TempDir()
	db, auth, old := filepath.Join(dir, "x.db"), filepath.Join(dir, "x.db.auth.json"), filepath.Join(dir, "backups", "x-20270102-030405.db.auth.json")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	all := []string{dir, db, auth, old}
	for _, f := range all[1:] {
		if err := os.WriteFile(f, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := map[string]string{}
	for _, p := range all {
		before[p] = accessOf(t, p)
	}
	const svc = "S-1-5-80-1-2-3-4-5"
	sid, err := windows.StringToSid(svc)
	if err != nil {
		t.Fatal(err)
	}
	secrets := secretFiles(filepath.Join(dir, "x.exe"), nil)
	if len(secrets) != 2 {
		t.Fatalf("maxfiy fayllar: %v", secrets)
	}
	if err := openAccess(sid, []string{dir}, secrets); err != nil {
		t.Fatal(err)
	}
	for _, p := range all {
		got := accessOf(t, p)
		if !strings.Contains(got, svc) {
			t.Errorf("%s: xizmatga ruxsat yöq: %s", p, got)
		}
		secret := strings.HasSuffix(p, ".auth.json")
		if closed := strings.HasPrefix(got, "P"); closed != secret {
			t.Errorf("%s: yopiq=%v, kerak %v: %s", p, closed, secret, got)
		}
		if secret && strings.Count(got, "(A;") != 3 {
			t.Errorf("%s: faqat tizim, administratorlar va xizmat bölişi kerak: %s", p, got)
		}
	}
	// Şu faylni ikkinçi xizmat ham işlatsa: birinçisiniki qoladi, öçirilganda faqat öziniki ketadi.
	const svc2 = "S-1-5-80-9-8-7-6-5"
	sid2, err := windows.StringToSid(svc2)
	if err != nil {
		t.Fatal(err)
	}
	one := accessOf(t, auth)
	if err := openAccess(sid2, nil, []string{auth}); err != nil {
		t.Fatal(err)
	}
	if got := accessOf(t, auth); !strings.Contains(got, svc) || !strings.Contains(got, svc2) || !strings.HasPrefix(got, "P") {
		t.Errorf("ikki xizmat: %s", got)
	}
	if err := closeAccess(sid2, nil, []string{auth}); err != nil {
		t.Fatal(err)
	}
	if got := accessOf(t, auth); got != one {
		t.Errorf("birinçi xizmat ruxsati özgardi:\n%s\n%s", one, got)
	}
	if err := closeAccess(sid, []string{dir, filepath.Join(dir, "yoq")}, secrets); err != nil {
		t.Fatal(err)
	}
	for _, p := range all {
		if got := accessOf(t, p); got != before[p] {
			t.Errorf("%s ruxsati qaytmadi:\n%s\n%s", p, before[p], got)
		}
	}
}

// Ulaniş satri fayli yaratilganidayoq yopiq: faqat tizim va administratorlar.
func TestWriteDSN(t *testing.T) {
	path := filepath.Join(t.TempDir(), "S-service.dsn")
	if err := writeDSN(path, "host=h password=p"); err != nil {
		t.Fatal(err)
	}
	if got := accessOf(t, path); !strings.HasPrefix(got, "P") || strings.Count(got, "(A;") != 2 {
		t.Errorf("ruxsat: %s", got)
	}
	if err := secfile.Inherit(path); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "host=h password=p" {
		t.Errorf("%q %v", b, err)
	}
}

// TestServiceKey - örnatişda foydalanuvçining sirlar kaliti xizmat uçun yopiq faylga yoziladi, öçirişda xizmatniki qaytadi (O208).
func TestServiceKey(t *testing.T) {
	t.Setenv(vault.EnvKey, "")
	t.Setenv("AppData", t.TempDir())
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	in := Installation{Name: "S", Exe: filepath.Join(t.TempDir(), "S.exe")}
	file := keyFile(in.Exe, in.Name)
	accounts := []*windows.SID{me.User.Sid} // xizmat hisobi örnida
	giveKey(in, accounts)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("kalit yöq edi, fayl paydo böldi: %v", err)
	}
	user, err := vault.Open("")
	if err != nil {
		t.Fatal(err)
	}
	giveKey(in, accounts)
	if got := accessOf(t, file); !strings.HasPrefix(got, "P") || strings.Count(got, "(A;") != 3 {
		t.Errorf("ruxsat: %s", got)
	}
	svc, err := vault.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Unseal("x", user.Seal("x", "sir")); got != "sir" || err != nil {
		t.Errorf("%q %v", got, err)
	}
	t.Setenv("AppData", t.TempDir()) // kaliti yöq foydalanuvçi
	takeKey(in.Exe, in.Name)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("xizmatning fayli qoldi: %v", err)
	}
	if user, err = vault.Open(""); err != nil {
		t.Fatal(err)
	}
	if got, err := user.Unseal("x", svc.Seal("x", "sir")); got != "sir" || err != nil {
		t.Errorf("%q %v", got, err)
	}
	// Oçilmaydigan kalit (papka boşqa kompyuterdan köçirilgan) öçirilmaydi.
	if err := os.WriteFile(file, []byte("oçilmaydigan"), 0o600); err != nil {
		t.Fatal(err)
	}
	takeKey(in.Exe, in.Name)
	if b, err := os.ReadFile(file); err != nil || string(b) != "oçilmaydigan" {
		t.Errorf("%q %v", b, err)
	}
	// Yonida oçiladigani ham bor: u foydalanuvçiga qaytadi, oçilmaydigani esa fayl bilan birga yöqolmaydi.
	giveKey(in, accounts)
	if svc, err = vault.Open(file); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AppData", t.TempDir())
	takeKey(in.Exe, in.Name)
	if b, err := os.ReadFile(file); err != nil || !strings.HasPrefix(string(b), "oçilmaydigan\n") {
		t.Errorf("oçilmaydigan kalit yöqoldi: %q %v", b, err)
	}
	if user, err = vault.Open(""); err != nil {
		t.Fatal(err)
	}
	if got, err := user.Unseal("x", svc.Seal("x", "sir")); got != "sir" || err != nil {
		t.Errorf("%q %v", got, err)
	}
}

func TestInstalledArgs(t *testing.T) {
	line := windows.ComposeCommandLine([]string{`C:\Dastur 1\Savdo.exe`, RunArg, "Savdo", "-db", `D:\a b\x.db`})
	exe, args := installedArgs(line)
	if exe != `C:\Dastur 1\Savdo.exe` || strings.Join(args, "|") != `-db|D:\a b\x.db` {
		t.Errorf("%q %q", exe, args)
	}
	if exe, _ := installedArgs(`C:\x\boshqa.exe -k netsvcs`); exe != "" {
		t.Errorf("begona xizmat: %q", exe)
	}
}
