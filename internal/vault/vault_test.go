package vault

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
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

// Bir vaqtda oçilgan nusxalar bitta kalitda kelişadi.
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

func TestVaultConcurrentCreate(t *testing.T) {
	t.Setenv(EnvKey, "")
	file := filepath.Join(t.TempDir(), "k")
	ids := make([]string, 8)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() {
			v, err := Open(file)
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
