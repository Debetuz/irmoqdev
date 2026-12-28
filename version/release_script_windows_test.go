package version

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Reliz fayllari yonidagi .sha256 Linux'da `sha256sum -c` bilan tekşiriladi: qator oxirida CR bölsa u nomning bir qismi
// hisoblanadi va fayl topilmaydi. Skriptdagi funksiyaning özi reliz yiğadigan Windows PowerShell'da işga tuşiriladi.
func TestReleaseScript_SHA256File(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "scripts", "release.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	fn := regexp.MustCompile(`(?ms)^function Write-Sha256.*?^}\n`).FindString(text)
	if fn == "" {
		t.Fatal("scripts/release.ps1: Write-Sha256 funksiyasi yöq")
	}
	for _, line := range strings.Split(strings.Replace(text, fn, "", 1), "\n") {
		if code := strings.TrimSpace(line); strings.Contains(code, ".sha256") && !strings.HasPrefix(code, "#") {
			t.Errorf(".sha256 Write-Sha256 dan taşqarida yoziladi: %s", code)
		}
	}

	dir := t.TempDir()
	const name = "irmoq-0.0.0-linux-amd64"
	body := []byte("sinov")
	script := filepath.Join(dir, "t.ps1")
	if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("$ErrorActionPreference = 'Stop'\nSet-Location $PSScriptRoot\n"+fn+"Write-Sha256 '"+name+"'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(body))
	if got := strings.TrimSpace(string(out)); got != sum {
		t.Errorf("funksiya natijasi %q, kutilgan %q", got, sum)
	}
	got, err := os.ReadFile(filepath.Join(dir, name+".sha256"))
	if want := sum + "  " + name + "\n"; err != nil || string(got) != want {
		t.Errorf("%q (%v), kutilgan %q", got, err, want)
	}
}
