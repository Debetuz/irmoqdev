package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage"
)

// Hujjat raqami (2026-09-17) — storage/sqlite/number_test.go bilan bir xil
// ssenariylar, ustiga PostgreSQL'ga xos qism: parallel ikki tranzaksiya bir
// xil raqam OLMAYDI (hisoblagich qatori qulflanadi).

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

func TestGenerateDDL_NumberingIsOptIn(t *testing.T) {
	without, err := GenerateDDL(numberingSchemaFS(t, false))
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if all := strings.Join(without.Statements(), "\n"); strings.Contains(all, "irmoq_doc_numbers") || strings.Contains(all, "number VARCHAR") {
		t.Errorf("raqamlashsiz sxemada raqam qoldiqlari bor:\n%s", all)
	}

	with, err := GenerateDDL(numberingSchemaFS(t, true))
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	all := strings.Join(with.Statements(), "\n")
	for _, want := range []string{
		"CREATE TABLE irmoq_doc_numbers (",
		"PRIMARY KEY (doc_type, period_key)",
		// prefix(4) + "2026-"(5) + length(4) = 13
		"number VARCHAR(13) NOT NULL UNIQUE",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("DDL'da %q yo'q:\n%s", want, all)
		}
	}
}

func TestIntegration_NextNumber_Sequence(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	reg := numberingSchemaFS(t, true)
	freshSchema(t, db, reg)
	e := NewEngine(db)

	next := func(docType, period string) int64 {
		t.Helper()
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx: %v", err)
		}
		n, err := tx.NextNumber(ctx, docType, period)
		if err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("NextNumber: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("Commit: %v", err)
		}
		return n
	}

	for i := int64(1); i <= 3; i++ {
		if got := next("Sale", "2026"); got != i {
			t.Fatalf("NextNumber = %d, %d kutilgandi", got, i)
		}
	}
	if got := next("Sale", "2027"); got != 1 {
		t.Errorf("yangi davr 1'dan boshlanishi kerak: %d", got)
	}
	if got := next("Receipt", "2026"); got != 1 {
		t.Errorf("boshqa hujjat turi mustaqil: %d", got)
	}
	if got := next("Sale", "2026"); got != 4 {
		t.Errorf("birinchi davr davom etishi kerak: %d", got)
	}
}

// Parallel ikki tranzaksiya: ikkinchisi birinchisi tugaguncha KUTADI va
// keyingi raqamni oladi — ikkalasi bir xil raqam olmaydi.
func TestIntegration_NextNumber_ConcurrentTransactionsSerialize(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	freshSchema(t, db, numberingSchemaFS(t, true))
	e := NewEngine(db)

	tx1, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatalf("BeginTx 1: %v", err)
	}
	n1, err := tx1.NextNumber(ctx, "Sale", "2026")
	if err != nil {
		t.Fatalf("NextNumber 1: %v", err)
	}

	type res struct {
		n   int64
		err error
	}
	done := make(chan res, 1)
	go func() {
		tx2, err := e.BeginTx(ctx)
		if err != nil {
			done <- res{err: err}
			return
		}
		n, err := tx2.NextNumber(ctx, "Sale", "2026") // tx1 tugaguncha bloklanadi
		if err != nil {
			_ = tx2.Rollback(ctx)
			done <- res{err: err}
			return
		}
		done <- res{n: n, err: tx2.Commit(ctx)}
	}()

	// Ikkinchi tranzaksiya haqiqatan KUTAYOTGANINI tekshiramiz: tx1 hali
	// ochiq ekan, natija kelmasligi kerak.
	select {
	case r := <-done:
		t.Fatalf("ikkinchi tranzaksiya kutmasdan %d raqamini oldi (err=%v)", r.n, r.err)
	case <-time.After(300 * time.Millisecond):
	}

	if err := tx1.Commit(ctx); err != nil {
		t.Fatalf("Commit 1: %v", err)
	}
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("ikkinchi tranzaksiya: %v", r.err)
		}
		if n1 != 1 || r.n != 2 {
			t.Errorf("raqamlar = %d va %d, 1 va 2 kutilgandi", n1, r.n)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ikkinchi tranzaksiya tx1 Commit'idan keyin ham tugamadi")
	}
}

func TestIntegration_DocumentNumber_UniqueConstraint(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	freshSchema(t, db, numberingSchemaFS(t, true))
	e := NewEngine(db)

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
	if err := e.Insert(ctx, rec("22222222-2222-4222-8222-222222222222")); !errors.Is(err, storage.ErrDuplicate) {
		t.Fatalf("takroriy raqam ErrDuplicate berishi kerak edi: %v", err)
	}
}

// RaiseNumber hisoblagiçni kötaradi, lekin pasaytirmaydi; qatori yöq davrda yaratadi.
func TestIntegration_RaiseNumber(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	freshSchema(t, db, numberingSchemaFS(t, true))
	e := NewEngine(db)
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
