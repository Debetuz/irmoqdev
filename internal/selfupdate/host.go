package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Host - ishlayotgan dasturning yangilanish xizmati (API va Launcher ishlatadi).
type Host struct {
	Cur Current
	// URL - yangilanish kanali (imzolangan manifest JSON, `url` maydonida fayl manzili); bo'sh - faqat fayl bilan.
	URL string
	// Args - qayta ishga tushirishda beriladigan argumentlar; Health - yangi nusxa javob berishi kerak bo'lgan manzil.
	Args   []string
	Health string
	// Exit - joriy jarayonni to'xtatadi (server yopiladi, dastur chiqadi). Nazoratchi ishga tushgandan keyin chaqiriladi.
	Exit func()
	// Disabled - yangilash mumkin bo'lmasa sabab (masalan Windows xizmati rejimi).
	Disabled string
	// Busy - yangilashdan oldin tekshiriladi (masalan Launcher'da ishlab turgan bazalar); bo'sh emas - rad.
	Busy func() string
	// Reserve - fayl almaştirilişidan oldin: band bölsa sababi, aks holda yangi iş ham boşlanmaydigan qilinadi. release -
	// yangilaş yiqildi, dastur işlayveradi. Busy ning özi yetmaydi: tekşiruvdan keyin boşlangan iş qayta işga tuşirişda uzilardi.
	Reserve func() (release func(), busy string)
	// HTTP - yuklab olish mijozi (testlarda almashtiriladi).
	HTTP *http.Client

	mu      sync.Mutex
	running bool
}

// Info - holat (UI uchun).
type Info struct {
	Product  string   `json:"product"`
	Version  string   `json:"version"`
	Platform string   `json:"platform"`
	Exe      string   `json:"exe"`
	URL      string   `json:"url,omitempty"`
	Keys     []string `json:"keys"`
	Disabled string   `json:"disabled,omitempty"`
	Last     string   `json:"last,omitempty"` // oxirgi yangilanish jurnalining oxirgi qatori
	HasOld   bool     `json:"has_old"`        // `<exe>.old` bor (oldingi versiyaga qaytish mumkin)
}

func (h *Host) Info() Info {
	in := Info{Product: h.Cur.Product, Version: h.Cur.Version, Platform: h.Cur.Platform, Exe: filepath.Base(h.Cur.Exe), URL: h.channel(), Disabled: h.Disabled, Keys: []string{}}
	for _, k := range h.Cur.Keys {
		in.Keys = append(in.Keys, KeyID(k))
	}
	if data, err := os.ReadFile(h.Cur.Exe + ".update.log"); err == nil {
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		in.Last = lines[len(lines)-1]
	}
	if _, err := os.Stat(h.Cur.Exe + ".old"); err == nil {
		in.HasOld = true
	}
	return in
}

func (h *Host) client() *http.Client {
	if h.HTTP != nil {
		return h.HTTP
	}
	return &http.Client{Timeout: 10 * time.Minute}
}

// SetURL - kanal manzilini o'zgartiradi (Launcher sozlamasi).
func (h *Host) SetURL(u string) {
	h.mu.Lock()
	h.URL = u
	h.mu.Unlock()
}

func (h *Host) channel() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.URL
}

