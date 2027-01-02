package testutil

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// B64: konfiguratsiya qatlami kontrakti - ikkala backend testlari chaqiradi.

// RunConfigLayerContract — ikkala backend uchun umumiy ssenariy (postgres testi ham chaqiradi).
func RunConfigLayerContract(t *testing.T, s storage.ConfigLayerStore) {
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

	// Bir neça fayl birga (O117): yöq faylni öçiriş xato emas.
	if err := s.ChangeConfigLayerFiles(ctx, []storage.ConfigLayerFile{{Path: "catalogs/a.yaml", Content: []byte("v3")}, {Path: "d.yaml", Content: []byte("c")}}, []string{"img/logo.ico", "yoq.yaml"}); err != nil {
		t.Fatal(err)
	}
	if fs, _ := s.ConfigLayerFiles(ctx); len(fs) != 2 || string(fs[0].Content) != "v3" || fs[0].BaseHash != "" || fs[1].Path != "d.yaml" {
		t.Fatalf("birga özgariş: %+v", fs)
	}

	// Qaytariş (O223): faqat biz yozgan holat turgan bölsa, aks holda heç narsa özgarmaydi.
	at := time.Now().UTC()
	if err := s.ChangeConfigLayerFiles(ctx, []storage.ConfigLayerFile{{Path: "catalogs/a.yaml", Content: []byte("v4"), UpdatedAt: at}, {Path: "e.yaml", Content: []byte("e"), UpdatedAt: at}}, []string{"d.yaml"}); err != nil {
		t.Fatal(err)
	}
	back := []storage.ConfigLayerFile{{Path: "catalogs/a.yaml", Content: []byte("v3"), BaseHash: "h3"}, {Path: "d.yaml", Content: []byte("c")}}
	for name, written := range map[string]map[string]time.Time{
		"özgargan":    {"catalogs/a.yaml": at.Add(time.Nanosecond), "e.yaml": at},
		"öçirilmagan": {"catalogs/a.yaml": {}, "e.yaml": at},
		"öçirilgan":   {"catalogs/a.yaml": at, "e.yaml": at, "d.yaml": at},
		"yangi fayl":  {"catalogs/a.yaml": at, "e.yaml": at.Add(time.Nanosecond)},
	} {
		if err := s.UndoConfigLayerFiles(ctx, back, []string{"e.yaml"}, written); !errors.Is(err, storage.ErrStaleState) {
			t.Errorf("%s: %v", name, err)
		}
		if fs, _ := s.ConfigLayerFiles(ctx); len(fs) != 2 || string(fs[0].Content) != "v4" || fs[1].Path != "e.yaml" {
			t.Fatalf("%s: %+v", name, fs)
		}
	}
	if err := s.UndoConfigLayerFiles(ctx, back, []string{"e.yaml"}, map[string]time.Time{"catalogs/a.yaml": at, "e.yaml": at}); err != nil {
		t.Fatal(err)
	}
	if fs, _ := s.ConfigLayerFiles(ctx); len(fs) != 2 || string(fs[0].Content) != "v3" || fs[0].BaseHash != "h3" || fs[1].Path != "d.yaml" {
		t.Fatalf("qaytarilgan qatlam: %+v", fs)
	}

	// B64e: to'liq almashtirish va versiyalar.
	if err := s.ReplaceConfigLayerFiles(ctx, []storage.ConfigLayerFile{{Path: "x.yaml", Content: []byte("x"), BaseHash: "h"}}); err != nil {
		t.Fatal(err)
	}
	if fs, _ := s.ConfigLayerFiles(ctx); len(fs) != 1 || fs[0].Path != "x.yaml" || fs[0].BaseHash != "h" {
		t.Fatalf("almashtirilgan qatlam: %+v", fs)
	}
	if err := s.ReplaceConfigLayerFiles(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if fs, _ := s.ConfigLayerFiles(ctx); len(fs) != 0 {
		t.Fatalf("bo'sh qatlam: %+v", fs)
	}
	if vs, err := s.ConfigLayerVersions(ctx); err != nil || len(vs) != 0 {
		t.Fatalf("versiyalar bo'sh: %v %v", vs, err)
	}
	for _, id := range []string{"20261201-100000-000", "20261201-110000-000"} {
		if err := s.AddConfigLayerVersion(ctx, storage.ConfigLayerVersion{ID: id, User: "boss", Note: "n" + id, Files: 2, Size: 3}, []byte("zip"+id)); err != nil {
			t.Fatal(err)
		}
	}
	vs, err := s.ConfigLayerVersions(ctx)
	if err != nil || len(vs) != 2 || vs[0].ID != "20261201-110000-000" || vs[0].User != "boss" || vs[0].Files != 2 || vs[0].Size != 3 || vs[0].CreatedAt.IsZero() {
		t.Fatalf("versiyalar (eng yangisi birinchi): %+v %v", vs, err)
	}
	v, data, err := s.ConfigLayerVersion(ctx, "20261201-100000-000")
	if err != nil || string(data) != "zip20261201-100000-000" || v.Note != "n20261201-100000-000" {
		t.Fatalf("versiya: %+v %q %v", v, data, err)
	}
	if _, _, err := s.ConfigLayerVersion(ctx, "yoq"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("yo'q versiya: %v", err)
	}
}
