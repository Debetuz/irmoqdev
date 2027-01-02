// Package conftest - konfiguratsiya testlari (`irmoq test`, B78, 2026-12-07; OneBase `onebase test` namunasi).
//
// Test - sxema papkasidagi `tests/<nom>.tengo` fayli. Har test o'zining VAQTINCHALIK SQLite bazasida
// (DDL, hisoblar rejasi, jamlanmalar) va jarayon ichidagi API serverida bajariladi: skript ma'lumotnoma,
// hujjat yaratadi, o'tkazadi, qoldiq va hisobotni o'qiydi - foydalanuvchi bilan BIR XIL yo'l (HTTP API),
// ichki funksiyalar chetlab o'tilmaydi. Rol ruxsatlari ham shu yo'l bilan (foydalanuvchi qo'shib, uning
// nomidan kirish) yoki rol ta'rifi bo'yicha (`assert.role_can`) tekshiriladi.
//
// Testlar sxema versiyasiga (hash) va qadoqlangan dasturga (`irmoq pack`) kirmaydi.
package conftest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Debetuz/irmoqdev/api"
	"github.com/Debetuz/irmoqdev/businesslogic"
	"github.com/Debetuz/irmoqdev/internal/appmigrate"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/storage/sqlite"
)

// Dir - testlar papkasi (sxema ildiziga nisbatan).
const Dir = "tests"

// Timeout - bitta test skriptining eng uzun vaqti.
var Timeout = 2 * time.Minute

// Check - bitta tekshiruv natijasi.
type Check struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
	Line    int    `json:"line,omitempty"` // test faylidagi qator
}

// Result - bitta test fayli natijasi.
type Result struct {
	Name     string        `json:"name"`
	File     string        `json:"file"`
	Checks   []Check       `json:"checks"`
	Error    string        `json:"error,omitempty"` // skript xatosi (sintaksis, ish vaqtidagi xato, vaqt tugashi)
	Duration time.Duration `json:"duration"`
}

// Passed - xatosiz, kamida bitta tekshiruv bor va hammasi o'tgan.
func (r Result) Passed() bool {
	if r.Error != "" || len(r.Checks) == 0 {
		return false
	}
	for _, c := range r.Checks {
		if !c.OK {
			return false
		}
	}
	return true
}

// Options - ishga tushirish sozlamalari.
type Options struct {
	SchemaDir string
	Overlays  []string       // qatlam papkalari (naşr): sxema ular bilan yuklanadi, testlari ham bajariladi
	Run       *regexp.Regexp // nil - hammasi; aks holda test nomi bo'yicha filtr
	Now       *time.Time     // test boşlanğiçidagi soat (oy va yil çegarasini tekşiriş uçun); nil - haqiqiy vaqt. clock.set uni almaştiradi
}

// Discover - `tests/` dagi *.tengo fayllari, ost papkalari bilan (alifbo tartibida). Avval ost papkadagi testlar jim
// tashlab ketilardi (C-F36).
func Discover(schemaDir string) ([]string, error) {
	root := filepath.Join(schemaDir, Dir)
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && p != root && strings.HasPrefix(d.Name(), "."):
			return fs.SkipDir
		case !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".tengo"):
			out = append(out, p)
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// TestName - test nomi: tests/ ga nisbatan yöl, kengaytmasiz ("fifo_sale", "sales/discount").
func TestName(schemaDir, file string) string {
	rel, err := filepath.Rel(filepath.Join(schemaDir, Dir), file)
	if err != nil {
		rel = filepath.Base(file)
	}
	return filepath.ToSlash(strings.TrimSuffix(rel, filepath.Ext(rel)))
}

