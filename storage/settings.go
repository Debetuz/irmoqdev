package storage

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Tizim sozlamalari (2026-12-01, B2): kalit -> matn, bazadagi `irmoq_settings` jadvalida
// (kerak bo'lganda yaratiladi — sxema DDL'i va versiyasi o'zgarmaydi). Ixtiyoriy interfeys:
// haqiqiy backend'lar (postgres, sqlite) tatbiq qiladi, test soxtalari esa shart emas.
type SettingsStore interface {
	Setting(ctx context.Context, key string) (string, bool, error)
	SetSetting(ctx context.Context, key, value string) error
}

// SettingsLister — barcha sozlamalar (transfer: SQLite -> PostgreSQL ko'chirishda).
type SettingsLister interface {
	AllSettings(ctx context.Context) (map[string]string, error)
}

// SettingLockDate — taqiqlash sanasi (1C "Дата запрета изменения"), qiymati "YYYY-MM-DD";
// bo'sh — taqiq yo'q. Shu kun ham taqiq ichida.
const SettingLockDate = "lock_date"

// ErrPeriodLocked — hujjat sanasi taqiqlash sanasidan keyin emas (davr yopilgan).
var ErrPeriodLocked = errors.New("davr yopilgan (taqiqlash sanasi)")

// LockDate — joriy taqiqlash sanasi (UTC yarim tun, "devor soati"); store SettingsStore
// bo'lmasa yoki sana berilmagan bo'lsa ok=false.
func LockDate(ctx context.Context, store any) (time.Time, bool, error) {
	ss, ok := store.(SettingsStore)
	if !ok {
		return time.Time{}, false, nil
	}
	v, ok, err := ss.Setting(ctx, SettingLockDate)
	if err != nil || !ok || v == "" {
		return time.Time{}, false, err
	}
	d, err := time.Parse("2006-01-02", v)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("taqiqlash sanasi noto'g'ri saqlangan (%q): %w", v, err)
	}
	return d, true, nil
}

// CheckPeriodLock — period ("devor soati") sanasi taqiqlash sanasidan keyin bo'lmasa
// ErrPeriodLocked (sabab matni bilan) qaytaradi.
func CheckPeriodLock(ctx context.Context, store any, period time.Time) error {
	lock, ok, err := LockDate(ctx, store)
	if err != nil || !ok {
		return err
	}
	day := time.Date(period.Year(), period.Month(), period.Day(), 0, 0, 0, 0, time.UTC)
	if !day.After(lock) {
		return fmt.Errorf("%w: hujjat sanasi %s, taqiqlash sanasi %s — bu davrdagi hujjatlarni o'zgartirib bo'lmaydi",
			ErrPeriodLocked, day.Format("02.01.2006"), lock.Format("02.01.2006"))
	}
	return nil
}
