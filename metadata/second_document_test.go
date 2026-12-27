package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Fayldagi ikkinçi YAML hujjat jim taşlab yuborilmaydi (2026-12-27 sinovi).
func TestSecondYAMLDocumentRejected(t *testing.T) {
	one := "kind: catalog\nname: Units\nattributes:\n  - {name: title, type: string, length: 50}\n"
	two := "---\nkind: catalog\nname: Items\nattributes:\n  - {name: title, type: string, length: 50}\n"
	_, err := LoadFS(fstest.MapFS{"catalogs/units.yaml": {Data: []byte(one + two)}}, ".")
	if err == nil || !strings.Contains(err.Error(), "catalogs/units.yaml") || !strings.Contains(err.Error(), "ikkinchi YAML hujjat") {
		t.Fatalf("ikkinçi hujjat haqida xato kutilgan, olingan: %v", err)
	}
	// Boşidagi `---`, oxiridagi böş hujjat va izoh - xato emas.
	for _, text := range []string{"---\n" + one, one + "---\n", one + "---\n# izoh\n", one + "...\n"} {
		if _, err := LoadFS(fstest.MapFS{"catalogs/units.yaml": {Data: []byte(text)}}, "."); err != nil {
			t.Errorf("%q yuklanişi kerak: %v", text, err)
		}
	}
}
