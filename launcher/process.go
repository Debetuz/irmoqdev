package launcher

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Manager — Launcher shu jarayon davomida ISHGA TUSHIRGAN bazalarni
// kuzatib boradi (PID xotirada — diskka yozilmaydi, Launcher qayta ishga
// tushirilsa eski jarayonlarni "meros qilib olmaydi", faqat health-check
// orqali "kimdir tomonidan ishga tushirilgan" ekanini ko'radi — soddalik
// uchun ATAYLAB shunday, 1C launcher ham har doim shu sessiyada boshlagan
// jarayonlarinigina to'liq nazorat qiladi).
type Manager struct {
	mu    sync.Mutex
	procs map[string]*exec.Cmd  // Base.ID -> jarayon (shu Manager boshlagan)
	logs  map[string]*LogBuffer // Base.ID -> oxirgi loglar

	// IrmoqAPIPath - `irmoqapi` binarining yo'li. Bo'sh bo'lsa - Launcher
	// o'zi joylashgan papkadan avtomatik topiladi (StartAll/Start chaqirilishi
	// paytida).
	IrmoqAPIPath string
	// IrmoqAPIArgs - IrmoqAPIPath'dan keyin qo'yiladigan boshlang'ich argumentlar (B48a: universal
	// `irmoq.exe` o'zini `run` buyrug'i bilan ishga tushiradi). Bo'sh - alohida irmoqapi.
	IrmoqAPIArgs []string
}

func NewManager() *Manager {
	return &Manager{procs: map[string]*exec.Cmd{}, logs: map[string]*LogBuffer{}}
}

// resolveIrmoqAPIPath — `irmoqapi(.exe)`ni Launcher binari bilan BIR XIL
// papkadan qidiradi (odatiy tarqatish: ikkalasi ham `dist/`da yonma-yon).
func resolveIrmoqAPIPath() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("launcher: o'z yo'lini topa olmadi: %w", err)
	}
	name := "irmoqapi"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	p := filepath.Join(filepath.Dir(self), name)
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("launcher: %s topilmadi (Launcher bilan BIR XIL papkada bo'lishi kerak): %w", p, err)
	}
	return p, nil
}

// IsRunning — TCP/HTTP health-check orqali: PID'ga emas, portga tayanadi
// (Launcher boshlamagan, foydalanuvchi qo'lda ishga tushirgan jarayonni
// ham to'g'ri "ishlab turibdi" deb ko'rsatadi).
func IsRunning(addr string) bool {
	client := http.Client{Timeout: 400 * time.Millisecond}
	resp, err := client.Get("http://" + localAddr(addr) + "/api/v1")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode < 500
}

// dsnEnv - PostgreSQL ulaniş satri jarayonga muhit özgaruvçisi bilan beriladi: undagi parol jarayonlar röyxatida körinmasin (O162).
const dsnEnv = "IRMOQ_DB_DSN"

func (b Base) dbArg() string {
	if b.Backend == "sqlite" {
		return b.DB
	}
	return "env:" + dsnEnv
}

