package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Davr yopilishi (B57, 2026-12-01; 1C "Закрытие месяца"): `closes_period: true` hujjati uchun platforma qoidalari.

// SettingSequenceFrom — hujjatlar ketma-ketligi shu paytdan buzilgan (orqa sana bilan o'tkazilgan hujjat;
// RFC3339, bo'sh — buzilmagan). document.MarkSequence va Unpost qo'yadi, ketma-ketlikni tiklash tozalaydi.
const SettingSequenceFrom = "sequence_from"

// ErrSequenceBroken — davrni yopishdan oldin ketma-ketlik tiklanmagan.
var ErrSequenceBroken = errors.New("hujjatlar ketma-ketligi buzilgan")

const periodClosePrefix = "period_close:"

// ClosedThrough - davr yopuvçi hujjat yopadigan oxirgi payt. Taqiqlaş sanasi butun kunni yopadi, şuning uçun hujjat soat
// 10:00 da bölsa ham skript öqişi, ketma-ketlik va qayta tekşiruv (posting/closecheck.go) şu paytgaça oladi. Mikrosoniya -
// PostgreSQL aniqligi: nanosoniya bilan qiymat keyingi kunga yaxlitlanardi.
func ClosedThrough(period time.Time) time.Time {
	y, m, d := period.UTC().Date()
	return time.Date(y, m, d, 23, 59, 59, 999999000, time.UTC)
}

// CheckSequence — ketma-ketlik `period` kunining oxirigaça buzilgan bo'lsa ErrSequenceBroken.
func CheckSequence(ctx context.Context, store any, period time.Time) error {
	ss, ok := store.(SettingsStore)
	if !ok {
		return nil
	}
	v, _, err := ss.Setting(ctx, SettingSequenceFrom)
	if err != nil || v == "" {
		return err
	}
	from, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return fmt.Errorf("ketma-ketlik belgisi noto'g'ri saqlangan (%q): %w", v, err)
	}
	if to := ClosedThrough(period); !from.After(to) {
		return &SequenceError{From: from.UTC(), To: to,
			Err: fmt.Errorf("%w: %s dan buzilgan - avval ketma-ketlikni tiklang, keyin davrni yoping", ErrSequenceBroken, from.UTC().Format("02.01.2006 15:04"))}
	}
	return nil
}

// ClosePeriod — davr yopuvchi hujjat o'tkazildi: taqiqlash sanasi period kuniga qo'yiladi, avvalgisi hujjat
// bo'yicha eslab qolinadi (ReopenPeriod qaytaradi).
func ClosePeriod(ctx context.Context, store any, docID string, period time.Time) error {
	ss, ok := store.(SettingsStore)
	if !ok {
		return fmt.Errorf("baza sozlamalarni saqlamaydi - davrni yopib bo'lmaydi")
	}
	prev, _, err := ss.Setting(ctx, SettingLockDate)
	if err != nil {
		return err
	}
	day := period.UTC().Format("2006-01-02")
	if err := ss.SetSetting(ctx, periodClosePrefix+docID, day+"|"+prev); err != nil {
		return err
	}
	return ss.SetSetting(ctx, SettingLockDate, day)
}

// ClosedPeriod — hujjat yopgan kun va undan oldingi taqiqlash sanasi (ok=false - hujjat davr yopmagan).
func ClosedPeriod(ctx context.Context, store any, docID string) (day, prev string, ok bool, err error) {
	ss, isSS := store.(SettingsStore)
	if !isSS {
		return "", "", false, nil
	}
	v, found, err := ss.Setting(ctx, periodClosePrefix+docID)
	if err != nil || !found || v == "" {
		return "", "", false, err
	}
	day, prev, _ = strings.Cut(v, "|")
	return day, prev, true, nil
}

// ReopenPeriod — davr yopuvchi hujjat o'tkazishdan chiqarildi: taqiqlash sanasi avvalgisiga qaytadi.
func ReopenPeriod(ctx context.Context, store any, docID, prev string) error {
	ss, ok := store.(SettingsStore)
	if !ok {
		return nil
	}
	if err := ss.SetSetting(ctx, SettingLockDate, prev); err != nil {
		return err
	}
	return ss.SetSetting(ctx, periodClosePrefix+docID, "")
}
