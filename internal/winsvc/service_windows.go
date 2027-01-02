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
	"strings"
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
func Install(in Installation) (err error) {
	name := in.Name
	m, err := connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s, err := m.OpenService(name); err == nil {
		s.Close()
		return fmt.Errorf("%q xizmati allaqachon o'rnatilgan (avval: service uninstall -name %s)", name, name)
	}
	cfg := mgr.Config{
		DisplayName: in.Display,
		Description: "IRMOQ ma'lumotlar bazasi serveri (" + name + ")",
		StartType:   mgr.StartAutomatic,
	}
	if !in.System {
		cfg.ServiceStartName = serviceAccount(name)
	}
	if in.DSN != "" {
		file := dsnFile(in.Exe, name)
		if err := writeDSN(file, in.DSN); err != nil {
			return err
		}
		defer func() {
			if err != nil {
				_ = os.Remove(file)
			}
		}()
	}
	s, err := m.CreateService(name, in.Exe, cfg, append([]string{RunArg, name}, in.Args...)...)
	if err != nil {
		return err
	}
	defer s.Close()
	var accounts []*windows.SID // LocalSystem'da böş: tizim faylni baribir öqiydi
	if !in.System {
		sid, err := accountSID(cfg.ServiceStartName)
		accounts = append(accounts, sid)
		if err == nil {
			secrets := secretFiles(in.Exe, in.Args)
			if err = openAccess(sid, in.Dirs, secrets); err != nil {
				_ = closeAccess(sid, in.Dirs, secrets)
			}
		}
		if err != nil { // ruxsatsiz xizmat baribir ochilmaydi
			return errors.Join(err, s.Delete())
		}
	}
	_ = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
		{Type: mgr.ServiceRestart, Delay: time.Minute},
	}, 86400)
	giveKey(in, accounts)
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
		if err := stopService(s); err != nil {
			return err
		}
	}
	var sid *windows.SID
	var dirs, secrets []string
	exe := ""
	if cfg, err := s.Config(); err == nil {
		var args []string
		if exe, args = installedArgs(cfg.BinaryPathName); exe != "" && strings.EqualFold(cfg.ServiceStartName, serviceAccount(name)) {
			sid, _ = accountSID(cfg.ServiceStartName) // hisob xizmat bilan birga yöqoladi
			dirs, _ = accessDirs(exe, args)
			secrets = secretFiles(exe, args)
		}
	}
	if err := s.Delete(); err != nil {
		return err
	}
	if exe != "" {
		_ = os.Remove(dsnFile(exe, name))
		takeKey(exe, name)
	}
	if sid != nil {
		if err := closeAccess(sid, dirs, secrets); err != nil {
			fmt.Printf("DIQQAT: papka ruxsatlari töliq qaytarilmadi: %v\n", err)
		}
	}
	return nil
}

// controller - xizmatning töxtatişga kerak qismi (mgr.Service).
type controller interface {
	Control(svc.Cmd) (svc.Status, error)
	Query() (svc.Status, error)
}

// stopService - xizmatni töxtatadi va kutadi. Buyruq qabul qilinmasa xato darhol qaytadi (avval 12 daqiqa bekorga kutilardi);
// orada özi töxtagan yoki töxtayotgan bölsa - xato emas.
func stopService(s controller) error {
	if _, err := s.Control(svc.Stop); err != nil {
		if st, qerr := s.Query(); qerr != nil || (st.State != svc.Stopped && st.State != svc.StopPending) {
			return fmt.Errorf("xizmatni töxtatib bölmadi: %w", err)
		}
	}
	if !waitStopped(s) {
		return fmt.Errorf("xizmat %v ichida to'xtamadi", stopLimit)
	}
	return nil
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
	if !waitStopped(s) {
		return fmt.Errorf("xizmat %v ichida to'xtamadi", stopLimit)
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

// stopLimit - xizmat töxtaşiga beriladigan eng köp vaqt: server boşlangan işlar va hujjatlarni qayta ötkazişni kutadi
// (api.RepostShutdownWait - 10 daqiqa), undan keyin bazani yopadi.
const stopLimit = 12 * time.Minute

// waitStopped - xizmat töxtaşini kutadi; uzoq çözilsa sababini yozadi.
func waitStopped(s controller) bool {
	if waitState(s, svc.Stopped, 15*time.Second) {
		return true
	}
	fmt.Println("boşlangan işlar tugaşi kutilmoqda...")
	return waitState(s, svc.Stopped, stopLimit)
}

func waitState(s controller, want svc.State, limit time.Duration) bool {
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
				cancel()
				h.waitStop(r, s, done, stopLimit)
				return false, 0
			}
		}
	}
}

// stopHint - boşqaruvçiga har safar aytiladigan «yana şunça kuting» muddati.
var stopHint = 10 * time.Second

// waitStop - server tugaşini kutadi va boşqaruvçiga har stopHint/5 da ilgarilaş (CheckPoint) bildiradi. Avval 20 soniyadan
// keyin jarayon tugar, hujjatlarni qayta ötkaziş yarmida uzilib qolardi (O80). Windows özi öçayotganda muddatni tizim belgilaydi.
func (h *handler) waitStop(r <-chan svc.ChangeRequest, s chan<- svc.Status, done <-chan int, limit time.Duration) {
	st := svc.Status{State: svc.StopPending, CheckPoint: 1, WaitHint: uint32(stopHint / time.Millisecond)}
	s <- st
	tick := time.NewTicker(stopHint / 5)
	defer tick.Stop()
	over := time.After(limit)
	for {
		select {
		case h.code = <-done:
			return
		case <-r: // Interrogate yoki takroriy Stop: joriy holat
			s <- st
		case <-tick.C:
			st.CheckPoint++
			s <- st
		case <-over:
			log.Printf("DIQQAT: server %v ichida to'xtamadi, jarayon tugatiladi", limit)
			return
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
