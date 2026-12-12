// Package telemetry - IRMOQ'dan anonim foydalaniş statistikasi (2026-12-12, docs/TELEMETRY.md).
//
// Faqat dasturçi buyruqlari yuboradi: birinçi ishga tuşiş ("install"), `irmoq check`, `irmoq run -schema` (har loyiha
// uçun kuniga bir marta) va `irmoq pack` (har yig'iş). Qadoqlangan mijoz dasturi (Savdo.exe, UyMulk.exe) HEÇ NARSA
// yubormaydi. Yuboriladi: tasodifiy o'rnatiş ID, loyiha ID (o'rnatiş ID va papka yo'lidan xeş - yo'lning özi emas),
// platforma versiyasi, OT, SI agent nomi (muhit o'zgaruvçilaridan), teg (masalan "owner"), app.yaml `category` va
// obyektlar soni. Ma'lumotlar, nomlar, yo'llar, promptlar YUBORILMAYDI.
//
// Standart yoqiq, birinçi marta stderr'ga ogohlantiriş çiqadi. O'çiriş: `irmoq telemetry off`, IRMOQ_TELEMETRY=off yoki
// DO_NOT_TRACK=1. CI muhitida va `go test` ostida yuborilmaydi.
package telemetry

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Debetuz/irmoqdev/version"
)

// DefaultURL - statistika qabul qiluvçi manzil (Cloudflare Worker, tools/telemetry). IRMOQ_TELEMETRY_URL almaştiradi.
const DefaultURL = "https://irmoq-telemetry.ibrohim-x78.workers.dev/v1/event"

// DocURL - nima yuborilişi haqida hujjat (ogohlantirişda körsatiladi).
const DocURL = "https://github.com/Debetuz/irmoqdev/blob/main/docs/TELEMETRY.md"

// Config - foydalanuvçi profilidagi sozlama (%AppData%\IRMOQ\telemetry.json).
type Config struct {
	InstallID   string            `json:"install_id"`
	Disabled    bool              `json:"disabled,omitempty"`
	Tag         string            `json:"tag,omitempty"`
	NoticeShown bool              `json:"notice_shown,omitempty"`
	LastSent    map[string]string `json:"last_sent,omitempty"` // "check:<loyiha>" -> "2026-12-12" (kunlik çeklov)
}

// Event - yuboriladigan xabar (hammasi şu, boşqa hech narsa).
type Event struct {
	V        int            `json:"v"`
	Event    string         `json:"event"`
	Install  string         `json:"install"`
	Project  string         `json:"project,omitempty"`
	Ver      string         `json:"ver"`
	OS       string         `json:"os"`
	Arch     string         `json:"arch"`
	Agent    string         `json:"agent,omitempty"`
	Tag      string         `json:"tag,omitempty"`
	Category string         `json:"category,omitempty"`
	Objects  map[string]int `json:"objects,omitempty"`
}

var (
	// Dir - sozlama papkasi (testlar almaştiradi); bo'ş - os.UserConfigDir()/IRMOQ.
	Dir string
	// Out - ogohlantiriş yoziladigan joy.
	Out io.Writer = os.Stderr

	wg sync.WaitGroup
	mu sync.Mutex

	// inTest - `go test` ostida yuborilmaydi; şu paket testlari false qiladi.
	inTest = testing.Testing
)

var tagRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// ValidTag - teg: kiçik lotin harflari, raqam, _ va -, 32 belgigaça.
func ValidTag(t string) bool { return tagRe.MatchString(t) }

func configPath() (string, error) {
	d := Dir
	if d == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		d = filepath.Join(base, "IRMOQ")
	}
	return filepath.Join(d, "telemetry.json"), nil
}

// Load - sozlamani o'qiydi; fayl bo'lmasa bo'ş Config va created=false.
func Load() (Config, bool, error) {
	var c Config
	p, err := configPath()
	if err != nil {
		return c, false, err
	}
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, false, nil // buzilgan fayl - yangidan
	}
	return c, true, nil
}

// Save - sozlamani yozadi (vaqtinçalik fayl orqali).
func Save(c Config) error {
	p, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func envOff() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("IRMOQ_TELEMETRY"))) {
	case "off", "0", "false", "no":
		return true
	}
	if v := strings.TrimSpace(os.Getenv("DO_NOT_TRACK")); v != "" && v != "0" {
		return true
	}
	for _, k := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI", "BUILDKITE", "TF_BUILD"} {
		if os.Getenv(k) != "" {
			return true
		}
	}
	return false
}

