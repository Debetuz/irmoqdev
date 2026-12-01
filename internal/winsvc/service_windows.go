//go:build windows

package winsvc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func connect() (*mgr.Mgr, error) {
	m, err := mgr.Connect()
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return nil, fmt.Errorf("ruxsat yo'q: buyruq satrini \"Administrator sifatida\" oching")
		}
		return nil, err
	}
	return m, nil
}

// Install — xizmatni o'rnatadi: avtomatik ishga tushadi, yiqilsa qayta ishga tushiriladi.
func Install(name, display, exe string, args []string) error {
	m, err := connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s, err := m.OpenService(name); err == nil {
		s.Close()
		return fmt.Errorf("%q xizmati allaqachon o'rnatilgan (avval: service uninstall -name %s)", name, name)
	}
	s, err := m.CreateService(name, exe, mgr.Config{
		DisplayName: display,
		Description: "IRMOQ ma'lumotlar bazasi serveri (" + name + ")",
		StartType:   mgr.StartAutomatic,
	}, append([]string{RunArg, name}, args...)...)
	if err != nil {
		return err
	}
	defer s.Close()
	_ = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
		{Type: mgr.ServiceRestart, Delay: time.Minute},
	}, 86400)
	return nil
}

// Uninstall — xizmatni to'xtatib o'chiradi.
func Uninstall(name string) error {
	m, err := connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return fmt.Errorf("%q xizmati topilmadi: %w", name, err)
	}
	defer s.Close()
	if st, err := s.Query(); err == nil && st.State != svc.Stopped {
		_, _ = s.Control(svc.Stop)
		waitState(s, svc.Stopped, 20*time.Second)
	}
	return s.Delete()
}

// Start — xizmatni ishga tushiradi.
func Start(name string) error {
	m, err := connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return fmt.Errorf("%q xizmati topilmadi: %w", name, err)
	}
	defer s.Close()
	if err := s.Start(); err != nil {
		return err
	}
	if !waitState(s, svc.Running, 30*time.Second) {
		return fmt.Errorf("xizmat ishga tushmadi - jurnalni ko'ring (dastur yonidagi %s-service.log)", name)
	}
	return nil
}

// Stop — xizmatni to'xtatadi.
func Stop(name string) error {
	m, err := connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return fmt.Errorf("%q xizmati topilmadi: %w", name, err)
	}
	defer s.Close()
	if _, err := s.Control(svc.Stop); err != nil {
		return err
	}
	if !waitState(s, svc.Stopped, 30*time.Second) {
		return fmt.Errorf("xizmat 30 soniyada to'xtamadi")
	}
	return nil
}

// Status — xizmat holati matni (faqat o'qish huquqi bilan: administrator kerak emas).
func Status(name string) (string, error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return "", err
	}
	defer windows.CloseServiceHandle(scm)
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return "", err
	}
	h, err := windows.OpenService(scm, n, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return "o'rnatilmagan", nil
		}
		return "", err
	}
	defer windows.CloseServiceHandle(h)
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(h, &st); err != nil {
		return "", err
	}
	switch svc.State(st.CurrentState) {
	case svc.Running:
		return "ishlayapti", nil
	case svc.Stopped:
		return "to'xtagan", nil
	case svc.StartPending:
		return "ishga tushmoqda", nil
	case svc.StopPending:
		return "to'xtamoqda", nil
	}
	return fmt.Sprintf("holat %d", st.CurrentState), nil
}

func waitState(s *mgr.Service, want svc.State, limit time.Duration) bool {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		st, err := s.Query()
		if err == nil && st.State == want {
			return true
		}
		time.Sleep(300 * time.Millisecond)
	}
	return false
}

// Run — xizmat boshqaruvchisi bilan ishlash: fn kontekst bekor qilinguncha ishlaydi (Stop/Shutdown).
func Run(name string, fn func(ctx context.Context) int) int {
	h := &handler{fn: fn}
	if err := svc.Run(name, h); err != nil {
		log.Printf("xizmat %s: %v", name, err)
		return 1
	}
	return h.code
}

type handler struct {
	fn   func(ctx context.Context) int
	code int
}

// Execute — svc.Handler.
func (h *handler) Execute(_ []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	s <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	go func() { done <- h.fn(ctx) }()
	s <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case h.code = <-done:
			s <- svc.Status{State: svc.StopPending}
			if h.code != 0 {
				return true, uint32(h.code) // xizmatga xos xato: boshqaruvchi qayta ishga tushiradi
			}
			return false, 0
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				s <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				s <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case h.code = <-done:
				case <-time.After(20 * time.Second):
				}
				return false, 0
			}
		}
	}
}

func redirectLog(w io.Writer) {
	log.SetOutput(w)
	if f, ok := w.(*os.File); ok {
		os.Stderr = f
		os.Stdout = f
	}
}

func addFirewallRule(name, port string) error {
	_ = deleteFirewallRule(name)
	return exec.Command("netsh", "advfirewall", "firewall", "add", "rule", "name=IRMOQ "+name, "dir=in", "action=allow", "protocol=TCP", "localport="+port, "profile=private,domain").Run()
}

func deleteFirewallRule(name string) error {
	return exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name=IRMOQ "+name).Run()
}
