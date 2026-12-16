package standalone

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// Edge jarayoni darhol tugab, sahifa so'ralmasa - oyna oçilmagan (false); so'ralsa - true (2026-12-16).
func TestWaitUIOpened(t *testing.T) {
	ctx := context.Background()
	if !waitUIOpened(ctx, nil, time.Millisecond) {
		t.Fatal("probe yo'q bo'lsa avvalgi xulq: ochilgan deb hisoblanadi")
	}
	if waitUIOpened(ctx, func() bool { return false }, 300*time.Millisecond) {
		t.Fatal("sahifa so'ralmadi - false kutilgan")
	}
	var opened atomic.Bool
	go func() { time.Sleep(200 * time.Millisecond); opened.Store(true) }()
	if !waitUIOpened(ctx, opened.Load, 5*time.Second) {
		t.Fatal("sahifa so'raldi - true kutilgan")
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if waitUIOpened(cctx, func() bool { return false }, 5*time.Second) {
		t.Fatal("bekor qilingan kontekst - false")
	}
}
