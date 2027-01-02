package launcher

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Urinişlar jadvali çegaradan oşmaydi, eskirgan yozuv öçadi, uzilgan sörov joy band qilmaydi (0.70.0 ning Codex tekşiruvi, 22 va 24).
func TestLauncherLoginLimiter_Bounded(t *testing.T) {
	now := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	ctx := context.Background()
	var l loginLimiter
	fail := func(key string, n int) {
		t.Helper()
		for range n {
			slot, _ := l.begin(ctx, key, clock)
			if slot == nil {
				t.Fatalf("%s: joy berilmadi", key)
			}
			slot.fail(now)
		}
	}
	fail("bloklangan", loginMaxFailures)
	now = now.Add(time.Second)
	for i := range loginMaxTracked + 50 {
		now = now.Add(time.Millisecond)
		fail(fmt.Sprintf("m%d", i), 1)
	}
	if n := len(l.byIP); n > loginMaxTracked {
		t.Errorf("yozuvlar: %d, çegara %d", n, loginMaxTracked)
	}
	if _, ok := l.blocked("bloklangan", now); !ok {
		t.Error("joy böşatiş uçun bloklangan yozuv öçdi")
	}
	if l.byIP["m0"] != nil || l.byIP[fmt.Sprintf("m%d", loginMaxTracked+49)] == nil {
		t.Error("eng eski yozuv öçib, yangisi qolişi kerak")
	}
	// Vaqt ötdi: keyingi yangi manzil eskirganlarini tozalaydi, çegaraga yetişi şart emas.
	now = now.Add(loginWindow + loginBlockFor)
	fail("yangi", 1)
	if n := len(l.byIP); n != 1 {
		t.Errorf("eskirgan yozuvlar qoldi: %d", n)
	}
	// Blok tugagandan keyingi töğri parol yozuvni öçiradi.
	l = loginLimiter{}
	fail("a", loginMaxFailures)
	now = now.Add(loginBlockFor + time.Second)
	slot, _ := l.begin(ctx, "a", clock)
	if slot == nil {
		t.Fatal("blok tugadi, joy berilmadi")
	}
	slot.success()
	if len(l.byIP) != 0 {
		t.Errorf("kirişdan keyin yozuv qoldi: %+v", l.byIP["a"])
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if slot, _ := l.begin(gone, "a", clock); slot != nil || len(l.byIP) != 0 {
		t.Error("uzilgan sörovga joy berildi")
	}
}
