package metadata

import "time"

// WallClock - hujjat sanasi va registr `period`i uchun "devor soati" (2026-12-06): t ning MAHALLIY kun va
// soati o'zgartirilmasdan UTC deb belgilanadi, soniyagacha (UI sanani shunday yuboradi va ko'rsatadi:
// "YYYY-MM-DDTHH:MM:SSZ", brauzer vaqt zonasi siljitmaydi). Hujjat sanasi berilmaganda joriy vaqt shu
// shaklda yoziladi.
func WallClock(t time.Time) time.Time {
	l := t.Local()
	return time.Date(l.Year(), l.Month(), l.Day(), l.Hour(), l.Minute(), l.Second(), 0, time.UTC)
}
