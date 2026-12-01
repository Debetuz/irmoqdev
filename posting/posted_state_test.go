package posting

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Hujjat holati (2026-09-14): o'tkazilgan hujjat qayta Post qilinmaydi,
// posted=true yozuvi o'qilgan version bilan (optimistic concurrency).

func postedStateInput(t *testing.T) Input {
	t.Helper()
	reg := testSchema(t)
	return Input{
		Document:   testDocument(t, reg, saleScript),
		DocumentID: "doc-1",
		Period:     time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC),
		Sections: map[string][]map[string]interface{}{
			"rows": {{"item": "item-1", "warehouse": "wh-1", "qty": "1"}},
		},
	}
}

func TestPost_AlreadyPosted_RejectedBeforeScript(t *testing.T) {
	reg := testSchema(t)
	in := postedStateInput(t)
	store := newFakeStore()
	store.docPosted = true
	engine := newCountingEngine()

	_, err := Post(context.Background(), reg, store, engine, in)
	if !errors.Is(err, ErrAlreadyPosted) {
		t.Fatalf("ErrAlreadyPosted kutilgandi, olingan: %v", err)
	}
	if engine.calls != 0 {
		t.Errorf("o'tkazilgan hujjat uchun skript ishga tushmasligi kerak edi (calls=%d)", engine.calls)
	}
	if len(store.committed) != 0 || len(store.updateCalls) != 0 {
		t.Errorf("hech narsa yozilmasligi kerak edi: committed=%v updates=%v", store.committed, store.updateCalls)
	}
}

func TestPost_PostedFlagUsesReadVersion(t *testing.T) {
	reg := testSchema(t)
	in := postedStateInput(t)
	store := newFakeStore()

	if _, err := Post(context.Background(), reg, store, newCountingEngine(), in); err != nil {
		t.Fatalf("Post: %v", err)
	}
	if len(store.updateCalls) != 1 || store.updateCalls[0].ExpectVersion != 1 {
		t.Fatalf("posted=true yozuvi o'qilgan version (1) bilan bo'lishi kerak edi: %+v", store.updateCalls)
	}
}

// O'chirishga belgilangan hujjat (2026-09-18) o'tkazilmaydi: skript ham
// ishga tushmaydi, hech narsa yozilmaydi.
func TestPost_MarkedForDeletion_RejectedBeforeScript(t *testing.T) {
	reg := testSchema(t)
	in := postedStateInput(t)
	store := newFakeStore()
	store.docDeleted = true
	engine := newCountingEngine()

	_, err := Post(context.Background(), reg, store, engine, in)
	if !errors.Is(err, ErrMarkedForDeletion) {
		t.Fatalf("ErrMarkedForDeletion kutilgandi, olingan: %v", err)
	}
	if engine.calls != 0 || len(store.committed) != 0 || len(store.updateCalls) != 0 {
		t.Errorf("hech narsa bajarilmasligi kerak edi: calls=%d committed=%v updates=%v", engine.calls, store.committed, store.updateCalls)
	}
}