// Run - sxemani yuklaydi va testlarni bajaradi. Xato faqat sxema yuklanmasa yoki testlar topilmasa.
func Run(ctx context.Context, opts Options) ([]Result, error) {
	dirs := append([]string{opts.SchemaDir}, opts.Overlays...)
	reg, err := metadata.LoadDirs(dirs...)
	if err != nil {
		return nil, fmt.Errorf("sxema yuklanmadi:\n%w", err)
	}
	var out []Result
	total := 0
	for _, d := range dirs {
		files, err := Discover(d)
		if err != nil {
			return nil, err
		}
		total += len(files)
		for _, f := range files {
			name := TestName(d, f)
			if opts.Run != nil && !opts.Run.MatchString(name) {
				continue
			}
			out = append(out, runFile(ctx, reg, name, f, opts.Now))
		}
	}
	if len(out) == 0 {
		if total == 0 {
			return nil, fmt.Errorf("testlar topilmadi: %s papkasida *.tengo fayl yo'q", filepath.Join(opts.SchemaDir, Dir))
		}
		return nil, fmt.Errorf("filtrga mos test yo'q (%d ta test bor)", total)
	}
	return out, nil
}

func runFile(ctx context.Context, reg *metadata.SchemaRegistry, name, file string, now *time.Time) Result {
	start := time.Now()
	res := Result{Name: name, File: file}
	src, err := os.ReadFile(file)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	e, cleanup, err := newEnv(reg)
	if err != nil {
		res.Error = "vaqtinchalik baza tayyorlanmadi: " + err.Error()
		return res
	}
	defer cleanup()
	e.now = now
	script := businesslogic.NewScript(reg, businesslogic.MarkCallLines(string(src), "assert", "assert_at"))
	for k, v := range e.globals() {
		if err := script.Add(k, v); err != nil {
			res.Error = err.Error()
			return res
		}
	}
	cctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	compiled, err := script.Compile()
	if err == nil {
		err = compiled.RunContext(cctx)
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			err = fmt.Errorf("test %s ichida tugamadi", Timeout)
		}
		res.Error = businesslogic.ExplainScriptError(err, string(src), reg.Modules).Error()
	}
	res.Checks = e.checks
	if res.Error == "" && len(res.Checks) == 0 {
		res.Error = "birorta ham tekşiruv bajarilmadi - `assert.*` qöşing (tekşiruvsiz test heç narsani isbotlamaydi)"
	}
	res.Duration = time.Since(start)
	return res
}

// env - bitta testning muhiti: vaqtinchalik baza, server, joriy foydalanuvchi, tekshiruvlar.
type env struct {
	reg    *metadata.SchemaRegistry
	srv    *api.Server
	ts     *httptest.Server
	client *http.Client
	token  string // joriy foydalanuvchi ("" - ochiq rejim yoki administrator)
	admin  string // test administratori tokeni (birinchi users.add dan keyin)
	lang   string // xabarlar tili (Accept-Language), "" - dastur tili
	users  map[string]bool
	mu     sync.Mutex
	now    *time.Time
	checks []Check
}

const testPassword = "irmoq-test-password-1"
const testAdmin = "test_admin"

func newEnv(reg *metadata.SchemaRegistry) (*env, func(), error) {
	dir, err := os.MkdirTemp("", "irmoq-conftest-*")
	if err != nil {
		return nil, nil, err
	}
	fail := func(err error) (*env, func(), error) {
		_ = os.RemoveAll(dir)
		return nil, nil, err
	}
	eng, err := sqlite.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		return fail(err)
	}
	ctx := context.Background()
	ddl, err := sqlite.GenerateDDL(reg)
	if err == nil {
		err = sqlite.ApplyDDL(ctx, eng.DB(), ddl.Statements())
	}
	if err == nil {
		err = sqlite.SeedAllChartsOfAccounts(ctx, eng.DB(), reg)
	}
	if err == nil {
		err = eng.ConfigureTotals(reg)
	}
	if err == nil { // dasturning yangi bazasidagi kabi (asosiy taşkilot va h.k. app.yaml `migrations:` da yaratiladi)
		err = appmigrate.Run(ctx, eng, reg, func(string, ...any) {})
	}
	if err != nil {
		_ = eng.Close()
		return fail(err)
	}
	e := &env{reg: reg, users: map[string]bool{}}
	srv := api.NewServer(reg, eng)
	srv.AuthPath = filepath.Join(dir, "auth.json")
	srv.Now = func() time.Time {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.now != nil {
			return *e.now
		}
		return time.Now()
	}
	e.srv = srv
	e.ts = httptest.NewServer(srv.Routes())
	e.client = e.ts.Client()
	return e, func() {
		e.ts.Close()
		_ = eng.Close()
		_ = os.RemoveAll(dir)
	}, nil
}

