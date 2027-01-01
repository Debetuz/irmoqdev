package storage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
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

// SettingsTable - sozlamalar jadvali (ikkala backend'da bir xil).
const SettingsTable = "irmoq_settings"

// DropSetting - sozlama qatorini tranzaksiya içida öçiradi; vaqtinçalik yozuvlar uçun (odatda kalit böş qiymat bilan qoladi).
func DropSetting(ctx context.Context, tx Tx, key string) error {
	_, err := tx.DeleteWhere(ctx, SettingsTable, []Condition{{Column: "key", Op: OpEq, Value: key}})
	return err
}

// SettingRestored - baza `-restore` bilan zaxiradan tiklangan, almaşuv buni hali hisobga olmagan (api/exchange_restored.go).
const SettingRestored = "base_restored"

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

// CheckPeriodLock — period ("devor soati") sanasi taqiqlash sanasidan keyin bo'lmasa ErrPeriodLocked (sabab matni
// bilan) qaytaradi. Umumiy sana va ctx'dagi foydalanuvçining rol sanasidan (rolelock.go) keyinrog'i işlaydi.
func CheckPeriodLock(ctx context.Context, store any, period time.Time) error {
	lock, ok, err := LockDate(ctx, store)
	if err != nil {
		return err
	}
	rl, role, rok, err := roleLock(ctx, store)
	if err != nil {
		return err
	}
	switch {
	case rok && (!ok || rl.After(lock)):
		return lockedBy(period, rl, role)
	case ok:
		return lockedBy(period, lock, "")
	}
	return nil
}

// CheckRegistrationLock - hisob-kitob registri yozuvi uçun taqiqlaş sanasi (O40, O43): yozuv röyxatga olingan kunga
// (`registration_period`) tegişli, u esa hujjat sanasidan boşqa bölişi mumkin (skript beradi, qayta hisoblaş sörovda
// oladi). Şu kun yopilgan bölsa yozuv qöşilmaydi ham, öçirilmaydi ham. Bir neçta yozuvdan eng ertasi tekşiriladi: u oçiq
// bölsa keyingilari ham oçiq, minglab qatorli hujjat esa sanani bir marta öqiydi.
func CheckRegistrationLock(ctx context.Context, store any, registered ...time.Time) error {
	if len(registered) == 0 {
		return nil
	}
	err := CheckPeriodLock(ctx, store, slices.MinFunc(registered, time.Time.Compare))
	var pe *PeriodLockedError
	if !errors.As(err, &pe) {
		return err
	}
	return &PeriodLockedError{Entry: pe.Doc, Lock: pe.Lock, Role: pe.Role,
		Err: fmt.Errorf("%w: hisob-kitob registri yozuvi %s da röyxatga olinadi (registration_period), taqiqlaş sanasi %s",
			ErrPeriodLocked, pe.Doc.Format("02.01.2006"), pe.Lock.Format("02.01.2006"))}
}

// SettingsGuard - taqiqlaş sanasi va ketma-ketlik belgisini öqiş va yoziş orasidagi poygani yopadi (2026-12-20,
// tekşiruv №9). Ötkaziş va ötkazişdan çiqariş tranzaksiyasi bu sozlamalarni tranzaksiya içida UMUMIY qulf bilan
// qayta öqiydi, ularni yozuvçi esa (taqiqlaş sanasini qöyiş, davrni yopiş) YOLG'IZ qulf oladi - şunda "tekşirildi,
// keyin sana özgardi, keyin Commit" holati bölmaydi. PostgreSQL'da advisory lock; SQLite'da yozuvçi bitta, qulf kerak emas.
type SettingsGuard interface {
	GuardSettings(ctx context.Context, exclusive bool) error
}

// GuardSettings - store (odatda Tx) SettingsGuard bölsa qulf oladi; aks holda hech narsa qilmaydi. exclusive - şu
// tranzaksiya sozlamani özi ham yozadi (davrni yopiş yoki qayta oçiş): umumiy qulfni keyin yolg'izga kötariş ikki
// şunday tranzaksiyani bir-biriga tirab qöyardi (deadlock), şuning uçun yolg'iz qulf darhol olinadi.
func GuardSettings(ctx context.Context, store any, exclusive bool) error {
	if g, ok := store.(SettingsGuard); ok {
		return g.GuardSettings(ctx, exclusive)
	}
	return nil
}

// SettingsAdvisoryKey - PostgreSQL advisory lock kaliti (taqiqlaş sanasi va ketma-ketlik sozlamalari uçun).
const SettingsAdvisoryKey int64 = 0x49524d51_5345 // "IRMQSE"

// GuardedSetting - yozilişi ötkaziş bilan ketma-ketlaştiriladigan sozlama kalitimi.
func GuardedSetting(key string) bool {
	return key == SettingLockDate || key == SettingRoleLocks || key == SettingSequenceFrom || key == SettingSequenceKeys || strings.HasPrefix(key, periodClosePrefix)
}
