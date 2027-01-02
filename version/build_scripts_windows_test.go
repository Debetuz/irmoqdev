package version

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// new-app.ps1 va build-app.ps1 haqiqiy Windows PowerShell'da, irmoq.exe örniga chaqiruvlarni yozib boradigan soxta buyruq bilan.

// fakeIrmoq - calls.txt ga har çaqiruvni yozadi, `pack` oxirgi argumentdagi faylni yaratadi.
func fakeIrmoq(t *testing.T, version string) (exe string, calls func() []string) {
	t.Helper()
	dir := t.TempDir()
	exe = filepath.Join(dir, "irmoq.cmd")
	body := "@echo off\r\nif \"%1\"==\"version\" (echo IRMOQ " + version + "& exit /b 0)\r\necho %*>>\"%~dp0calls.txt\"\r\n" +
		"if not \"%1\"==\"pack\" exit /b 0\r\nfor %%a in (%*) do set last=%%~a\r\necho x>\"%last%\"\r\n"
	if err := os.WriteFile(exe, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return exe, func() []string {
		b, _ := os.ReadFile(filepath.Join(dir, "calls.txt"))
		return strings.Split(strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n")), "\n")
	}
}

func runScript(t *testing.T, name string, args ...string) (string, error) {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "scripts", name))
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("powershell", append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", path}, args...)...).CombinedOutput()
	return string(out), err
}

// O184: naşr qatlami bilan yiğilganda testlar ham şu qatlam bilan yuradi, testlar faqat qatlamda bölsa ham.
func TestBuildApp_OverlayTests(t *testing.T) {
	for _, c := range []struct {
		name, version string
		tests         string // tests/ papkasi qayerda
		want          string // test çaqiruvi; "" - yöq
	}{
		{"base", "0.71.0", "config", "test -schema CFG -overlay A,B"},
		{"second layer only", "0.71.0", "b", "test -schema CFG -overlay A,B"},
		{"none", "0.71.0", "", ""},
		{"old platform", "0.57.0", "config", "test -schema CFG"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for _, d := range []string{"config", "a", "b"} {
				if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if c.tests != "" {
				if err := os.Mkdir(filepath.Join(dir, c.tests, "tests"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			exe, calls := fakeIrmoq(t, c.version)
			cfg, a, b := filepath.Join(dir, "config"), filepath.Join(dir, "a"), filepath.Join(dir, "b")
			out, err := runScript(t, "build-app.ps1", "X", "-Schema", cfg, "-Overlay", a+","+b, "-Irmoq", exe)
			if err != nil || !strings.Contains(out, "READY") {
				t.Fatalf("%v: %s", err, out)
			}
			got := ""
			for _, l := range calls() {
				if strings.HasPrefix(l, "test ") {
					got = strings.NewReplacer(`"`, "", a+","+b, "A,B", cfg, "CFG").Replace(l)
				}
			}
			if got != c.want {
				t.Errorf("test çaqiruvi: %q, kutilgan %q\n%s", got, c.want, strings.Join(calls(), "\n"))
			}
			if old := c.version == "0.57.0"; old != strings.Contains(out, "older than 0.58") {
				t.Errorf("ogohlantiriş: %s", out)
			}
		})
	}
}
