package sqlite

import (
	"context"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// B64: konfiguratsiya qatlami - yozish, almashtirish, o'chirish, tartib, ikkilik mazmun.
func TestSQLite_ConfigLayer(t *testing.T) {
	e, _ := testEngine(t)
	runConfigLayerContract(t, e)
}

func runConfigLayerContract(t *testing.T, s storage.ConfigLayerStore) {
	t.Helper()
	ctx := context.Background()
	if fs, err := s.ConfigLayerFiles(ctx); err != nil || len(fs) != 0 {
		t.Fatalf("bo'sh qatlam: %v %v", fs, err)
	}
	bin := []byte{0, 1, 2, 255, 'x'}
	for _, f := range []storage.ConfigLayerFile{
		{Path: "reports/b.yaml", Content: []byte("kind: report\n")},
		{Path: "catalogs/a.yaml", Content: []byte("kind: catalog\n"), BaseHash: "abc"},
		{Path: "img/logo.ico", Content: bin},
	} {
		if err := s.PutConfigLayerFile(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.PutConfigLayerFile(ctx, storage.ConfigLayerFile{Path: "catalogs/a.yaml", Content: []byte("v2"), BaseHash: "abc"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteConfigLayerFile(ctx, "reports/b.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteConfigLayerFile(ctx, "yoq.yaml"); err != nil {
		t.Fatalf("yo'q faylni o'chirish xato emas: %v", err)
	}
	fs, err := s.ConfigLayerFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 || fs[0].Path != "catalogs/a.yaml" || string(fs[0].Content) != "v2" || fs[0].BaseHash != "abc" || fs[0].UpdatedAt.IsZero() {
		t.Fatalf("qatlam: %+v", fs)
	}
	if fs[1].Path != "img/logo.ico" || string(fs[1].Content) != string(bin) || fs[1].BaseHash != "" {
		t.Fatalf("ikkilik fayl: %+v", fs[1])
	}
}
