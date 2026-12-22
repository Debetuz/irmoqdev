package version

import (
	"os"
	"strings"
	"testing"
)

// CLAUDE.md har sessiyada töliq yuklanadi: 2026-12-22 gaça u 5361 qatorga yetgan edi. Tarix va "nega"
// docs/qarorlar_tarixi.md ga yoziladi, bu yerda faqat qisqa qoidalar qoladi.
func TestClaudeMD_StaysShort(t *testing.T) {
	data, err := os.ReadFile("../CLAUDE.md")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "\n"); n > 200 {
		t.Errorf("CLAUDE.md %d qator (çegara 200) - tarixni docs/qarorlar_tarixi.md ga köçiring", n)
	}
	if !strings.Contains(string(data), "docs/qarorlar_tarixi.md") {
		t.Error("CLAUDE.md qarorlar tarixiga havola qilmaydi")
	}
	if _, err := os.Stat("../docs/qarorlar_tarixi.md"); err != nil {
		t.Error(err)
	}
}