// Fetch - kanaldan manifestni oladi va tekshiradi (imzo, mahsulot); Newer - yangiroqmi.
func (h *Host) Fetch(ctx context.Context) (Manifest, bool, error) {
	ch := h.channel()
	if ch == "" {
		return Manifest{}, false, errors.New("yangilanish manzili sozlanmagan")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ch, nil)
	if err != nil {
		return Manifest{}, false, err
	}
	resp, err := h.client().Do(req)
	if err != nil {
		return Manifest{}, false, fmt.Errorf("yangilanish manziliga ulanib bo'lmadi: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Manifest{}, false, fmt.Errorf("yangilanish manzili %d qaytardi", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Manifest{}, false, err
	}
	m, err := ParseManifest(data)
	if err != nil {
		return m, false, err
	}
	if err := m.VerifySignature(h.Cur.Keys); err != nil {
		return m, false, err
	}
	if !strings.EqualFold(m.Product, h.Cur.Product) {
		return m, false, fmt.Errorf("kanaldagi yangilanish boshqa dastur uchun (%s)", m.Product)
	}
	return m, h.Cur.Newer(m), nil
}

// Download - manifestdagi faylni dastur papkasiga vaqtinchalik faylga yuklab oladi.
func (h *Host) Download(ctx context.Context, m Manifest) (string, error) {
	if m.URL == "" {
		return "", errors.New("yangilanish tavsifida fayl manzili (url) yo'q")
	}
	u, err := url.Parse(m.URL)
	if err != nil {
		return "", err
	}
	if ch := h.channel(); !u.IsAbs() && ch != "" {
		base, _ := url.Parse(ch)
		u = base.ResolveReference(u)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	resp, err := h.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("faylni yuklab bo'lmadi: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fayl manzili %d qaytardi", resp.StatusCode)
	}
	f, err := os.CreateTemp(filepath.Dir(h.Cur.Exe), ".irmoq-update-*.tmp")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, m.Size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n != m.Size {
		err = fmt.Errorf("yuklangan fayl hajmi %d, kutilgan %d", n, m.Size)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// Install - faylni tekshiradi, almashtiradi, nazoratchini ishga tushiradi va joriy jarayonni to'xtatadi
// (Exit fonda, javob qaytgandan keyin). Xatoda hech narsa o'zgarmaydi.
func (h *Host) Install(m Manifest, file string) error {
	if h.Disabled != "" {
		return errors.New(h.Disabled)
	}
	if h.Busy != nil {
		if msg := h.Busy(); msg != "" {
			return errors.New(msg)
		}
	}
	h.mu.Lock()
	if h.running {
		h.mu.Unlock()
		return errors.New("yangilash allaqachon bajarilmoqda")
	}
	h.running = true
	h.mu.Unlock()
	release := func() {}
	fail := func(err error) error {
		release()
		h.mu.Lock()
		h.running = false
		h.mu.Unlock()
		return err
	}
	if h.Reserve != nil {
		free, busy := h.Reserve()
		if busy != "" {
			return fail(errors.New(busy))
		}
		release = free
	}
	if err := h.Cur.Stage(m, file); err != nil {
		return fail(err)
	}
	if err := Swap(h.Cur.Exe); err != nil {
		_ = os.Remove(h.Cur.Exe + ".new")
		return fail(err)
	}
	appendLog(h.Cur.Exe, fmt.Sprintf("%s -> %s (platforma %s): fayl almashtirildi, qayta ishga tushirilmoqda", h.Cur.Version, m.Version, m.Platform))
	plan := WatchPlan{Exe: h.Cur.Exe, Args: h.Args, Health: h.Health, OldPID: os.Getpid(), From: h.Cur.Version, To: m.Version}
	if err := StartWatchdog(plan); err != nil {
		_ = Rollback(h.Cur.Exe)
		appendLog(h.Cur.Exe, "nazoratchi ishga tushmadi, eski fayl qaytarildi: "+err.Error())
		return fail(fmt.Errorf("qayta ishga tushirib bo'lmadi (eski versiya qoldi): %w", err))
	}
	if h.Exit != nil {
		go func() {
			time.Sleep(500 * time.Millisecond) // javob mijozga yetib borsin
			h.Exit()
		}()
	}
	return nil
}

// InstallOffline - ishlamayotgan dastur faylini almashtiradi (bitta buyruq bilan oflayn yangilash): nazoratchisiz,
// eski fayl `<exe>.old` da qoladi.
func InstallOffline(cur Current, m Manifest, file string) error {
	if err := cur.Stage(m, file); err != nil {
		return err
	}
	if err := Swap(cur.Exe); err != nil {
		_ = os.Remove(cur.Exe + ".new")
		return err
	}
	appendLog(cur.Exe, fmt.Sprintf("%s -> %s (platforma %s): oflayn almashtirildi", cur.Version, m.Version, m.Platform))
	return nil
}

// ReadManifestFile - `<fayl>.update.json` yoki berilgan yo'ldagi manifest.
func ReadManifestFile(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("yangilanish tavsifi (%s) topilmadi: %w", filepath.Base(path), err)
	}
	return ParseManifest(data)
}

func appendLog(exe, line string) {
	f, err := os.OpenFile(exe+".update.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), line)
}

// WatchEnv - nazoratchi rejimi: muhit o'zgaruvchisida WatchPlan (JSON).
const WatchEnv = "IRMOQ_UPDATE_WATCH"

// WatchPlan - nazoratchi vazifasi.
type WatchPlan struct {
	Exe     string   `json:"exe"`
	Args    []string `json:"args"`
	Health  string   `json:"health"`
	OldPID  int      `json:"old_pid"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Timeout int      `json:"timeout,omitempty"` // soniya; 0 - 90
}

// StartWatchdog - eski nusxani (`<exe>.old`) nazoratchi sifatida ishga tushiradi.
func StartWatchdog(p WatchPlan) error {
	data, _ := json.Marshal(p)
	cmd := exec.Command(p.Exe + ".old")
	cmd.Dir = filepath.Dir(p.Exe)
	cmd.Env = append(os.Environ(), WatchEnv+"="+string(data))
	detach(cmd, true)
	return cmd.Start()
}

// RunWatchdogIfRequested - dastur boshida chaqiriladi: nazoratchi rejimi bo'lsa vazifani bajaradi.
func RunWatchdogIfRequested() (handled bool, code int) {
	raw := os.Getenv(WatchEnv)
	if raw == "" {
		return false, 0
	}
	var p WatchPlan
	if err := json.Unmarshal([]byte(raw), &p); err != nil || p.Exe == "" {
		return true, 2
	}
	if err := runWatch(p); err != nil {
		appendLog(p.Exe, "XATO: "+err.Error())
		return true, 1
	}
	return true, 0
}

func runWatch(p WatchPlan) error {
	timeout := time.Duration(p.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	if p.OldPID > 0 {
		waitExit(p.OldPID, 60*time.Second)
	}
	start := func() (*exec.Cmd, error) {
		cmd := exec.Command(p.Exe, p.Args...)
		cmd.Dir = filepath.Dir(p.Exe)
		cmd.Env = withoutEnv(os.Environ(), WatchEnv)
		detach(cmd, false)
		return cmd, cmd.Start()
	}
	cmd, err := start()
	if err == nil && p.Health != "" {
		err = waitHealthy(p.Health, cmd, timeout)
	}
	if err == nil {
		if cmd.Process != nil {
			_ = cmd.Process.Release()
		}
		appendLog(p.Exe, fmt.Sprintf("%s -> %s: yangi versiya ishga tushdi", p.From, p.To))
		return nil
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}
	appendLog(p.Exe, fmt.Sprintf("%s -> %s: yangi versiya javob bermadi (%v), eski versiya qaytarilmoqda", p.From, p.To, err))
	time.Sleep(time.Second)
	if rerr := Rollback(p.Exe); rerr != nil {
		return fmt.Errorf("eski faylni qaytarib bo'lmadi: %w", rerr)
	}
	old, err2 := start()
	if err2 != nil {
		return fmt.Errorf("eski versiyani ishga tushirib bo'lmadi: %w", err2)
	}
	if old.Process != nil {
		_ = old.Process.Release()
	}
	appendLog(p.Exe, fmt.Sprintf("eski versiya (%s) qaytarildi va ishga tushirildi", p.From))
	return nil
}

func waitHealthy(health string, cmd *exec.Cmd, timeout time.Duration) error {
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	cl := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			return fmt.Errorf("yangi dastur to'xtadi: %v", err)
		case <-time.After(700 * time.Millisecond):
		}
		resp, err := cl.Get(health)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode < 500 {
				return nil
			}
		}
	}
	return fmt.Errorf("%s %s ichida javob bermadi", health, timeout)
}

func withoutEnv(env []string, key string) []string {
	out := env[:0:0]
	for _, e := range env {
		if !strings.HasPrefix(e, key+"=") {
			out = append(out, e)
		}
	}
	return out
}
