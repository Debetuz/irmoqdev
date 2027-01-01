//go:build windows

package winsvc

import (
	"context"
	"errors"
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

// O80: server uzoq tugasa ham xizmat jarayoni uni kutadi va boşqaruvçiga ilgarilaşni bildirib turadi.
func TestHandlerStopWaits(t *testing.T) {
	old := stopHint
	stopHint = 50 * time.Millisecond
	defer func() { stopHint = old }()
	finish := make(chan struct{})
	h := &handler{fn: func(ctx context.Context) int { <-ctx.Done(); <-finish; return 0 }}
	req, st, done := make(chan svc.ChangeRequest), make(chan svc.Status), make(chan struct{})
	go func() { h.Execute(nil, req, st); close(done) }()
	next := func() svc.Status {
		t.Helper()
		select {
		case s := <-st:
			return s
		case <-done:
			t.Fatal("server tugamasdan xizmat jarayoni tugadi")
		case <-time.After(5 * time.Second):
			t.Fatal("holat kelmadi")
		}
		return svc.Status{}
	}
	for next().State != svc.Running {
	}
	req <- svc.ChangeRequest{Cmd: svc.Stop}
	for i, last := 0, uint32(0); i < 5; i++ {
		s := next()
		if s.State != svc.StopPending || s.CheckPoint <= last || s.WaitHint == 0 {
			t.Fatalf("%d-holat: %+v (oldingi CheckPoint %d)", i, s, last)
		}
		last = s.CheckPoint
	}
	close(finish)
	for {
		select {
		case <-st:
		case <-done:
			return
		case <-time.After(5 * time.Second):
			t.Fatal("server tugagaç ham kutib qoldi")
		}
	}
}

// Server umuman tugamasa - çegaradan keyin jarayon baribir tugaydi.
func TestHandlerStopLimit(t *testing.T) {
	h := &handler{}
	st := make(chan svc.Status, 100)
	start := time.Now()
	h.waitStop(nil, st, nil, 30*time.Millisecond)
	if d := time.Since(start); d < 30*time.Millisecond || d > 5*time.Second {
		t.Errorf("kutildi: %v", d)
	}
}

// fakeService - boşqaruv buyrug'ini rad etadigan xizmat; states - navbatdagi holatlar (oxirgisi takrorlanadi).
type fakeService struct {
	err    error
	states []svc.State
}

func (f *fakeService) Control(svc.Cmd) (svc.Status, error) { return svc.Status{}, f.err }

func (f *fakeService) Query() (svc.Status, error) {
	st := f.states[0]
	if len(f.states) > 1 {
		f.states = f.states[1:]
	}
	return svc.Status{State: st}, nil
}

// Töxtatiş buyrug'i qabul qilinmasa xato darhol qaytadi, 12 daqiqa kutilmaydi; xizmat özi töxtayotgan bölsa xato emas.
func TestStopService_ControlError(t *testing.T) {
	denied := errors.New("ruxsat yöq")
	done := make(chan error, 1)
	go func() { done <- stopService(&fakeService{err: denied, states: []svc.State{svc.Running}}) }()
	select {
	case err := <-done:
		if !errors.Is(err, denied) {
			t.Errorf("xato: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("rad etilgan buyruqdan keyin kutib qoldi")
	}
	for _, st := range [][]svc.State{{svc.Stopped}, {svc.StopPending, svc.Stopped}} {
		if err := stopService(&fakeService{err: denied, states: st}); err != nil {
			t.Errorf("%v: %v", st, err)
		}
	}
}
