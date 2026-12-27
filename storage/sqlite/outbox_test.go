package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/internal/testutil"
	"github.com/Debetuz/irmoqdev/storage"
)

// Outbox (2026-12-07): navbatdan olish vaqtga qarab, ijara (lease) muddati o'tgan "sending" qayta olinadi,
// kalit bo'yicha takrorlanmaslik, bekor qilingan xabar natijasi yozilmaydi.
func TestSQLite_OutboxClaim(t *testing.T) {
	ctx := context.Background()
	e, err := Open(filepath.Join(testutil.TempDir(t), "o.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.EnsureOutbox(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	put := func(msgs ...storage.OutboxMessage) int {
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		n, err := tx.(storage.OutboxTx).PutOutbox(ctx, msgs)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return n
	}
	msg := func(id, key string, at time.Time) storage.OutboxMessage {
		return storage.OutboxMessage{ID: id, Endpoint: "e", Method: "POST", Key: key, RecorderType: "D", RecorderID: "d1", NextAt: at, CreatedAt: now}
	}
	if n := put(msg("a", "k", now), msg("b", "", now.Add(time.Hour))); n != 2 {
		t.Fatalf("put = %d", n)
	}
	if n := put(msg("c", "k", now)); n != 0 {
		t.Fatalf("kalit takrorlandi: %d", n)
	}
	got, err := e.ClaimOutbox(ctx, now, 10, time.Minute)
	if err != nil || len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("claim: %v %v", got, err)
	}
	if again, _ := e.ClaimOutbox(ctx, now, 10, time.Minute); len(again) != 0 {
		t.Fatalf("olingan xabar qayta olindi: %v", again)
	}
	// Ijara tugadi (jarayon to'xtagan) - qayta olinadi.
	if again, _ := e.ClaimOutbox(ctx, now.Add(2*time.Minute), 10, time.Minute); len(again) != 1 || again[0].ID != "a" {
		t.Fatalf("ijara: %v", again)
	}
	if err := e.FinishOutbox(ctx, "a", storage.OutboxResult{Status: storage.OutboxSent, NextAt: now, At: now}); err != nil {
		t.Fatal(err)
	}
	// Yuborilgandan keyin ham shu kalit bilan yangi xabar qo'yilmaydi.
	if n := put(msg("d", "k", now)); n != 0 {
		t.Fatalf("yuborilgan kalit takrorlandi: %d", n)
	}
	// Expedite - kelajakdagi "b" hozirga suriladi.
	if n, err := e.ExpediteOutbox(ctx, "", now); err != nil || n != 1 {
		t.Fatalf("expedite: %d %v", n, err)
	}
	got, _ = e.ClaimOutbox(ctx, now, 10, time.Minute)
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("expedite claim: %v", got)
	}
	// Bekor qilish yuborilayotgan (sending) xabarda - xato; tugatilganda natija yoziladi.
	if err := e.CancelOutbox(ctx, "b"); err == nil {
		t.Fatal("sending xabar bekor qilindi")
	}
	m, err := e.GetOutbox(ctx, "a")
	if err != nil || m.Status != storage.OutboxSent || m.Attempts != 1 || m.SentAt == nil {
		t.Fatalf("a: %+v %v", m, err)
	}
}
