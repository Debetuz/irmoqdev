package storage

// Sana arifmetikasi (2026-12-07, so'rov tili: BEGINOFPERIOD, ENDOFPERIOD, DATEADD, DATEDIFF; 1C НАЧАЛОПЕРИОДА,
// КОНЕЦПЕРИОДА, ДОБАВИТЬКДАТЕ, РАЗНОСТЬДАТ). Hisob UTC "devor soati"da. SQLite shu funksiyalarni Go orqali
// chaqiradi, PostgreSQL esa SQL bilan aynan shu natijani beradi (query/exec_datefn_test.go solishtiradi).
//
//	BEGINOFPERIOD(t, u)  - u: minute, hour, day, week (dushanba), month, quarter, halfyear, year
//	ENDOFPERIOD(t, u)    - keyingi davr boshi minus 1 soniya (1C kabi: 23:59:59)
//	DATEADD(t, u, n)     - u: second, minute, hour, day, week, month, quarter, year; oy qo'shishda oy oxiriga
//	                       qisiladi (31-yanvar + 1 oy = 28/29-fevral)
//	DATEDIFF(a, b, u)    - b - a: second/minute/hour - to'liq birliklar (nolga qarab qirqiladi);
//	                       day/week/month/quarter/year - kalendar chegaralari bo'yicha (ikkala sana davr boshiga)

import (
	"fmt"
	"time"
)

// PeriodUnits — BEGINOFPERIOD / ENDOFPERIOD birliklari.
var PeriodUnits = []string{"minute", "hour", "day", "week", "month", "quarter", "halfyear", "year"}

// AddUnits — DATEADD birliklari.
var AddUnits = []string{"second", "minute", "hour", "day", "week", "month", "quarter", "year"}

// DiffUnits — DATEDIFF birliklari.
var DiffUnits = []string{"second", "minute", "hour", "day", "week", "month", "quarter", "year"}

// BeginOfPeriod — davr boshi (UTC).
func BeginOfPeriod(t time.Time, unit string) (time.Time, error) {
	t = t.UTC()
	y, m, d := t.Date()
	switch unit {
	case "minute":
		return t.Truncate(time.Minute), nil
	case "hour":
		return t.Truncate(time.Hour), nil
	case "day":
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), nil
	case "week":
		wd := (int(t.Weekday()) + 6) % 7 // dushanba = 0
		return time.Date(y, m, d-wd, 0, 0, 0, 0, time.UTC), nil
	case "month":
		return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC), nil
	case "quarter":
		return time.Date(y, time.Month((int(m)-1)/3*3+1), 1, 0, 0, 0, 0, time.UTC), nil
	case "halfyear":
		return time.Date(y, time.Month((int(m)-1)/6*6+1), 1, 0, 0, 0, 0, time.UTC), nil
	case "year":
		return time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC), nil
	}
	return time.Time{}, fmt.Errorf("davr birligi %q noma'lum", unit)
}

// EndOfPeriod — davr oxiri: keyingi davr boshi minus 1 soniya.
func EndOfPeriod(t time.Time, unit string) (time.Time, error) {
	b, err := BeginOfPeriod(t, unit)
	if err != nil {
		return b, err
	}
	var next time.Time
	switch unit {
	case "minute":
		next = b.Add(time.Minute)
	case "hour":
		next = b.Add(time.Hour)
	case "day":
		next = b.AddDate(0, 0, 1)
	case "week":
		next = b.AddDate(0, 0, 7)
	case "month":
		next = b.AddDate(0, 1, 0)
	case "quarter":
		next = b.AddDate(0, 3, 0)
	case "halfyear":
		next = b.AddDate(0, 6, 0)
	case "year":
		next = b.AddDate(1, 0, 0)
	}
	return next.Add(-time.Second), nil
}

// addMonths — oy qo'shish, oy oxiriga qisib (PostgreSQL interval bilan bir xil).
func addMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	total := int(m) - 1 + n
	ny := y + total/12
	nm := total % 12
	if nm < 0 {
		nm += 12
		ny--
	}
	last := time.Date(ny, time.Month(nm+2), 0, 0, 0, 0, 0, time.UTC).Day()
	if d > last {
		d = last
	}
	h, mi, s := t.Clock()
	return time.Date(ny, time.Month(nm+1), d, h, mi, s, t.Nanosecond(), time.UTC)
}

// DateAdd — t ga n birlik qo'shadi (UTC).
func DateAdd(t time.Time, unit string, n int64) (time.Time, error) {
	t = t.UTC()
	const maxN = 1_000_000
	if n > maxN*1000 || n < -maxN*1000 {
		return time.Time{}, fmt.Errorf("DATEADD: qiymat juda katta (%d)", n)
	}
	switch unit {
	case "second":
		return t.Add(time.Duration(n) * time.Second), nil
	case "minute":
		return t.Add(time.Duration(n) * time.Minute), nil
	case "hour":
		return t.Add(time.Duration(n) * time.Hour), nil
	case "day":
		return t.AddDate(0, 0, int(n)), nil
	case "week":
		return t.AddDate(0, 0, int(n)*7), nil
	case "month":
		return addMonths(t, int(n)), nil
	case "quarter":
		return addMonths(t, int(n)*3), nil
	case "year":
		return addMonths(t, int(n)*12), nil
	}
	return time.Time{}, fmt.Errorf("DATEADD birligi %q noma'lum", unit)
}

// DateDiff — b - a tanlangan birlikda.
func DateDiff(a, b time.Time, unit string) (int64, error) {
	a, b = a.UTC(), b.UTC()
	switch unit {
	case "second":
		return int64(b.Sub(a) / time.Second), nil
	case "minute":
		return int64(b.Sub(a) / time.Minute), nil
	case "hour":
		return int64(b.Sub(a) / time.Hour), nil
	case "day", "week":
		da := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
		db := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
		days := int64(db.Sub(da).Hours()) / 24
		if unit == "week" {
			return days / 7, nil
		}
		return days, nil
	case "month":
		return int64((b.Year()*12 + int(b.Month())) - (a.Year()*12 + int(a.Month()))), nil
	case "quarter":
		return int64((b.Year()*4 + (int(b.Month())-1)/3) - (a.Year()*4 + (int(a.Month())-1)/3)), nil
	case "year":
		return int64(b.Year() - a.Year()), nil
	}
	return 0, fmt.Errorf("DATEDIFF birligi %q noma'lum", unit)
}
