package metadata

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Hujjat va tabel qismi jadvallari nomi toqnaşuvi yuklaşda aytiladi (2026-12-27 sinovi).
func TestDocumentTableNameCollision(t *testing.T) {
	doc := func(name, sections string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("kind: document\nname: " + name + "\nheader:\n  - {name: note, type: string, length: 20}\ntabular_sections:\n" + sections)}
	}
	sec := func(name string) string {
		return "  " + name + ":\n    - {name: qty, type: decimal, precision: 18, scale: 3}\n"
	}
	for what, fs := range map[string]fstest.MapFS{
		"bölim nomlari faqat harf katta-kiçikligi bilan farq qiladi": {"documents/sale.yaml": doc("Sale", sec("rows")+sec("Rows"))},
		"hujjat nomi boşqa hujjat bölimi jadvaliga teng":             {"documents/sale.yaml": doc("Sale", sec("rows")), "documents/sale_rows.yaml": doc("Sale_rows", sec("lines"))},
	} {
		if _, err := LoadFS(fs, "."); err == nil || !strings.Contains(err.Error(), "bitta jadvalga tushadi") {
			t.Errorf("%s: toqnaşuv haqida xato kutilgan, olingan: %v", what, err)
		}
	}
	ok := fstest.MapFS{"documents/sale.yaml": doc("Sale", sec("rows")+sec("extra")), "documents/sale2.yaml": doc("Sale2", sec("rows"))}
	if _, err := LoadFS(ok, "."); err != nil {
		t.Errorf("toqnaşuvsiz sxema yuklanişi kerak: %v", err)
	}
}
