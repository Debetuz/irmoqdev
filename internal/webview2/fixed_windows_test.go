//go:build windows

package webview2

import (
	"os"
	"path/filepath"
	"testing"
)

func makeFakeRuntime(t *testing.T, dir string) {
	t.Helper()
	for _, f := range []string{"msedgewebview2.exe", filepath.Join("EBWebView", "x64", "EmbeddedBrowserWebView.dll")} {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Fiksirlangan papka: aniq yöl, ikki qavatli arxiv (bir pastki papka), keraksiz papka rad etiladi.
func TestFixedFolder(t *testing.T) {
	base := t.TempDir()
	t.Setenv(FixedEnvVar, base)
	if got := FixedFolder(); got != "" && got == base {
		t.Fatalf("böş papka qabul qilindi: %s", got)
	}
	inner := filepath.Join(base, "Microsoft.WebView2.FixedVersionRuntime.159.0.4402.55.x64")
	makeFakeRuntime(t, inner)
	if got := FixedFolder(); got != inner {
		t.Fatalf("ikki qavatli papka: %q", got)
	}
	t.Setenv(FixedEnvVar, inner)
	if got := FixedFolder(); got != inner {
		t.Fatalf("aniq papka: %q", got)
	}
}

// UseFixed: ruxsat beriladi, loader DLL çiqariladi, muhit özgaruvçisi örnatiladi.
func TestUseFixed(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	dir := filepath.Join(t.TempDir(), "WebView2")
	makeFakeRuntime(t, dir)
	t.Setenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER", "")
	if err := UseFixed(dir); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER"); got != dir {
		t.Fatalf("muhit özgaruvçisi: %q", got)
	}
	ldir, err := extractLoader()
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(ldir, "WebView2Loader.dll")); err != nil || st.Size() != int64(len(loaderDLL)) {
		t.Fatalf("loader DLL: %v", err)
	}
	if err := VerifyMicrosoftSignature(filepath.Join(ldir, "WebView2Loader.dll")); err != nil {
		t.Fatalf("loader DLL imzosi: %v", err)
	}
	if err := UseFixed(dir); err != nil { // ikkinçi marta - belgi bor, icacls qayta işlamaydi
		t.Fatal(err)
	}
}
