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

// Ötkaziş bekor qilinganda yuborilayotgan xabar ham bekor böladi (O141): aks holda urinişi yiqilgan yoki dasturi töxtagan xabar
// navbatga qaytib, endi ötkazilmagan hujjat haqida yuborilardi. Yetib borgan bölsa - "sent" deb yoziladi.
func TestSQLite_OutboxCancelForSending(t *testing.T) {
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
	inTx := func(fn func(storage.OutboxTx) error) {
		t.Helper()
		tx, err := e.BeginTx(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := fn(tx.(storage.OutboxTx)); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	inTx(func(tx storage.OutboxTx) error {
		var msgs []storage.OutboxMessage
		for _, id := range []string{"retry", "sent", "crash"} {
			msgs = append(msgs, storage.OutboxMessage{ID: id, Endpoint: "e", Method: "POST", RecorderType: "D", RecorderID: "d1", NextAt: now, CreatedAt: now})
		}
		_, err := tx.PutOutbox(ctx, msgs)
		return err
	})
	if got, err := e.ClaimOutbox(ctx, now, 10, time.Minute); err != nil || len(got) != 3 {
		t.Fatalf("claim: %v %v", got, err)
	}
	inTx(func(tx storage.OutboxTx) error {
		n, err := tx.CancelOutboxFor(ctx, "D", "d1")
		if n != 3 {
			t.Errorf("bekor qilindi: %d, kutilgan 3", n)
		}
		return err
	})
	if err := e.FinishOutbox(ctx, "retry", storage.OutboxResult{Status: storage.OutboxPending, NextAt: now, At: now, Error: "HTTP 500"}); err != nil {
		t.Fatal(err)
	}
	if err := e.FinishOutbox(ctx, "sent", storage.OutboxResult{Status: storage.OutboxSent, NextAt: now, At: now}); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.ClaimOutbox(ctx, now.Add(time.Hour), 10, time.Minute); len(got) != 0 {
		t.Errorf("bekor qilingan xabar qayta olindi: %v", got)
	}
	for id, want := range map[string]string{"retry": storage.OutboxCanceled, "crash": storage.OutboxCanceled, "sent": storage.OutboxSent} {
		if m, err := e.GetOutbox(ctx, id); err != nil || m.Status != want {
			t.Errorf("%s: %+v %v, kutilgan %s", id, m, err, want)
		}
	}

	// Hujjat xabari yuborilayotganda bekor qilinib, darhol qayta ötkazildi: şu kalitli xabar yölda, ikkinçisi ketmaydi.
	keyed := func(id string, at time.Time) (n int) {
		inTx(func(tx storage.OutboxTx) (err error) {
			n, err = tx.PutOutbox(ctx, []storage.OutboxMessage{{ID: id, Endpoint: "e", Method: "POST", Key: "k", RecorderType: "D", RecorderID: "d2", NextAt: at, CreatedAt: at}})
			return err
		})
		return n
	}
	cancel := func() {
		inTx(func(tx storage.OutboxTx) error { _, err := tx.CancelOutboxFor(ctx, "D", "d2"); return err })
	}
	keyed("k1", now)
	if got, err := e.ClaimOutbox(ctx, now, 10, time.Minute); err != nil || len(got) != 1 {
		t.Fatalf("claim: %v %v", got, err)
	}
	cancel()
	if n := keyed("k2", now.Add(time.Second)); n != 0 {
		t.Errorf("yuborilayotgan xabarning ikkinçi nusxasi navbatga tuşdi")
	}
	// Yölda qolgani yana oddiy xabar: yiqilsa qayta uriniladi.
	if err := e.FinishOutbox(ctx, "k1", storage.OutboxResult{Status: storage.OutboxPending, NextAt: now, At: now, Error: "HTTP 500"}); err != nil {
		t.Fatal(err)
	}
	if got, err := e.ClaimOutbox(ctx, now.Add(2*time.Second), 10, time.Minute); err != nil || len(got) != 1 || got[0].ID != "k1" {
		t.Fatalf("qayta uriniş: %v %v", got, err)
	}
	// Dastur yuborayotganda öçgan (ijara tugagan): bekor qilingani tirilmaydi, yangi matnli xabar navbatga tuşadi.
	cancel()
	if n := keyed("k3", now.Add(time.Hour)); n != 1 {
		t.Errorf("ijara tugagaç yangi xabar yozilmadi")
	}
}
