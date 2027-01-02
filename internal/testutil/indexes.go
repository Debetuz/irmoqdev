package testutil

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// B66: indekslarni sinxronlash kontrakti - ikkala backend. withUnique - `sku` noyob, plain - indeks yo'q sxema.
type IndexBackend interface {
	storage.Engine
	storage.IndexSyncer
}

// RunIndexSyncContract — takrorlar bo'lsa noyoblik yoqilmaydi (xatosiz); tuzatilgach yoqiladi; sxemadan
// olib tashlansa o'chadi; keepExtra - o'chirilmaydi.
func RunIndexSyncContract(t *testing.T, e IndexBackend, table string, plain, withUnique *metadata.SchemaRegistry) {
	t.Helper()
	ctx := context.Background()
	add := func(sku string) (string, error) {
		id := uuid.Must(uuid.NewV7()).String()
		return id, e.Insert(ctx, storage.Record{Table: table, ID: id, Fields: map[string]any{"sku": sku}})
	}
	for _, sku := range []string{"A1", "A1", "", ""} {
		if _, err := add(sku); err != nil {
			t.Fatalf("indekssiz yozish %q: %v", sku, err)
		}
	}
	problems, err := e.SyncIndexes(ctx, withUnique, false)
	if err != nil || len(problems) != 1 || len(problems[0].Samples) != 1 {
		t.Fatalf("takrorlar: %v %v", problems, err)
	}
	// Dastur ishlashda davom etadi: noyoblik yo'q.
	third, err := add("A1")
	if err != nil {
		t.Fatalf("noyoblik yoqilmagan holatda yozish: %v", err)
	}
	// Takrorlarni tuzatish.
	rows, err := e.Find(ctx, storage.Query{Table: table, Where: []storage.Condition{{Column: "sku", Op: storage.OpEq, Value: "A1"}}, OrderBy: []string{"id"}})
	if err != nil || len(rows) != 3 {
		t.Fatalf("A1 qatorlari: %d %v", len(rows), err)
	}
	for i, id := range []string{rows[1].ID, third} {
		if err := e.Update(ctx, table, id, map[string]any{"sku": []string{"A2", "A3"}[i]}, -1); err != nil {
			t.Fatal(err)
		}
	}
	if problems, err = e.SyncIndexes(ctx, withUnique, false); err != nil || len(problems) != 0 {
		t.Fatalf("tuzatilgach: %v %v", problems, err)
	}
	_, err = add("A1")
	var ue *storage.UniqueError
	if !errors.As(err, &ue) || !ue.Declared || !errors.Is(err, storage.ErrDuplicate) || len(ue.Columns) != 1 || ue.Columns[0] != "sku" {
		t.Fatalf("noyoblik: %v", err)
	}
	if _, err := add(""); err != nil {
		t.Fatalf("bo'sh qiymat noyoblikka kirmaydi: %v", err)
	}
	// Takroriy sinxronlash - o'zgarishsiz.
	if problems, err = e.SyncIndexes(ctx, withUnique, false); err != nil || len(problems) != 0 {
		t.Fatalf("takroriy: %v %v", problems, err)
	}
	// keepExtra - ortiqcha indeks qoladi.
	if _, err := e.SyncIndexes(ctx, plain, true); err != nil {
		t.Fatal(err)
	}
	if _, err := add("A1"); !errors.Is(err, storage.ErrDuplicate) {
		t.Fatalf("keepExtra indeksni o'chirmasligi kerak: %v", err)
	}
	// Sxemadan olib tashlandi - indeks o'chadi.
	if _, err := e.SyncIndexes(ctx, plain, false); err != nil {
		t.Fatal(err)
	}
	if _, err := add("A1"); err != nil {
		t.Fatalf("indeks o'chirilgach yozish: %v", err)
	}
}

// RunSectionIndexContract - hujjat indeksi sana va jadval qismida (O171): yaratiladi, qayta işga tuşganda özgarmaydi, sxemadan
// olib taşlansa öçadi. list - bazadagi eʼlon qilingan indekslar ("nom ON jadval (ustunlar)", tartiblangan).
func RunSectionIndexContract(t *testing.T, e IndexBackend, plain, indexed *metadata.SchemaRegistry, list func() []string) {
	t.Helper()
	want := "dix_document_sale_buyer_date document_sale(buyer, date); dix_document_sale_rows_item document_sale_rows(item)"
	for i := range 2 {
		if problems, err := e.SyncIndexes(context.Background(), indexed, false); err != nil || len(problems) != 0 {
			t.Fatalf("%d: %v %v", i, problems, err)
		}
		if got := strings.Join(list(), "; "); got != want {
			t.Fatalf("%d: indekslar: %s", i, got)
		}
	}
	if _, err := e.SyncIndexes(context.Background(), plain, true); err != nil || len(list()) != 2 {
		t.Fatalf("keepExtra: %v %v", list(), err)
	}
	if _, err := e.SyncIndexes(context.Background(), plain, false); err != nil || len(list()) != 0 {
		t.Fatalf("olib taşlangaç: %v %v", list(), err)
	}
}
