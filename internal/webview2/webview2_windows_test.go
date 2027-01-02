//go:build windows

package webview2

import (
	"os"
	"path/filepath"
	"testing"
)

// Imzo tekşiruvi: Microsoft imzolagan tizim fayli ötadi, imzosiz fayl (exe nomi bilan) rad etiladi.
func TestVerifyMicrosoftSignature(t *testing.T) {
	signed := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(signed); err != nil {
		t.Skip("powershell.exe topilmadi")
	}
	if err := VerifyMicrosoftSignature(signed); err != nil {
		t.Fatalf("Microsoft imzolagan fayl rad etildi: %v", err)
	}
	fake := filepath.Join(t.TempDir(), "MicrosoftEdgeWebview2Setup.exe")
	if err := os.WriteFile(fake, []byte("MZ not really"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyMicrosoftSignature(fake); err == nil {
		t.Fatal("imzosiz fayl qabul qilindi")
	}
	// Yöldagi maxsus belgilar buyruqqa aralaşmaydi (yöl muhit özgaruvçisi orqali).
	odd := filepath.Join(t.TempDir(), "a'b; exit 0 $(x).exe")
	if err := os.WriteFile(odd, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyMicrosoftSignature(odd); err == nil {
		t.Fatal("maxsus nomli imzosiz fayl qabul qilindi")
	}
}

// Kutubxona topolmaydigan yoki eski komponent örnatilgan hisoblanmaydi: oyna jim osilib qolardi.
func TestUsableEngine(t *testing.T) {
	for dir, want := range map[string]bool{
		`C:\Program Files (x86)\Microsoft\EdgeWebView\Application\159.0.4402.78`: true,
		`C:\x\100.0.1150.30`: true,
		`C:\x\99.0.1149.1`:   false,
		`C:\x\Application`:   false,
		``:                   false,
	} {
		if got := usableEngine(dir); got != want {
			t.Errorf("%q: %v, kutilgan %v", dir, got, want)
		}
	}
	if registered() && !engineFound() {
		t.Error("komponent örnatilgan, lekin kutubxona uni topolmaydi")
	}
}