func url() string {
	if u := strings.TrimSpace(os.Getenv("IRMOQ_TELEMETRY_URL")); u != "" {
		return u
	}
	return DefaultURL
}

// Status - `irmoq telemetry status` uçun: yoqiqmi va nega.
func Status() (enabled bool, reason string, c Config) {
	c, _, _ = Load()
	switch {
	case inTest():
		return false, "go test", c
	case envOff():
		return false, "muhit o'zgaruvçisi (IRMOQ_TELEMETRY / DO_NOT_TRACK / CI)", c
	case c.Disabled:
		return false, "irmoq telemetry off", c
	case url() == "":
		return false, "manzil yo'q", c
	}
	return true, "", c
}

// Agent - buyruqni SI agent işga tuşirganmi (muhit o'zgaruvçilari bo'yiça; taxminiy). Bo'ş - qölda.
func Agent() string {
	if a := strings.ToLower(strings.TrimSpace(os.Getenv("IRMOQ_AGENT"))); a != "" {
		if a == "none" || a == "manual" {
			return ""
		}
		if ValidTag(a) {
			return a
		}
		return "other"
	}
	// AI_AGENT - agentlar umumiy belgisi (masalan "claude-code_2-1-332_agent"): birinçi "_" gaça.
	if a := strings.ToLower(strings.TrimSpace(os.Getenv("AI_AGENT"))); a != "" {
		if i := strings.IndexByte(a, '_'); i > 0 {
			a = a[:i]
		}
		if ValidTag(a) {
			return a
		}
		return "other"
	}
	checks := []struct{ env, name string }{
		{"CLAUDECODE", "claude-code"},
		{"CLAUDE_CODE_ENTRYPOINT", "claude-code"},
		{"CURSOR_AGENT", "cursor"},
		{"GEMINI_CLI", "gemini-cli"},
		{"OPENCODE", "opencode"},
		{"CODEX_SANDBOX", "codex"},
		{"CODEX_MANAGED_BY_NPM", "codex"},
		{"AIDER_MODEL", "aider"},
		{"CLINE_ACTIVE", "cline"},
		{"ANTIGRAVITY_AGENT", "antigravity"},
	}
	for _, c := range checks {
		if os.Getenv(c.env) != "" {
			return c.name
		}
	}
	return ""
}

// ProjectID - loyiha ID: o'rnatiş ID va konfiguratsiya papkasining to'liq yo'lidan xeş (yo'lning özi yuborilmaydi).
// Dastur nomi (AppKey) maʼlum bo'lsa ProjectKeyID işlatiladi; bu - zaxira.
func ProjectID(installID, schemaDir string) string {
	if schemaDir == "" {
		return ""
	}
	abs, err := filepath.Abs(schemaDir)
	if err != nil {
		abs = schemaDir
	}
	abs = strings.ToLower(filepath.Clean(abs))
	s := sha256.Sum256([]byte(installID + "|" + abs))
	return hex.EncodeToString(s[:8])
}

// ProjectKeyID - loyiha ID dastur nomidan (2026-12-12): bitta dastur boşqa papkada yoki worktree'da yiğilsa ham
// bitta loyiha bo'lib sanaladi. variant (masalan "demo") bo'lsa alohida loyiha. Nomning özi yuborilmaydi.
func ProjectKeyID(installID, appKey, variant string) string {
	appKey = strings.ToLower(strings.TrimSpace(appKey))
	if appKey == "" {
		return ""
	}
	if variant != "" {
		appKey += "#" + strings.ToLower(variant)
	}
	s := sha256.Sum256([]byte(installID + "|app:" + appKey))
	return hex.EncodeToString(s[:8])
}

// Info - buyruq beradigan loyiha ma'lumoti.
type Info struct {
	// AppKey - dastur nomi (app.yaml update.product yoki sinonim); bo'ş bo'lsa loyiha papka yölidan aniqlanadi.
	AppKey string
	// Variant - dastur varianti ("demo"): şu dasturning alohida loyiha sifatida sanaladigan nusxasi.
	Variant   string
	SchemaDir string
	Category  string
	Objects   map[string]int
	// Daily - true bo'lsa şu loyiha uçun şu hodisa kuniga bir marta yuboriladi (check, run).
	Daily bool
}

