//go:build windows

package winsvc

import (
	"context"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc"
)

// Xizmat boshqaruvchisining Stop buyrug'i serverni (kontekst orqali) to'xtatadi.
func TestHandlerStop(t *testing.T) {
	stopped := make(chan struct{})
	h := &handler{fn: func(ctx context.Context) int { <-ctx.Done(); close(stopped); return 0 }}
	req := make(chan svc.ChangeRequest, 1)
	st := make(chan svc.Status, 10)
	done := make(chan struct{})
	go func() { h.Execute(nil, req, st); close(done) }()
	waitFor := func(want svc.State) {
		t.Helper()
		for {
			select {
			case s := <-st:
				if s.State == want {
					return
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("%v holati kutildi", want)
			}
		}
	}
	waitFor(svc.Running)
	req <- svc.ChangeRequest{Cmd: svc.Stop}
	waitFor(svc.StopPending)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("server kontekstni olmadi")
	}
	<-done
}

// Server o'zi xato bilan chiqsa - xizmat xatosi (boshqaruvchi qayta ishga tushiradi).
func TestHandlerExitCode(t *testing.T) {
	h := &handler{fn: func(ctx context.Context) int { return 3 }}
	st := make(chan svc.Status, 10)
	specific, code := h.Execute(nil, make(chan svc.ChangeRequest), st)
	if !specific || code != 3 {
		t.Fatalf("%v %d", specific, code)
	}
}
