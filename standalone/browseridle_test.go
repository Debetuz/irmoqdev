package standalone

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// Brauzer rejimi: faollik bor ekan kutadi, faollik tugagaç limitdan keyin qaytadi; ctx bekor bo'lsa darhol.
func TestWaitBrowserIdle(t *testing.T) {
	var idle atomic.Int64
	done := make(chan struct{})
	go func() {
		waitBrowserIdle(context.Background(), func() time.Duration { return time.Duration(idle.Load()) }, 200*time.Millisecond)
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("faol dastur yopildi")
	case <-time.After(400 * time.Millisecond):
	}
	idle.Store(int64(time.Second))
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("faolsiz dastur yopilmadi")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	waitBrowserIdle(ctx, func() time.Duration { return 0 }, time.Hour) // darhol qaytişi kerak
}
