package winsvc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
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
	db, auth, old := filepath.Join(dir, "x.db"), filepath.Join(dir, "x.db.auth.json"), filepath.Join(dir, "backups", "x-1.db.auth.json")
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
	if err := openAccess(sid, []string{dir}); err != nil {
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
	if err := closeAccess(sid, []string{dir, filepath.Join(dir, "yoq")}); err != nil {
		t.Fatal(err)
	}
	for _, p := range all {
		if got := accessOf(t, p); got != before[p] {
			t.Errorf("%s ruxsati qaytmadi:\n%s\n%s", p, before[p], got)
		}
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
