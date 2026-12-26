package metadata

import (
	"strings"
	"time"
)

// Boşqa kunga qöyilgan hujjatning soati (0.59, B4; 1C БП: sana qölda özgartirilsa 12:00:00). Formada kun almaştirilganda
// soat joriy daqiqada qolardi: orqa sanali kirim şu kundagi sotuvdan "keyin" bölib, qayta ötkazişda qoldiq yetmasdi.
//
// `time_of_day`: "HH:MM[:SS]" | start (00:00:00) | end (23:59:59) | keep (soatga tegilmaydi). Berilmasa 12:00:00, davr
// yopuvçi hujjatda end. Bu interfeys qoidasi: API, almaşuv va skript bergan vaqt özgarmaydi.

const defaultTimeOfDay = "12:00:00"

func parseTimeOfDay(el errorList, doc, raw string, closesPeriod bool) string {
	switch raw = strings.TrimSpace(raw); raw {
	case "":
		if closesPeriod {
			return "23:59:59"
		}
		return defaultTimeOfDay
	case "start":
		return "00:00:00"
	case "end":
		return "23:59:59"
	case "keep":
		return ""
	}
	for _, layout := range []string{"15:04", "15:04:05"} {
		if at, err := time.Parse(layout, raw); err == nil {
			return at.Format("15:04:05")
		}
	}
	el.addf("time_of_day", `Document.%s: time_of_day: %q - "HH:MM", start, end yoki keep bölişi kerak`, doc, raw)
	return defaultTimeOfDay
}
