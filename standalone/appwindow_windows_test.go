//go:build windows

package standalone

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Ilova oynasi: IRMOQ_APP_BROWSER ustun, mavjud bo'lmagan yöl e'tiborsiz; argumentlarda --app va alohida profil.
func TestAppBrowserAndArgs(t *testing.T) {
	fake := filepath.Join(t.TempDir(), "msedge.exe")
	if err := os.WriteFile(fake, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IRMOQ_APP_BROWSER", fake)
	if got := appBrowser(); got != fake {
		t.Fatalf("aniq körsatilgan brauzer: %q", got)
	}
	t.Setenv("IRMOQ_APP_BROWSER", filepath.Join(t.TempDir(), "yoq.exe"))
	if got := appBrowser(); got != "" && !fileExists(got) {
		t.Fatalf("mavjud bo'lmagan yöl qaytdi: %q", got)
	}
	args := appWindowArgs("http://127.0.0.1:8080", `C:\p`)
	if !slices.Contains(args, "--app=http://127.0.0.1:8080") || !slices.Contains(args, `--user-data-dir=C:\p`) {
		t.Fatal(args)
	}
}
