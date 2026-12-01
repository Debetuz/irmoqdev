package launcher

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Debetuz/irmoqdev/internal/testutil"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	return NewStore(filepath.Join(testutil.TempDir(t), "launcher.json"))
}

func TestStore_LoadEmpty(t *testing.T) {
	bases, err := testStore(t).Load()
	if err != nil || len(bases) != 0 {
		t.Fatalf("bo'sh ro'yxat kutilgandi: %v, %v", bases, err)
	}
}

func TestStore_AddValidatesAndPersists(t *testing.T) {
	s := testStore(t)
	dir := testutil.TempDir(t)

	b, err := s.Add(Base{Name: "Demo", SchemaDir: dir, Backend: "sqlite", DB: "irmoq.db", Addr: "127.0.0.1:8082"})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if b.ID == "" || b.CreatedAt.IsZero() {
		t.Errorf("ID/CreatedAt to'ldirilmagan: %+v", b)
	}

	// Boshqa Store nusxasi ORQALI ham o'qilishi — diskka yozilgani.
	got, err := NewStore(s.Path).Load()
	if err != nil || len(got) != 1 || got[0].Name != "Demo" {
		t.Fatalf("diskdan o'qish: %v, %v", got, err)
	}
}

func TestStore_AddValidationErrors(t *testing.T) {
	s := testStore(t)
	dir := testutil.TempDir(t)
	valid := Base{Name: "Demo", SchemaDir: dir, Backend: "sqlite", DB: "irmoq.db", Addr: "127.0.0.1:8082"}

	cases := []struct {
		name string
		b    Base
	}{
		{"bo'sh nom", Base{SchemaDir: dir, DB: "x", Addr: "a"}},
		{"sxema yo'q", Base{Name: "X", SchemaDir: "", DB: "x", Addr: "a"}},
		{"sxema mavjud emas", Base{Name: "X", SchemaDir: filepath.Join(dir, "yoq"), DB: "x", Addr: "a"}},
		{"noma'lum backend", Base{Name: "X", SchemaDir: dir, Backend: "mysql", DB: "x", Addr: "a"}},
		{"db yo'q", Base{Name: "X", SchemaDir: dir, DB: "", Addr: "a"}},
		{"addr yo'q", Base{Name: "X", SchemaDir: dir, DB: "x", Addr: ""}},
	}
	for _, c := range cases {
		if _, err := s.Add(c.b); err == nil {
			t.Errorf("%s: xato kutilgandi", c.name)
		}
	}

	if _, err := s.Add(valid); err != nil {
		t.Fatalf("Add (valid): %v", err)
	}
	if _, err := s.Add(valid); err == nil {
		t.Error("takroriy nom rad etilishi kerak edi")
	}
	dup := valid
	dup.Name = "Boshqa"
	if _, err := s.Add(dup); err == nil {
		t.Error("takroriy manzil rad etilishi kerak edi")
	}
}

func TestStore_RemoveAndGet(t *testing.T) {
	s := testStore(t)
	dir := testutil.TempDir(t)
	b, err := s.Add(Base{Name: "Demo", SchemaDir: dir, Backend: "sqlite", DB: "irmoq.db", Addr: "127.0.0.1:8082"})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	if got, err := s.Get(b.ID); err != nil || got.Name != "Demo" {
		t.Fatalf("Get: %v, %v", got, err)
	}
	if err := s.Remove(b.ID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := s.Get(b.ID); err == nil {
		t.Error("o'chirilgandan keyin Get topmasligi kerak edi")
	}
	if err := s.Remove(b.ID); err == nil {
		t.Error("mavjud bo'lmagan ID uchun xato kutilgandi")
	}
}

func TestStore_Update(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(filepath.Join(dir, "list.json"))

	b1, err := store.Add(Base{
		Name:      "Birinchi",
		SchemaDir: ".",
		Backend:   "sqlite",
		DB:        "1.db",
		Addr:      "127.0.0.1:8080",
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.Add(Base{
		Name:      "Ikkinchi",
		SchemaDir: ".",
		Backend:   "sqlite",
		DB:        "2.db",
		Addr:      "127.0.0.1:8081",
	})
	if err != nil {
		t.Fatal(err)
	}

	updated, err := store.Update(b1.ID, Base{
		Name:      "Yangi nom",
		SchemaDir: ".",
		Backend:   "postgres",
		DB:        "host=x",
		Addr:      "127.0.0.1:9090",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != b1.ID || updated.Name != "Yangi nom" || updated.Backend != "postgres" || updated.Addr != "127.0.0.1:9090" {
		t.Errorf("Kutilmagan yangilanish: %+v", updated)
	}

	// Takroriy nom/manzil xatolari
	_, err = store.Update(b1.ID, Base{
		Name:      "ikkinchi", // b2 ning nomi bilan bir xil
		SchemaDir: ".",
		DB:        "x",
		Addr:      "127.0.0.1:9090",
	})
	if err == nil || !strings.Contains(err.Error(), "boshqa baza allaqachon ro'yxatda bor") {
		t.Errorf("Takroriy nom qabul qilindi, kutilgan xato chiqmadi: %v", err)
	}

	_, err = store.Update(b1.ID, Base{
		Name:      "Yangi nom",
		SchemaDir: ".",
		DB:        "x",
		Addr:      "127.0.0.1:8081", // b2 manzil
	})
	if err == nil || !strings.Contains(err.Error(), "allaqachon") {
		t.Errorf("Takroriy manzil qabul qilindi, kutilgan xato chiqmadi: %v", err)
	}
}

// Interfeys tili (2026-09-19): bo'sh (standart) yoki til belgisi.
func TestStore_LangValidation(t *testing.T) {
	s := testStore(t)
	dir := testutil.TempDir(t)
	if _, err := s.Add(Base{Name: "Bad", SchemaDir: dir, DB: "a.db", Addr: "127.0.0.1:8090", Lang: "uz Latn!"}); err == nil {
		t.Error("noto'g'ri til belgisi rad etilishi kerak edi")
	}
	b, err := s.Add(Base{Name: "Ok", SchemaDir: dir, DB: "b.db", Addr: "127.0.0.1:8091", Lang: "uz-Latn"})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	got, err := s.Get(b.ID)
	if err != nil || got.Lang != "uz-Latn" {
		t.Fatalf("Lang saqlanmadi: %+v %v", got, err)
	}
}