// Track - hodisani fonda yuboradi (yoqiq bo'lsa). Birinçi marta "install" ham yuboriladi va ogohlantiriş çiqadi.
// Buyruq tugaşidan oldin Wait çaqirilsin (qisqa buyruqlar uçun).
func Track(event string, info Info) {
	if inTest() || envOff() || url() == "" {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	c, existed, err := Load()
	if err != nil || c.Disabled {
		return
	}
	var queue []Event
	changed := false
	if c.InstallID == "" {
		c.InstallID = newID()
		changed = true
	}
	if !c.NoticeShown {
		fmt.Fprintf(Out, "IRMOQ: anonim statistika yuboriladi (o'rnatiş, check/run/pack soni, versiya, OT, dastur sohasi va obyektlar\n"+
			"soni; ma'lumotlar, nomlar va yo'llar yuborilmaydi). Batafsil: %s\n"+
			"O'çiriş: irmoq telemetry off  (yoki IRMOQ_TELEMETRY=off)\n", DocURL)
		c.NoticeShown = true
		changed = true
	}
	base := Event{V: 1, Install: c.InstallID, Ver: version.Version, OS: runtime.GOOS, Arch: runtime.GOARCH, Agent: Agent(), Tag: tagOf(c)}
	if !existed {
		e := base
		e.Event = "install"
		queue = append(queue, e)
	}
	e := base
	e.Event = event
	e.Project = ProjectKeyID(c.InstallID, info.AppKey, info.Variant)
	if e.Project == "" {
		e.Project = ProjectID(c.InstallID, info.SchemaDir)
	}
	e.Category = info.Category
	e.Objects = nonZero(info.Objects)
	send := true
	if info.Daily {
		key := event + ":" + e.Project
		today := time.Now().Format("2006-01-02")
		if c.LastSent[key] == today {
			send = false
		} else {
			if c.LastSent == nil {
				c.LastSent = map[string]string{}
			}
			c.LastSent[key] = today
			pruneLast(c.LastSent, today)
			changed = true
		}
	}
	if send {
		queue = append(queue, e)
	}
	if changed {
		_ = Save(c)
	}
	if len(queue) > 0 {
		wg.Add(1)
		go func() { // ketma-ket: "install" doim birinçi
			defer wg.Done()
			for _, ev := range queue {
				post(ev)
			}
		}()
	}
}

func tagOf(c Config) string {
	if t := strings.ToLower(strings.TrimSpace(os.Getenv("IRMOQ_TELEMETRY_TAG"))); ValidTag(t) {
		return t
	}
	return c.Tag
}

func nonZero(m map[string]int) map[string]int {
	out := map[string]int{}
	for k, v := range m {
		if v > 0 {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// pruneLast - kunlik çeklov yozuvlaridan eskilarini olib taşlaydi (fayl ösib ketmasin).
func pruneLast(m map[string]string, today string) {
	if len(m) <= 200 {
		return
	}
	keys := make([]string, 0, len(m))
	for k, v := range m {
		if v != today {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return m[keys[i]] < m[keys[j]] })
	for _, k := range keys[:len(m)-200] {
		delete(m, k)
	}
}

func post(ev Event) {
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url(), bytes.NewReader(b))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "irmoq/"+version.Version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

// Wait - fondagi yuborişlarni kutadi (ko'pi bilan d; tarmoq yo'q bo'lsa buyruq kutib qolmasin).
func Wait(d time.Duration) {
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
	}
}

// Sample - `irmoq telemetry show`: şu kompyuterdan yuboriladigan xabar namunasi.
func Sample() Event {
	c, _, _ := Load()
	id := c.InstallID
	if id == "" {
		id = "(birinçi işga tuşişda yaratiladi)"
	}
	return Event{V: 1, Event: "pack", Install: id, Project: "a1b2c3d4e5f60718", Ver: version.Version, OS: runtime.GOOS, Arch: runtime.GOARCH,
		Agent: Agent(), Tag: tagOf(c), Category: "savdo", Objects: map[string]int{"catalogs": 6, "documents": 10, "reports": 20}}
}
