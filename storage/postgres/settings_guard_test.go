package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Tekşiruv №9 (2026-12-20): ötkaziş tranzaksiyasi taqiqlaş sanasini umumiy qulf bilan öqiganda, sanani yozuvçi
// (Engine.SetSetting) şu tranzaksiya tugagunça kutadi; boşqa sozlama esa kutmaydi.
func TestIntegration_SettingsGuard_BlocksLockDateWriter(t *testing.T) {
	db := testDB(t)
	reg := mustLoadIntegrationSchema(t)
	freshSchema(t, db, reg)
	e := NewEngine(db)
	ctx := context.Background()

	tx1, err := e.BeginTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx1.Rollback(ctx) }()
	if err := storage.GuardSettings(ctx, tx1, false); err != nil {
		t.Fatal(err)
	}

	// Qulflanmaydigan sozlama darhol yoziladi.
	other := make(chan error, 1)
	go func() { other <- e.SetSetting(ctx, "ui_note", "x") }()
	select {
	case err := <-other:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("oddiy sozlama kutib qoldi")
	}

	done := make(chan error, 1)
	go func() { done <- e.SetSetting(ctx, storage.SettingLockDate, "2026-03-31") }()
	select {
	case err := <-done:
		t.Fatalf("taqiqlaş sanasi tranzaksiya oçiq turganda yozilmasligi kerak edi: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	// Tranzaksiya içida sana hali eski (böş).
	if _, ok, err := storage.LockDate(ctx, tx1); err != nil || ok {
		t.Fatalf("tranzaksiya içida sana: ok=%v err=%v", ok, err)
	}
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("tranzaksiya tugagaç ham taqiqlaş sanasi yozilmadi")
	}
	if v, ok, err := e.Setting(ctx, storage.SettingLockDate); err != nil || !ok || v != "2026-03-31" {
		t.Fatalf("sana: %q %v %v", v, ok, err)
	}

	// Ikki davr yopuvçi (yolg'iz qulf bilan) bir-birini kutadi, tirab qolmaydi.
	a, _ := e.BeginTx(ctx)
	defer func() { _ = a.Rollback(ctx) }()
	if err := storage.GuardSettings(ctx, a, true); err != nil {
		t.Fatal(err)
	}
	second := make(chan error, 1)
	go func() {
		b, err := e.BeginTx(ctx)
		if err != nil {
			second <- err
			return
		}
		defer func() { _ = b.Rollback(ctx) }()
		if err := storage.GuardSettings(ctx, b, true); err != nil {
			second <- err
			return
		}
		if err := b.(storage.SettingsStore).SetSetting(ctx, storage.SettingLockDate, "2026-05-31"); err != nil {
			second <- err
			return
		}
		second <- b.Commit(ctx)
	}()
	select {
	case err := <-second:
		t.Fatalf("ikkinçi yopuvçi kutişi kerak edi: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := a.(storage.SettingsStore).SetSetting(ctx, storage.SettingLockDate, "2026-04-30"); err != nil {
		t.Fatal(err)
	}
	if err := a.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-second:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ikkinçi yopuvçi tugamadi")
	}
}
