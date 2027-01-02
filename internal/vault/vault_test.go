package vault

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestVault(t *testing.T) {
	t.Setenv(EnvKey, "")
	file := filepath.Join(t.TempDir(), "IRMOQ", "secret.key")
	v, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	s := v.Seal("phone.sales.password", "maxfiy parol")
	if strings.Contains(s, "maxfiy") || s == v.Seal("phone.sales.password", "maxfiy parol") {
		t.Errorf("şifr: %s", s)
	}
	again, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := again.Unseal("phone.sales.password", s); err != nil || got != "maxfiy parol" {
		t.Errorf("qayta oçiş: %q %v", got, err)
	}
	if _, err := again.Unseal("phone.sales.key", s); !errors.Is(err, ErrBroken) {
		t.Errorf("boşqa maydonga köçirilgan sir: %v", err)
	}
	for _, bad := range []string{"maxfiy parol", "enc:v1:", s[:len(s)-6] + "AAAAAA"} {
		if got, err := again.Unseal("phone.sales.password", bad); !errors.Is(err, ErrBroken) {
			t.Errorf("%q: %q %v", bad, got, err)
		}
	}
	other, err := Open(filepath.Join(t.TempDir(), "k"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Unseal("phone.sales.password", s); !errors.Is(err, ErrOtherKey) {
		t.Errorf("boşqa kompyuter: %v", err)
	}
	if b, _ := os.ReadFile(file); len(b) < 40 {
		t.Errorf("kalit fayli: %d bayt", len(b))
	}
	if x := v.Seal("a", ""); x != "" {
		t.Errorf("böş sir: %q", x)
	}
	t.Setenv(EnvKey, "qisqa")
	if _, err := Open(file); err == nil {
		t.Error("qisqa kalit qabul qilindi")
	}
	t.Setenv(EnvKey, strings.Repeat("k", 32))
	a, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Open("")
	if got, err := b.Unseal("x", a.Seal("x", "sir")); err != nil || got != "sir" {
		t.Errorf("muhit özgaruvçisi: %q %v", got, err)
	}
}

// TestVaultOpenKeyFile - nusxadan hammaga oçiq huquq bilan tiklangan kalit faylini boşqa foydalanuvçi öqiy olmaydi.
func TestVaultOpenKeyFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows'da kalit DPAPI bilan himoyalangan")
	}
	file := filepath.Join(t.TempDir(), "secret.key")
	if _, err := Open(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(file); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", st.Mode(), err)
	}
}

// Bir vaqtda oçilgan nusxalar bitta kalitda kelişadi: yangi faylda ham, oçilmay qolgan faylni yangilaşda ham.
func TestVaultConcurrentCreate(t *testing.T) {
	t.Setenv(EnvKey, "")
	file := filepath.Join(t.TempDir(), "k")
	sameKey(t, file, Open)
	write(t, file, "oçilmaydigan")
	sameKey(t, file, Renew)
}

func sameKey(t *testing.T, file string, open func(string) (*Vault, error)) {
	t.Helper()
	ids := make([]string, 8)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() {
			v, err := open(file)
			if err != nil {
				t.Error(err)
				return
			}
			ids[i] = v.id
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("kalitlar har xil: %v", ids)
		}
	}
}

func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustOpen(t *testing.T, file string) *Vault {
	t.Helper()
	v, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func opens(t *testing.T, v *Vault, sealed, want string) {
	t.Helper()
	if got, err := v.Unseal("x", sealed); got != want || err != nil {
		t.Errorf("%q %v, kerak %q", got, err, want)
	}
}

// TestVaultRenew - oçilmay qolgan faylga yangi kalit qöşiladi, eski qator qoladi: u yana oçilsa (Windows paroli qaytarilgan) eski
// sirlar ham, yangilari ham öqiladi (O208).
func TestVaultRenew(t *testing.T) {
	t.Setenv(EnvKey, "")
	file := filepath.Join(t.TempDir(), "secret.key")
	old := mustOpen(t, file).Seal("x", "eski")
	line := read(t, file)
	write(t, file, "oçilmaydigan\n")
	if _, err := Open(file); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("Open: %v", err)
	}
	v, err := Renew(file)
	if err != nil {
		t.Fatal(err)
	}
	fresh := v.Seal("x", "yangi")
	if _, err := v.Unseal("x", old); !errors.Is(err, ErrOtherKey) {
		t.Errorf("eski sir: %v", err)
	}
	opens(t, mustOpen(t, file), fresh, "yangi")
	now := read(t, file)
	if !strings.HasPrefix(now, "oçilmaydigan\n") {
		t.Errorf("eski qator öçgan: %q", now)
	}
	write(t, file, strings.Replace(now, "oçilmaydigan", line, 1))
	v = mustOpen(t, file)
	opens(t, v, old, "eski")
	opens(t, v, fresh, "yangi")
	if again, err := Renew(file); err != nil || again.id != v.id || len(again.keys) != 2 { // oçiladigan faylga tegilmaydi
		t.Errorf("Renew: %v", err)
	}
}

