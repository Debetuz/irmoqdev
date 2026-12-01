package postgres

import (
	"context"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// B64: SQLite bilan bir xil ssenariy (storage/sqlite/configlayer_test.go).
func TestIntegration_ConfigLayer(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()
	if fs, err := e.ConfigLayerFiles(ctx); err != nil || len(fs) != 0 {
		t.Fatalf("bo'sh qatlam: %v %v", fs, err)
	}
	bin := []byte{0, 1, 2, 255, 'x'}
	for _, f := range []storage.ConfigLayerFile{
		{Path: "reports/b.yaml", Content: []byte("kind: report\n")},
		{Path: "catalogs/a.yaml", Content: []byte("kind: catalog\n"), BaseHash: "abc"},
		{Path: "img/logo.ico", Content: bin},
	} {
		if err := e.PutConfigLayerFile(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.PutConfigLayerFile(ctx, storage.ConfigLayerFile{Path: "catalogs/a.yaml", Content: []byte("v2"), BaseHash: "abc"}); err != nil {
		t.Fatal(err)
	}
	if err := e.DeleteConfigLayerFile(ctx, "reports/b.yaml"); err != nil {
		t.Fatal(err)
	}
	fs, err := e.ConfigLayerFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 || fs[0].Path != "catalogs/a.yaml" || string(fs[0].Content) != "v2" || fs[0].BaseHash != "abc" || fs[0].UpdatedAt.IsZero() {
		t.Fatalf("qatlam: %+v", fs)
	}
	if fs[1].Path != "img/logo.ico" || string(fs[1].Content) != string(bin) {
		t.Fatalf("ikkilik fayl: %+v", fs[1])
	}
}