func (e *env) record(line int, name string, ok bool, msg string) {
	if name == "" {
		name = fmt.Sprintf("tekshiruv %d", len(e.checks)+1)
	}
	e.checks = append(e.checks, Check{Name: name, OK: ok, Message: msg, Line: line})
}

// call - API so'rovi joriy foydalanuvchi nomidan. Javob tanasi (JSON, sonlar matn) yoki xato.
func (e *env) call(method, path string, body any) (any, int, error) {
	var rd io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, e.ts.URL+path, rd)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if e.lang != "" {
		req.Header.Set("Accept-Language", e.lang)
	}
	if e.token != "" {
		req.Header.Set("Authorization", "Bearer "+e.token)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var v any
	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&v); err != nil {
			v = string(raw)
		}
	}
	v = normJSON(v)
	if resp.StatusCode >= 400 {
		msg := fmt.Sprintf("%s %s: %d", method, path, resp.StatusCode)
		if m, ok := v.(map[string]any); ok {
			if s, ok := m["error"].(string); ok {
				msg = s
			}
			if c, ok := m["code"].(string); ok && c != "" {
				msg += " [" + c + "]"
			}
		}
		return v, resp.StatusCode, errors.New(msg)
	}
	return v, resp.StatusCode, nil
}

// normJSON - json.Number -> matn (decimal aniqligi saqlanadi; butun sonlar ham matn - taqqoslash decimal bo'yicha).
func normJSON(v any) any {
	switch x := v.(type) {
	case json.Number:
		return x.String()
	case map[string]any:
		for k, val := range x {
			x[k] = normJSON(val)
		}
		return x
	case []any:
		for i, val := range x {
			x[i] = normJSON(val)
		}
		return x
	}
	return v
}

func pathEsc(s string) string { return url.PathEscape(s) }

func query(filter map[string]any) string {
	if len(filter) == 0 {
		return ""
	}
	q := url.Values{}
	for k, v := range filter {
		q.Set(k, fmt.Sprint(v))
	}
	return "?" + strings.ReplaceAll(q.Encode(), "+", "%20")
}

// ensureAdmin - birinchi users.add: test administratori yaratiladi (API birinchi foydalanuvchini majburan
// admin qiladi va kirishni yoqadi), keyingi so'rovlar uning nomidan.
func (e *env) ensureAdmin() error {
	if e.admin != "" {
		return nil
	}
	if _, _, err := e.call(http.MethodPost, "/api/v1/users", map[string]any{"name": testAdmin, "password": testPassword}); err != nil {
		return fmt.Errorf("test administratori yaratilmadi: %w", err)
	}
	tok, err := e.login(testAdmin)
	if err != nil {
		return err
	}
	e.admin, e.token = tok, tok
	return nil
}

func (e *env) login(name string) (string, error) {
	saved := e.token
	e.token = ""
	v, _, err := e.call(http.MethodPost, "/api/v1/auth/login", map[string]any{"username": name, "password": testPassword})
	e.token = saved
	if err != nil {
		return "", fmt.Errorf("%s nomidan kirib bo'lmadi: %w", name, err)
	}
	m, _ := v.(map[string]any)
	tok, _ := m["token"].(string)
	if tok == "" {
		return "", fmt.Errorf("%s: token qaytmadi", name)
	}
	return tok, nil
}
