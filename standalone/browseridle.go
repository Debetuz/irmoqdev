package standalone

import (
	"context"
	"log"
	"time"
)

// browserIdleExit - brauzer rejimida (WebView2 yöq) hech qaysi tab murojaat qilmay qolgaçdan keyin dastur tugaydigan
// vaqt (2026-12-12). Interfeys har daqiqada signal yuboradi (app.js), şuning uçun oçiq tab dasturni yopmaydi; fondagi
// tablarni brauzer sekinlatgan holatda ham daqiqasiga bir signal ötadi.
var browserIdleExit = 5 * time.Minute

// waitBrowserIdle - ctx bekor bo'lguniça yoki dastur idle vaqt davomida işlatilmaguniça kutadi. idleFor yöq bo'lsa -
// faqat ctx (avvalgi xulq).
func waitBrowserIdle(ctx context.Context, idleFor func() time.Duration, limit time.Duration) {
	if idleFor == nil || limit <= 0 {
		<-ctx.Done()
		return
	}
	step := limit / 10
	if step > 30*time.Second {
		step = 30 * time.Second
	}
	t := time.NewTicker(step)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if idleFor() >= limit {
				log.Printf("brauzer yopilgan (%s davomida murojaat yöq) - dastur tugayapti", limit)
				return
			}
		}
	}
}
