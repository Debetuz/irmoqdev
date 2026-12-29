package storage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Davr yopilishi (B57, 2026-12-01; 1C "Закрытие месяца"): `closes_period: true` hujjati uchun platforma qoidalari.

// SettingSequenceFrom — hujjatlar ketma-ketligi shu paytdan buzilgan (orqa sana bilan o'tkazilgan hujjat;
// RFC3339, bo'sh — buzilmagan). document.MarkSequence va Unpost qo'yadi, ketma-ketlikni tiklash tozalaydi.
const SettingSequenceFrom = "sequence_from"

// ErrSequenceBroken — davrni yopishdan oldin ketma-ketlik tiklanmagan.
var ErrSequenceBroken = errors.New("hujjatlar ketma-ketligi buzilgan")

// period_close:<hujjat id> - "kun|avvalgi sana"; period_close:day:<kun> - kunni yopgan ötkazilgan hujjatlar (dayClosers).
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
	ids, err := dayClosers(ctx, ss, day)
	if err != nil {
		return err
	}
	if err := setDayClosers(ctx, ss, day, append(without(ids, docID), docID)); err != nil {
		return err
	}
	return ss.SetSetting(ctx, SettingLockDate, day)
}

// dayClosers - kunni yopgan ötkazilgan hujjatlar, yopilgan tartibda. Odatda bitta: ikkinçisi administrator sanani oldinga
// surgandan keyin şu kunni qayta yopsa paydo böladi (O48).
func dayClosers(ctx context.Context, ss SettingsStore, day string) ([]string, error) {
	v, _, err := ss.Setting(ctx, periodClosePrefix+"day:"+day)
	if err != nil || v == "" {
		return nil, err
	}
	return strings.Split(v, ","), nil
}

func setDayClosers(ctx context.Context, ss SettingsStore, day string, ids []string) error {
	return ss.SetSetting(ctx, periodClosePrefix+"day:"+day, strings.Join(ids, ","))
}

func without(ids []string, id string) []string {
	return slices.DeleteFunc(ids, func(x string) bool { return x == id })
}

// LastCloser - kunni oxirgi bölib şu hujjat yopganmi: taqiqlaş sanasini faqat u qaytaradi. listed=false - röyxat yöq (kunni
// 0.63.5 dan oldingi versiya yopgan), javobni ClosersOf dan aniqlaş kerak.
func LastCloser(ctx context.Context, store any, docID, day string) (last, listed bool, err error) {
	ss, ok := store.(SettingsStore)
	if !ok {
		return false, false, nil
	}
	ids, err := dayClosers(ctx, ss, day)
	if err != nil || len(ids) == 0 {
		return false, false, err
	}
	return ids[len(ids)-1] == docID, true, nil
}

// ClosersOf - yopiliş yozuvi şu kunni körsatgan hujjatlar, tartibsiz. Eski versiya sanasi oldinga surilgan hujjatni bekor
// qilganda yozuvni qoldirardi: hujjat hali ötkazilganini çaqiruvçi tekşiradi.
func ClosersOf(ctx context.Context, r interface {
	Find(ctx context.Context, q Query) ([]Record, error)
}, day string) ([]string, error) {
	recs, err := r.Find(ctx, Query{Table: SettingsTable, Where: []Condition{{Column: "key", Op: OpContains, Value: periodClosePrefix}}})
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, rec := range recs {
		key, _ := rec.Fields["key"].(string)
		value, _ := rec.Fields["value"].(string)
		id, ok := strings.CutPrefix(key, periodClosePrefix)
		if ok && !strings.HasPrefix(id, "day:") && strings.HasPrefix(value, day+"|") {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// ForgetClosing - hujjat ötkazişdan çiqarildi: uning yopiliş yozuvi tozalanadi. Sanaga tegmaydi.
func ForgetClosing(ctx context.Context, store any, docID string) error {
	day, _, ok, err := ClosedPeriod(ctx, store, docID)
	if err != nil || !ok {
		return err
	}
	ss := store.(SettingsStore) // ClosedPeriod ok - sozlamalar bor
	ids, err := dayClosers(ctx, ss, day)
	if err != nil {
		return err
	}
	if err := setDayClosers(ctx, ss, day, without(ids, docID)); err != nil {
		return err
	}
	return ss.SetSetting(ctx, periodClosePrefix+docID, "")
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
	return ForgetClosing(ctx, store, docID)
}
