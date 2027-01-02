package selfupdate

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Antivirus yangi .exe ni bir lahza oçiq uşlaydi: Windows'da şu payt nomini almaştirib bölmaydi. Yangilaş kutadi, yiqilmaydi.
func TestSwap_FileBusy(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("oçiq faylni nomlaş faqat Windows'da taqiqlanadi")
	}
	for _, name := range []string{"app.exe", "app.exe.new", "app.exe.old"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			exe := filepath.Join(dir, "app.exe")
			writeFile(t, exe, "OLD")
			writeFile(t, exe+".new", "NEW")
			writeFile(t, exe+".old", "OLDER")
			hold, err := os.Open(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			time.AfterFunc(300*time.Millisecond, func() { _ = hold.Close() })
			if err := Swap(exe); err != nil {
				t.Fatal(err)
			}
			for f, want := range map[string]string{exe: "NEW", exe + ".old": "OLD"} {
				if b, _ := os.ReadFile(f); string(b) != want {
					t.Errorf("%s: %q, kutilgan %q", filepath.Base(f), b, want)
				}
			}
			if hold, err = os.Open(exe); err != nil {
				t.Fatal(err)
			}
			time.AfterFunc(300*time.Millisecond, func() { _ = hold.Close() })
			if err := Rollback(exe); err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(exe); string(b) != "OLD" {
				t.Errorf("qaytarilgani: %q", b)
			}
		})
	}
}
