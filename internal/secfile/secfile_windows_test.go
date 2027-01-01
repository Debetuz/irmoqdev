package secfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func sddl(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

// Yopilgan fayl almaştirilganda yopiq qoladi, oçiq fayl esa papka ruxsatlari bilan (stol dasturida ikki Windows foydalanuvçisi).
func TestWriteFile_KeepsOwnACL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.auth.json")
	write := func(s string) {
		t.Helper()
		if err := WriteFile(path, []byte(s)); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != s {
			t.Fatalf("fayl: %q %v", b, err)
		}
	}
	write("1")
	plain := sddl(t, path)
	if dacl, err := ownDACL(path); dacl != nil || err != nil {
		t.Fatalf("yangi fayl papka ruxsatlarini olişi kerak: %s %v", plain, err)
	}
	me, err := currentUser()
	if err != nil {
		t.Fatal(err)
	}
	svc, err := windows.StringToSid(serviceSIDs + "1-2-3-4-5")
	if err != nil {
		t.Fatal(err)
	}
	if err := Restrict(path, me, svc); err != nil {
		t.Fatal(err)
	}
	closed := sddl(t, path)
	if dacl, err := ownDACL(path); dacl == nil || err != nil || dacl.AceCount != 4 {
		t.Fatalf("faqat tizim, administratorlar va berilgan hisoblar qolişi kerak: %s", closed)
	}
	write("2")
	if got := sddl(t, path); got != closed {
		t.Errorf("almaştirilgan faylning ruxsati özgardi:\n%s\n%s", closed, got)
	}
	if err := Check(path); err != nil {
		t.Errorf("oçiq faylga xato: %v", err)
	}
	// Zaxira nusxasi asli kabi yopiladi.
	copyPath := filepath.Join(filepath.Dir(path), "nusxa.auth.json")
	if err := WriteLike(copyPath, path, []byte("3")); err != nil || sddl(t, copyPath) != closed {
		t.Errorf("nusxa: %v %s", err, sddl(t, copyPath))
	}
	if err := Inherit(copyPath); err != nil {
		t.Fatal(err)
	}
	if dacl, err := ownDACL(copyPath); dacl != nil || err != nil {
		t.Errorf("ruxsat papkanikiga qaytmadi: %s %v", sddl(t, copyPath), err)
	}
	// Xizmatnikiga yopilgan faylni boşqa hisob oçsa - tuşunarli xato (administrator oça oladi).
	if err := Restrict(copyPath, svc); err != nil {
		t.Fatal(err)
	}
	defer Inherit(copyPath)
	if _, err := os.ReadFile(copyPath); err != nil {
		if err = Check(copyPath); err == nil || !strings.Contains(err.Error(), "service start") {
			t.Errorf("yopiq fayl xatosi: %v", err)
		}
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("vaqtinçalik fayl qoldi: %v", err)
	}
}
