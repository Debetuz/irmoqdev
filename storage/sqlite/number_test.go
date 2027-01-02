package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Hujjat raqami (2026-09-17) — hisoblagich jadvali va Tx.NextNumber.
// storage/postgres/number_test.go bilan bir xil ssenariylar (u yerda server
// kerak, bu yerda yo'q).

func numberingSchemaFS(t *testing.T, numbering bool) *metadata.SchemaRegistry {
	t.Helper()
	doc := "kind: document\nname: Sale\nheader:\n  - name: customer\n    type: string\n    length: 50\n"
	if numbering {
		doc += "numbering:\n  prefix: \"SAL-\"\n  length: 4\n  period: year\n"
	}
	reg, err := metadata.LoadFS(fstest.MapFS{
		"documents/sale.yaml": &fstest.MapFile{Data: []byte(doc)},
	}, ".")
	if err != nil {
		t.Fatalf("sxema: %v", err)
	}
	return reg
}

func numberingEngine(t *testing.T, reg *metadata.SchemaRegistry) *Engine {
	t.Helper()
	e, err := Open(filepath.Join(testutil.TempDir(t), "num.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ddl, err := GenerateDDL(reg)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if err := ApplyDDL(context.Background(), e.DB(), ddl.Statements()); err != nil {
		t.Fatalf("ApplyDDL: %v", err)
	}
	return e
}

// Pay-as-you-go: raqamlash e'lon qilinmagan sxemada na `number` ustuni, na
// hisoblagich jadvali bo'ladi.
func TestSQLite_GenerateDDL_NumberingIsOptIn(t *testing.T) {
	without, err := GenerateDDL(numberingSchemaFS(t, false))
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	all := strings.Join(without.Statements(), "\n")
	if strings.Contains(all, "irmoq_doc_numbers") || strings.Contains(all, "number TEXT") {
		t.Errorf("raqamlashsiz sxemada raqam qoldiqlari bor:\n%s", all)
	}

	with, err := GenerateDDL(numberingSchemaFS(t, true))
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	all = strings.Join(with.Statements(), "\n")
	for _, want := range []string{
		"CREATE TABLE irmoq_doc_numbers (",
		"PRIMARY KEY (doc_type, period_key)",
		"number TEXT NOT NULL UNIQUE",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("DDL'da %q yo'q:\n%s", want, all)
		}
	}
}

func TestSQLite_NextNumber_Sequence(t *testing.T) {
	ctx := context.Background()
	e := numberingEngine(t, numberingSchemaFS(t, true))

	// Bir davr ichida 1, 2, 3; boshqa davr va boshqa hujjat turi — mustaqil.
	for i := int64(1); i <= 3; i++ {
		got := mustNextNumber(t, ctx, e, "Sale", "2026")
		if got != i {
			t.Fatalf("NextNumber = %d, %d kutilgandi", got, i)
		}
	}
	if got := mustNextNumber(t, ctx, e, "Sale", "2027"); got != 1 {
		t.Errorf("yangi davr 1'dan boshlanishi kerak edi: %d", got)
	}
	if got := mustNextNumber(t, ctx, e, "Receipt", "2026"); got != 1 {
		t.Errorf("boshqa hujjat turi mustaqil bo'lishi kerak edi: %d", got)
	}
	if got := mustNextNumber(t, ctx, e, "Sale", "2026"); got != 4 {
		t.Errorf("birinchi davr davom etishi kerak edi: %d", got)
	}
}

// Rollback raqamni "sarflamaydi": bekor qilingan tranzaksiyada olingan raqam
// keyingi hujjatga beriladi.
func TestSQLite_NextNumber_RollbackReleasesNumber(t *testing.T) {
	ctx := context.Background()
	e := numberingEngine(t, numberingSchemaFS(t, true))

	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	if n, err := tx.NextNumber(ctx, "Sale", "2026"); err != nil || n != 1 {
		t.Fatalf("NextNumber = %d, %v", n, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if got := mustNextNumber(t, ctx, e, "Sale", "2026"); got != 1 {
		t.Errorf("Rollback'dan keyin yana 1 kutilgandi: %d", got)
	}
}

// Raqamning unikalligi — hisoblagichdan MUSTAQIL, baza darajasida.
func TestSQLite_DocumentNumber_UniqueConstraint(t *testing.T) {
	ctx := context.Background()
	reg := numberingSchemaFS(t, true)
	e := numberingEngine(t, reg)

	rec := func(id string) storage.Record {
		return storage.Record{
			Table:  DocumentTable("Sale"),
			ID:     id,
			Fields: map[string]any{"customer": "A", "number": "SAL-2026-0001"},
		}
	}
	if err := e.Insert(ctx, rec("11111111-1111-4111-8111-111111111111")); err != nil {
		t.Fatalf("birinchi Insert: %v", err)
	}
	err := e.Insert(ctx, rec("22222222-2222-4222-8222-222222222222"))
	if !errors.Is(err, storage.ErrDuplicate) {
		t.Fatalf("takroriy raqam ErrDuplicate berishi kerak edi: %v", err)
	}
}

func mustNextNumber(t *testing.T, ctx context.Context, e *Engine, docType, periodKey string) int64 {
	t.Helper()
	tx, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	n, err := tx.NextNumber(ctx, docType, periodKey)
	if err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("NextNumber: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	return n
}

// RaiseNumber hisoblagiçni kötaradi, lekin pasaytirmaydi; qatori yöq davrda yaratadi.
func TestSQLite_RaiseNumber(t *testing.T) {
	ctx := context.Background()
	e := numberingEngine(t, numberingSchemaFS(t, true))
	in := func(fn func(tx storage.Tx) error) {
		t.Helper()
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := fn(tx); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		period     string
		last, want int64
	}{{"2026", 7, 8}, {"2026", 3, 9}, {"2027", 1, 2}} {
		in(func(tx storage.Tx) error { return tx.(storage.NumberRaiser).RaiseNumber(ctx, "Sale", c.period, c.last) })
		in(func(tx storage.Tx) error {
			n, err := tx.NextNumber(ctx, "Sale", c.period)
			if err == nil && n != c.want {
				t.Errorf("%s, %d dan keyin: %d, kutilgan %d", c.period, c.last, n, c.want)
			}
			return err
		})
	}
}
