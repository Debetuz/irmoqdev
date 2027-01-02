package sqlite

import (
	"context"
	"testing"

	"github.com/Debetuz/irmoqdev/storage"
)

// lazyCalls - birinçi murojaatda jadval yaratadigan çaqiruvlar.
func lazyCalls(e *Engine) map[string]func(context.Context) error {
	return map[string]func(context.Context) error{
		"irmoq_events":        func(ctx context.Context) error { return e.AppendEvent(ctx, storage.ObjectEvent{Kind: "document"}) },
		"irmoq_idempotency":   func(ctx context.Context) error { _, err := e.GetIdempotency(ctx, "a", "b"); return err },
		"irmoq_attachments":   func(ctx context.Context) error { return e.ensureAttachments(ctx) },
		storage.ChangesTable:  func(ctx context.Context) error { _, err := e.ChangesAfter(ctx, 0, 1); return err },
		storage.VersionsTable: func(ctx context.Context) error { return e.ensureVersions(ctx) },
	}
}

// Birinçi sörov uzilgan bölsa, jadval keyingi sörovda yaratiladi: avval xato dastur qayta oçilguniça eslab qolinardi.
func TestLazyTable_FirstCallCancelled(t *testing.T) {
	e, _ := testEngine(t)
	db := e.db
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