// Dastur yozayotganda öçib qolsa, .new fayli keyingi yozişni töxtatib qöymaydi.
func TestVaultStaleClaim(t *testing.T) {
	t.Setenv(EnvKey, "")
	file := filepath.Join(t.TempDir(), "secret.key")
	write(t, file+".new", "")
	at := time.Now().Add(-2 * claimLimit)
	if err := os.Chtimes(file+".new", at, at); err != nil {
		t.Fatal(err)
	}
	mustOpen(t, file)
	if _, err := os.Stat(file + ".new"); !os.IsNotExist(err) {
		t.Errorf(".new qoldi: %v", err)
	}
}

// TestVaultService - foydalanuvçi va xizmat bir-birining sirlarini oçadi; xizmatning fayli kalit yozilişidan oldin yopiladi.
func TestVaultService(t *testing.T) {
	t.Setenv(EnvKey, "")
	home := t.TempDir()
	t.Setenv("AppData", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	user, err := DefaultFile()
	if err != nil || !strings.HasPrefix(user, home) {
		t.Skipf("foydalanuvçi papkasi almaşmadi: %s %v", user, err)
	}
	guarded, refuse := 0, false
	svc := File{Path: filepath.Join(t.TempDir(), "S-service.key"), Guard: func(p string) error {
		if st, err := os.Stat(p); err != nil || st.Size() != 0 {
			t.Errorf("fayl yopilmasdan yozilgan: %v", err)
		}
		if guarded++; refuse {
			return errors.New("FAT")
		}
		return nil
	}}
	if done, err := Share(File{Path: user}, svc); done || err != nil {
		t.Fatalf("kalit yöq edi: %v %v", done, err)
	}
	if _, err := os.Stat(svc.Path); !os.IsNotExist(err) {
		t.Fatalf("keraksiz fayl: %v", err)
	}
	sealed := mustOpen(t, "").Seal("x", "foydalanuvçi")
	if done, err := Share(File{Path: user}, svc); !done || err != nil || guarded != 1 {
		t.Fatalf("%v %v %d", done, err, guarded)
	}
	// Xizmat hisobining papkasi boşqa.
	t.Setenv("AppData", filepath.Join(home, "xizmat"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xizmat"))
	t.Cleanup(func() { UseService(File{}) })
	UseService(svc)
	opens(t, mustOpen(t, ""), sealed, "foydalanuvçi")
	// Kaliti yöq foydalanuvçi örnatgan: xizmat kalitni öz fayliga yozadi, öçirilganda u foydalanuvçining kalitiga qöşiladi.
	svc.Path += "2"
	UseService(svc)
	own := mustOpen(t, "").Seal("x", "xizmat")
	if _, err := os.Stat(svc.Path); err != nil || guarded != 2 {
		t.Errorf("%v %d", err, guarded)
	}
	if done, err := Share(svc, File{Path: user}); !done || err != nil {
		t.Fatalf("%v %v", done, err)
	}
	v := mustOpen(t, user)
	opens(t, v, sealed, "foydalanuvçi")
	opens(t, v, own, "xizmat")
	before := read(t, user)
	if done, err := Share(svc, File{Path: user}); !done || err != nil || read(t, user) != before {
		t.Errorf("takroriy beriş faylni özgartirdi: %v %v", done, err)
	}
	// Faylni yopib bölmaydi (ruxsatsiz disk): kalit oçiq yozilmaydi, xizmat hisobining papkasiga tuşadi.
	svc.Path, refuse = svc.Path+"3", true
	UseService(svc)
	id := mustOpen(t, "").id
	if _, err := os.Stat(svc.Path); !os.IsNotExist(err) {
		t.Errorf("yopilmagan fayl: %v", err)
	}
	if _, err := os.Stat(svc.Path + ".new"); !os.IsNotExist(err) {
		t.Errorf("yopilmagan .new: %v", err)
	}
	if again := mustOpen(t, "").id; again != id {
		t.Errorf("qayta oçilganda boşqa kalit: %s %s", id, again)
	}
}

// Kalit xizmat faylida bor, lekin fayl nusxadan oçiq ruxsat bilan qaytgan bölişi mumkin: qayta örnatişda u yana yopiladi.
func TestShare_GuardsExistingFile(t *testing.T) {
	t.Setenv(EnvKey, "")
	from := File{Path: filepath.Join(t.TempDir(), "secret.key")}
	mustOpen(t, from.Path)
	closed := []string{}
	to := File{Path: filepath.Join(t.TempDir(), "S-service.key"), Guard: func(p string) error { closed = append(closed, filepath.Base(p)); return nil }}
	for range 2 {
		if done, err := Share(from, to); !done || err != nil {
			t.Fatalf("%v %v", done, err)
		}
	}
	if len(closed) != 2 || closed[1] != "S-service.key" {
		t.Errorf("yopilgan fayllar: %v", closed)
	}
	to.Guard = func(string) error { return errors.New("FAT") }
	if _, err := Share(from, to); err == nil {
		t.Error("yopilmagan fayl haqida aytilmadi")
	}
}
