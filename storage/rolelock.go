package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Rol taqiq sanasi (0.59, Е7; 1C "Даты запрета изменения" foydalanuvçi guruhi böyiça). Umumiy sana (LockDate) hammaga
// tegişli, rol sanasi uning ustiga qöşiladi: qaysi biri keyinroq bölsa, öşa işlaydi - rol umumiy taqiqni hech qaçon
// yumşatmaydi. Bir neça roldan sanasi BORLARI hisobga olinadi va eng yumşog'i tanlanadi; sanasi yöq rol hech narsa
// demaydi (aks holda operatorga yordamçi rol berilsa taqiq yöqolardi).
//
// Kim işlayotgani ctx'da keladi (WithLockRoles): CheckPeriodLock çaqiriladigan har joyda - ötkaziş, bekor qiliş,
// davriy registr, import, skript - taqiq özi işlaydi. Tizim işlari (reglament, almaşuv, umumiy qayta ötkaziş) rolsiz.

// SettingRoleLocks - rol nomi -> LockRule (JSON), irmoq_settings'da.
const SettingRoleLocks = "lock_date_roles"

const (
	LockByDate  = "date"  // belgilangan kun
	LockByDays  = "days"  // N kun oldingi kun: 1 - keçagi kun yopiq, bugun oçiq
	LockByMonth = "month" // ötgan oy oxiri; N - oyning dastlabki N kunida undan oldingi oy oxiri (oyni yopişga muhlat)
)

const (
	lockMaxDays  = 366
	lockMaxGrace = 28
)

// LockRule - bitta rolning taqiq qoidasi. Surilib boradigan turlari har kuni qölda özgartirilmaydi.
type LockRule struct {
	Kind string `json:"kind"`
	Date string `json:"date,omitempty"` // YYYY-MM-DD, faqat LockByDate
	N    int    `json:"n,omitempty"`
}

func (r LockRule) Validate() error {
	switch r.Kind {
	case LockByDate:
		if _, err := time.Parse("2006-01-02", r.Date); err != nil {
			return fmt.Errorf("\"date\" YYYY-MM-DD körinişida bölişi kerak, olingani: %q", r.Date)
		}
		if r.N != 0 {
			return fmt.Errorf("%q uçun \"n\" berilmaydi", r.Kind)
		}
		return nil
	case LockByDays:
		if r.N < 1 || r.N > lockMaxDays {
			return fmt.Errorf("\"n\" 1 dan %d gaça bölişi kerak, olingani: %d", lockMaxDays, r.N)
		}
	case LockByMonth:
		if r.N < 0 || r.N > lockMaxGrace {
			return fmt.Errorf("\"n\" 0 dan %d gaça bölişi kerak, olingani: %d", lockMaxGrace, r.N)
		}
	default:
		return fmt.Errorf("notögri tur %q: date, days yoki month", r.Kind)
	}
	if r.Date != "" {
		return fmt.Errorf("%q uçun \"date\" berilmaydi", r.Kind)
	}
	return nil
}

// Until - now kuni şu qoida böyiça qaysi kungaça (u ham) yopiq; "devor soati", UTC yarim tun.
func (r LockRule) Until(now time.Time) (time.Time, error) {
	if err := r.Validate(); err != nil {
		return time.Time{}, err
	}
	y, m, d := now.Date()
	switch r.Kind {
	case LockByDays:
		return time.Date(y, m, d-r.N, 0, 0, 0, 0, time.UTC), nil
	case LockByMonth:
		if d <= r.N {
			m--
		}
		return time.Date(y, m, 0, 0, 0, 0, 0, time.UTC), nil
	}
	return time.Parse("2006-01-02", r.Date)
}

// RoleLocks - saqlangan qoidalar (yöq bölsa böş xarita).
func RoleLocks(ctx context.Context, store any) (map[string]LockRule, error) {
	out := map[string]LockRule{}
	ss, ok := store.(SettingsStore)
	if !ok {
		return out, nil
	}
	v, ok, err := ss.Setting(ctx, SettingRoleLocks)
	if err != nil || !ok || v == "" {
		return out, err
	}
	if err := json.Unmarshal([]byte(v), &out); err != nil {
		return nil, fmt.Errorf("rol taqiq sanalari notögri saqlangan: %w", err)
	}
	return out, nil
}

// SetRoleLocks - barça qoidalarni almaştiradi.
func SetRoleLocks(ctx context.Context, ss SettingsStore, rules map[string]LockRule) error {
	v := ""
	if len(rules) > 0 {
		b, err := json.Marshal(rules)
		if err != nil {
			return err
		}
		v = string(b)
	}
	return ss.SetSetting(ctx, SettingRoleLocks, v)
}

type lockRolesKey struct{}

type lockRoles struct {
	names []string
	now   func() time.Time
}

// WithLockRoles - ctx'dagi amallarni şu rollardagi foydalanuvçi bajaradi. Administrator uçun çaqirilmaydi.
func WithLockRoles(ctx context.Context, roles []string, now func() time.Time) context.Context {
	if len(roles) == 0 {
		return ctx
	}
	return context.WithValue(ctx, lockRolesKey{}, lockRoles{names: roles, now: now})
}

// roleLock - ctx'dagi foydalanuvçining rol sanasi (ok=false - yöq).
func roleLock(ctx context.Context, store any) (lock time.Time, role string, ok bool, err error) {
	who, has := ctx.Value(lockRolesKey{}).(lockRoles)
	if !has {
		return time.Time{}, "", false, nil
	}
	rules, err := RoleLocks(ctx, store)
	if err != nil || len(rules) == 0 {
		return time.Time{}, "", false, err
	}
	now := who.now()
	for _, name := range who.names {
		rule, has := rules[name]
		if !has {
			continue
		}
		d, err := rule.Until(now)
		if err != nil {
			return time.Time{}, "", false, fmt.Errorf("Role.%s taqiq sanasi notögri saqlangan: %w", name, err)
		}
		if !ok || d.Before(lock) {
			lock, role, ok = d, name, true
		}
	}
	return lock, role, ok, nil
}

// CheckRoleLock - faqat rol sanasi: davr yopuvçi hujjatni bekor qilişda umumiy sana tekşirilmaydi (u şu hujjatniki).
func CheckRoleLock(ctx context.Context, store any, period time.Time) error {
	lock, role, ok, err := roleLock(ctx, store)
	if err != nil || !ok {
		return err
	}
	return lockedBy(period, lock, role)
}

// lockedBy - period kuni lock'dan keyin bölmasa PeriodLockedError; role böş - umumiy sana.
func lockedBy(period, lock time.Time, role string) error {
	period = period.UTC() // bazada saqlanadigan kun (mintaqa surilişi bilan kelgan qiymat yopilgan davrga tuşmasin)
	day := time.Date(period.Year(), period.Month(), period.Day(), 0, 0, 0, 0, time.UTC)
	if day.After(lock) {
		return nil
	}
	whose := "taqiqlash sanasi"
	if role != "" {
		whose = fmt.Sprintf("Role.%s taqiqlash sanasi", role)
	}
	return &PeriodLockedError{Doc: day, Lock: lock, Role: role,
		Err: fmt.Errorf("%w: hujjat sanasi %s, %s %s - bu davrdagi hujjatlarni o'zgartirib bo'lmaydi",
			ErrPeriodLocked, day.Format("02.01.2006"), whose, lock.Format("02.01.2006"))}
}