// Start — `irmoqapi -schema ... -backend ... -db ... -addr ...`ni
// FONDA jarayon sifatida ishga tushiradi, so'ng health-check orqali
// tayyor bo'lishini (yoki xato bilan chiqib ketishini) kutadi.
func (m *Manager) Start(b Base) error {
	m.mu.Lock()
	if _, ok := m.procs[b.ID]; ok {
		m.mu.Unlock()
		return fmt.Errorf("bu Launcher allaqachon %q'ni ishga tushirgan", b.Name)
	}
	m.mu.Unlock()

	if IsRunning(b.Addr) {
		return fmt.Errorf("%s manzilida allaqachon biror narsa ishlab turibdi (boshqa jarayon bo'lishi mumkin)", b.Addr)
	}

	apiPath := m.IrmoqAPIPath
	if apiPath == "" {
		p, err := resolveIrmoqAPIPath()
		if err != nil {
			return err
		}
		apiPath = p
	}

	args := append(append([]string{}, m.IrmoqAPIArgs...), "-schema", b.SchemaDir, "-backend", b.Backend, "-db", b.dbArg(), "-addr", listenAddr(b))
	if b.Backend == "sqlite" {
		if _, err := os.Stat(b.DB); os.IsNotExist(err) {
			args = append(args, "-apply-ddl")
		}
	}
	if b.Lang != "" {
		args = append(args, "-lang", b.Lang)
	}
	cmd := exec.Command(apiPath, args...)
	if b.Backend != "sqlite" {
		cmd.Env = append(os.Environ(), dsnEnv+"="+b.DB)
	}

	m.mu.Lock()
	logBuf := NewLogBuffer(100) // Oxirgi 100 qatorni saqlaymiz
	m.logs[b.ID] = logBuf
	m.mu.Unlock()

	cmd.Stdout = logBuf
	cmd.Stderr = logBuf
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("launcher: %s ishga tushmadi: %w", b.Name, err)
	}

	m.mu.Lock()
	m.procs[b.ID] = cmd
	m.mu.Unlock()

	// Jarayon o'zi tugasa (masalan DDL xatosi, port band) — kuzatuvdan
	// olib tashlanadi, keyingi health-check "to'xtagan" deb ko'rsatadi.
	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		delete(m.procs, b.ID)
		m.mu.Unlock()
	}()

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if IsRunning(b.Addr) {
			return nil
		}
		if !m.isTracked(b.ID) {
			return fmt.Errorf("launcher: %s jarayoni darhol to'xtadi (sxema/baza xatosi bo'lishi mumkin — konsolni tekshiring)", b.Name)
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("launcher: %s 8 soniyada javob bermadi", b.Name)
}

func (m *Manager) isTracked(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.procs[id]
	return ok
}

// Stop — FAQAT shu Manager boshlagan jarayonni to'xtatadi. Boshqa
// (masalan qo'lda ishga tushirilgan) jarayon uchun aniq xato beradi —
// PID'siz uni topib bo'lmaydi, buni "meros qilib olish" ATAYLAB
// qurilmagan (soddalik, 1C launcher ham har doim o'zi boshlagan sessiyani
// boshqaradi).
func (m *Manager) Stop(id string) error {
	m.mu.Lock()
	cmd, ok := m.procs[id]
	if ok {
		delete(m.procs, id)
	}
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("bu baza shu Launcher orqali ishga tushirilmagan — qo'lda to'xtating (jarayonni Task Manager'da toping)")
	}
	if cmd.Process == nil {
		return nil
	}
	if err := cmd.Process.Kill(); err != nil {
		return fmt.Errorf("to'xtatib bo'lmadi: %w", err)
	}
	return nil
}

// TrackedByMe — Base.ID shu Manager tomonidan ishga tushirilganmi (UI'da
// "To'xtatish" tugmasini ko'rsatish/yashirish uchun).
func (m *Manager) TrackedByMe(id string) bool { return m.isTracked(id) }

// LogBuffer ?" jarayonning oxirgi loglarini xotirada (ring buffer) saqlaydi
type LogBuffer struct {
	mu    sync.Mutex
	lines []string
	max   int
}

func NewLogBuffer(max int) *LogBuffer { return &LogBuffer{max: max} }

func (b *LogBuffer) Write(p []byte) (n int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	// Sodda yondashuv: butun matnni qatorlarga bo'lish
	text := string(p)
	for len(text) > 0 && text[len(text)-1] == '\n' {
		text = text[:len(text)-1]
	}
	parts := strings.Split(text, "\n")
	b.lines = append(b.lines, parts...)
	if len(b.lines) > b.max {
		b.lines = b.lines[len(b.lines)-b.max:]
	}
	return len(p), nil
}

func (b *LogBuffer) Lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, len(b.lines))
	copy(out, b.lines)
	return out
}

// Logs ?" qayd etilgan loglarni qaytaradi.
func (m *Manager) Logs(id string) []string {
	m.mu.Lock()
	buf, ok := m.logs[id]
	m.mu.Unlock()
	if !ok {
		return nil
	}
	return buf.Lines()
}
