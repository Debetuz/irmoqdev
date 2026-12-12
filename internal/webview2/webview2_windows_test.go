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
