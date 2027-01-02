package postgres

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// lazyCalls - birinçi murojaatda jadval yaratadigan çaqiruvlar.
func lazyCalls(e *Engine) map[string]func(context.Context) error {
	return map[string]func(context.Context) error{
		"irmoq_events":        func(ctx context.Context) error { return e.AppendEvent(ctx, storage.ObjectEvent{Kind: "document"}) },
		"irmoq_idempotency":   func(ctx context.Context) error { _, err := e.GetIdempotency(ctx, "a", "b"); return err },
		"irmoq_attachments":   func(ctx context.Context) error { return e.EnsureAttachments(ctx) },
		storage.ChangesTable:  func(ctx context.Context) error { _, err := e.ChangesAfter(ctx, 0, 1); return err },
		storage.VersionsTable: func(ctx context.Context) error { return e.ensureVersions(ctx) },
	}
}

// Birinçi sörov uzilgan bölsa, jadval keyingi sörovda yaratiladi: avval xato dastur qayta oçilguniça eslab qolinardi.
func TestLazyTable_FirstCallCancelled(t *testing.T) {
	db := testDB(t)
	e := NewEngine(db)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	for table, call := range lazyCalls(e) {
		if _, err := db.Exec("DROP TABLE IF EXISTS " + table); err != nil {
			t.Fatal(err)
		}
		if call(gone) == nil {
			t.Errorf("%s: uzilgan sörov xatosiz", table)
		}
		if err := call(t.Context()); err != nil {
			t.Errorf("%s: %v", table, err)
		}
	}
}

// Bir bazaga ulangan bir neça server jadvalni birinçi marta bir vaqtda sörasa, heç biri xato olmaydi.
func TestLazyTable_ManyServers(t *testing.T) {
	db := testDB(t)
	for round := range 15 {
		for table := range lazyCalls(nil) {
			if _, err := db.Exec("DROP TABLE IF EXISTS " + table); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			start := make(chan struct{})
			for range 6 {
				call := lazyCalls(NewEngine(db))[table]
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					if err := call(t.Context()); err != nil {
						t.Errorf("%d-uriniş, %s: %v", round, table, err)
					}
				}()
			}
			close(start)
			wg.Wait()
		}
		if t.Failed() {
			return
		}
	}
}

// Jadval bor bölsa yangi server uni qulflamaydi: ketayotgan tranzaksiya hodisa yozib turganda ham darhol işlaydi.
func TestLazyTable_ExistingNotLocked(t *testing.T) {
	db := testDB(t)
	first := NewEngine(db)
	if err := first.EnsureEvents(t.Context()); err != nil {
		t.Fatal(err)
	}
	tx, err := first.BeginTx(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := tx.(storage.EventTx).AppendEvent(t.Context(), storage.ObjectEvent{Kind: "document"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := NewEngine(db).EnsureEvents(ctx); err != nil {
		t.Errorf("yangi server kutib qoldi: %v", err)
	}
}
