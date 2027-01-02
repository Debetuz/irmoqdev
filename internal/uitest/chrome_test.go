package uitest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Chrome'ni DevTools protokoli (CDP) orqali boşqariş. Taşqi kutubxona (chromedp, playwright) ATAYLAB yöq:
// loyihaga yangi bog'liqlik va Node qöşilmaydi. WebSocket mijozi - faqat şu yerga kerakli qismi (RFC 6455).

// ---------------------------------------------------------------------------
// WebSocket
// ---------------------------------------------------------------------------

type wsConn struct {
	c  net.Conn
	r  *bufio.Reader
	wm sync.Mutex
}

// wsHandshake - Chrome ulanişni qabul qilgandan keyin javobini kutiş muddati.
var wsHandshake = 10 * time.Second

func wsDial(raw string) (*wsConn, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	c, err := net.DialTimeout("tcp", u.Host, 5*time.Second)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Now().Add(wsHandshake)) // port oçiq, lekin Chrome javob bermasa ham qayta urinişga navbat kelsin
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		u.RequestURI(), u.Host, base64.StdEncoding.EncodeToString(key))
	r := bufio.NewReader(c)
	resp, err := http.ReadResponse(r, nil)
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		_ = c.Close()
		return nil, fmt.Errorf("websocket: %s", resp.Status)
	}
	_ = c.SetDeadline(time.Time{}) // keyingi xabarlar soatlab kutilişi mumkin
	return &wsConn{c: c, r: r}, nil
}

func (w *wsConn) write(op byte, p []byte) error {
	w.wm.Lock()
	defer w.wm.Unlock()
	b := []byte{0x80 | op}
	switch n := len(p); {
	case n < 126:
		b = append(b, 0x80|byte(n))
	case n < 1<<16:
		b = binary.BigEndian.AppendUint16(append(b, 0x80|126), uint16(n))
	default:
		b = binary.BigEndian.AppendUint64(append(b, 0x80|127), uint64(n))
	}
	var mask [4]byte
	_, _ = rand.Read(mask[:])
	b = append(b, mask[:]...)
	for i, x := range p {
		b = append(b, x^mask[i%4])
	}
	_, err := w.c.Write(b)
	return err
}

// read - bitta töliq xabar (bölaklangan bölsa yig'adi, ping'ga javob beradi).
func (w *wsConn) read() ([]byte, error) {
	var msg []byte
	for {
		var h [2]byte
		if _, err := io.ReadFull(w.r, h[:]); err != nil {
			return nil, err
		}
		n := uint64(h[1] & 0x7f)
		switch n {
		case 126:
			var e [2]byte
			if _, err := io.ReadFull(w.r, e[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(e[:]))
		case 127:
			var e [8]byte
			if _, err := io.ReadFull(w.r, e[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(e[:])
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(w.r, p); err != nil {
			return nil, err
		}
		switch op := h[0] & 0x0f; op {
		case 8:
			return nil, io.EOF
		case 9:
			_ = w.write(10, p)
			continue
		case 10:
			continue
		}
		msg = append(msg, p...)
		if h[0]&0x80 != 0 {
			return msg, nil
		}
	}
}

// ---------------------------------------------------------------------------
// Brauzer (barça testlarga bitta jarayon, har testga alohida "inkognito" kontekst)
// ---------------------------------------------------------------------------

type cdpMsg struct {
	ID        int64           `json:"id"`
	SessionID string          `json:"sessionId"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	Result    json.RawMessage `json:"result"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type chrome struct {
	cmd  *exec.Cmd
	dir  string
	ws   *wsConn
	mu   sync.Mutex
	next int64
	wait map[int64]chan cdpMsg
	subs map[string]func(cdpMsg) // sessionId -> hodisa
	dead chan struct{}           // ulaniş uzildi
	done chan struct{}           // jarayon tugadi
}

func chromePath() string {
	if p := os.Getenv("CHROME"); p != "" {
		return p
	}
	for _, n := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome", "msedge"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	for _, p := range []string{
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// chromeTries - Chrome sekin runner'da bir marta işga tuşmasa, brauzer testlarining hammasi yurmay qolmasin (2027-01-02, CI).
// Faqat işga tuşiriş takrorlanadi: yiqilgan test qayta yurmaydi.
const chromeTries = 2

func startChrome(bin string) (*chrome, error) {
	var errs []error
	for i := 1; i <= chromeTries; i++ {
		b, err := launchChrome(bin)
		if err == nil {
			return b, nil
		}
		errs = append(errs, fmt.Errorf("%d-uriniş: %w", i, err))
	}
	return nil, errors.Join(errs...)
}

func launchChrome(bin string) (*chrome, error) {
	dir, err := os.MkdirTemp("", "irmoq-uitest-")
	if err != nil {
		return nil, err
	}
	args := []string{
		"--headless=new", "--remote-debugging-port=0", "--user-data-dir=" + dir,
		"--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-background-networking",
		"--disable-gpu", "--window-size=1400,1000", "--lang=en-US",
		"--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", // mikrofon örniga signal (phone_test.go)
		// Internet yöq: testlar taşqi manbaga bog'liq bölmasin.
		"--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1",
	}
	if os.Getenv("CI") != "" {
		args = append(args, "--no-sandbox", "--disable-dev-shm-usage")
	}
	cmd := exec.Command(bin, append(args, "about:blank")...)
	// Chrome'ning öz xabarlari - faylga: kanal (pipe) bölsa, Wait uning bolalari yopilişini ham kutardi.
	logPath := filepath.Join(dir, "irmoq-stderr.txt")
	log, err := os.Create(logPath)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	cmd.Stderr = log
	err = cmd.Start()
	_ = log.Close()
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	b := &chrome{cmd: cmd, dir: dir, wait: map[int64]chan cdpMsg{}, subs: map[string]func(cdpMsg){}, dead: make(chan struct{}), done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(b.done) }()
	// Chrome tanlagan port va manzilni profil papkasidagi faylga yozadi (1-qator port, 2-qator yöl).
	var addr, exited string
	for i := 0; i < 300 && addr == "" && exited == ""; i++ {
		select {
		case <-b.done:
			exited = cmd.ProcessState.String()
		case <-time.After(100 * time.Millisecond):
		}
		if data, err := os.ReadFile(filepath.Join(dir, "DevToolsActivePort")); err == nil {
			if l := strings.Fields(string(data)); len(l) == 2 {
				addr = "ws://127.0.0.1:" + l[0] + l[1]
			}
		}
	}
	if addr == "" {
		err := errors.New("Chrome 30 soniyada tayyor bölmadi (DevToolsActivePort yöq)")
		if exited != "" {
			err = fmt.Errorf("Chrome port oçmay yopildi (%s)", exited)
		}
		if msg, _ := os.ReadFile(logPath); len(bytes.TrimSpace(msg)) > 0 {
			err = fmt.Errorf("%w: %s", err, bytes.ToValidUTF8(bytes.TrimSpace(msg[max(0, len(msg)-800):]), nil))
		}
		b.stop()
		return nil, err
	}
	if b.ws, err = wsDial(addr); err != nil {
		b.stop()
		return nil, err
	}
	go b.loop()
	return b, nil
}

func (b *chrome) loop() {
	defer close(b.dead)
	for {
		raw, err := b.ws.read()
		if err != nil {
			return
		}
		var m cdpMsg
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		b.mu.Lock()
		ch, sub := b.wait[m.ID], b.subs[m.SessionID]
		if m.ID != 0 {
			delete(b.wait, m.ID)
		}
		b.mu.Unlock()
		if m.ID != 0 {
			if ch != nil {
				ch <- m
			}
		} else if sub != nil {
			sub(m)
		}
	}
}

func (b *chrome) send(session, method string, params any) (chan cdpMsg, error) {
	ch := make(chan cdpMsg, 1)
	b.mu.Lock()
	b.next++
	id := b.next
	b.wait[id] = ch
	b.mu.Unlock()
	req := map[string]any{"id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	if session != "" {
		req["sessionId"] = session
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	return ch, b.ws.write(1, raw)
}

func (b *chrome) call(ctx context.Context, session, method string, params, out any) error {
	ch, err := b.send(session, method, params)
	if err != nil {
		return err
	}
	select {
	case m := <-ch:
		if m.Error != nil {
			return fmt.Errorf("%s: %s", method, m.Error.Message)
		}
		if out != nil {
			return json.Unmarshal(m.Result, out)
		}
		return nil
	case <-b.dead:
		return fmt.Errorf("%s: Chrome yopildi", method)
	case <-ctx.Done():
		return fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

func (b *chrome) stop() {
	if b.ws != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = b.call(ctx, "", "Browser.close", nil, nil)
		cancel()
	}
	select {
	case <-b.done:
	case <-time.After(5 * time.Second):
		_ = b.cmd.Process.Kill()
		<-b.done
	}
	for i := 0; i < 30 && os.RemoveAll(b.dir) != nil; i++ {
		time.Sleep(100 * time.Millisecond)
	}
}

// ---------------------------------------------------------------------------
// Sahifa
// ---------------------------------------------------------------------------

type page struct {
	t       *testing.T
	b       *chrome
	base    string
	session string

	mu     sync.Mutex
	errs   []string // konsol xatolari va ushlanmagan istisnolar
	allow  []string // kutilgan xatolar (matn bölagi)
	dialog []string // çiqqan confirm/alert matnlari (hammasi qabul qilinadi)
}

const waitFor = 15 * time.Second

// newPage - yangi izolyatsiyalangan sahifa. Test oxirida kutilmagan konsol xatosi bölsa test yiqiladi.
func newPage(t *testing.T, base string) *page {
	t.Helper()
	// Kaspersky antivirusi har sahifaga öz skriptini qöşadi (faqat dasturçi kompyuterida) - bizning xato emas.
	p := &page{t: t, b: browser, base: base, allow: []string{"kaspersky-labs.com"}}
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var bc struct {
		BrowserContextID string `json:"browserContextId"`
	}
	must(p.b.call(ctx, "", "Target.createBrowserContext", nil, &bc))
	var tg struct {
		TargetID string `json:"targetId"`
	}
	must(p.b.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank", "browserContextId": bc.BrowserContextID, "width": 1400, "height": 1000}, &tg))
	var at struct {
		SessionID string `json:"sessionId"`
	}
	must(p.b.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": tg.TargetID, "flatten": true}, &at))
	p.session = at.SessionID
	p.b.mu.Lock()
	p.b.subs[p.session] = p.event
	p.b.mu.Unlock()
	for _, d := range []string{"Page.enable", "Runtime.enable", "Log.enable"} {
		must(p.b.call(ctx, p.session, d, nil, nil))
	}
	if os.Getenv("IRMOQ_UITEST_FONT") == "wide" { // hamma testni Linux'dagi kabi keng şriftda yurgiziş
		p.wideFont()
	}
	t.Cleanup(func() {
		if errs := p.unexpected(); len(errs) > 0 {
			t.Errorf("brauzer konsolida kutilmagan xatolar:\n  %s", strings.Join(errs, "\n  "))
		}
		if t.Failed() {
			p.screenshot()
		}
		ctx, cancel := context.WithTimeout(context.Background(), waitFor)
		defer cancel()
		_ = p.b.call(ctx, "", "Target.disposeBrowserContext", map[string]any{"browserContextId": bc.BrowserContextID}, nil)
		p.b.mu.Lock()
		delete(p.b.subs, p.session)
		p.b.mu.Unlock()
	})
	return p
}

// wideFont - keyingi oçiladigan sahifalarda interfeys DejaVu Sans'da: Segoe UI yöq kompyuterda (Linux, CI) Chrome şuni tanlaydi,
// matn undan taxminan 15% kengroq çiqadi. Windows'da ham eni sig'işini tekşiriş uçun.
func (p *page) wideFont() {
	p.t.Helper()
	var js strings.Builder
	for weight, file := range map[string]string{"400": "DejaVuSans.ttf", "700": "DejaVuSans-Bold.ttf"} {
		b, err := os.ReadFile(filepath.Join("..", "printdoc", "fonts", file))
		if err != nil {
			p.t.Fatal(err)
		}
		fmt.Fprintf(&js, `document.fonts.add(new FontFace("Segoe UI Variable Text", Uint8Array.from(atob(%q), (c) => c.charCodeAt(0)).buffer, { weight: %q }));`,
			base64.StdEncoding.EncodeToString(b), weight)
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	if err := p.b.call(ctx, p.session, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": js.String()}, nil); err != nil {
		p.t.Fatal(err)
	}
}

func (p *page) event(m cdpMsg) {
	add := func(s string) {
		p.mu.Lock()
		p.errs = append(p.errs, s)
		p.mu.Unlock()
	}
	switch m.Method {
	case "Page.javascriptDialogOpening":
		var d struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(m.Params, &d)
		p.mu.Lock()
		p.dialog = append(p.dialog, d.Message)
		p.mu.Unlock()
		_, _ = p.b.send(p.session, "Page.handleJavaScriptDialog", map[string]any{"accept": true})
	case "Runtime.exceptionThrown":
		var d struct {
			ExceptionDetails struct {
				Text      string `json:"text"`
				Exception struct {
					Description string `json:"description"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		}
		_ = json.Unmarshal(m.Params, &d)
		add(d.ExceptionDetails.Text + " " + d.ExceptionDetails.Exception.Description)
	case "Runtime.consoleAPICalled":
		var d struct {
			Type string `json:"type"`
			Args []struct {
				Value       any    `json:"value"`
				Description string `json:"description"`
			} `json:"args"`
		}
		_ = json.Unmarshal(m.Params, &d)
		if d.Type == "error" {
			add(fmt.Sprintf("console.error %v", d.Args))
		}
	case "Log.entryAdded":
		var d struct {
			Entry struct {
				Level string `json:"level"`
				Text  string `json:"text"`
				URL   string `json:"url"`
			} `json:"entry"`
		}
		_ = json.Unmarshal(m.Params, &d)
		if d.Entry.Level == "error" {
			add(d.Entry.Text + " " + d.Entry.URL)
		}
	}
}

// expectError - şu matnli konsol xatosi kutilgan (masalan rad etilgan sörovning 422 yozuvi).
func (p *page) expectError(parts ...string) {
	p.mu.Lock()
	p.allow = append(p.allow, parts...)
	p.mu.Unlock()
}

func (p *page) unexpected() (out []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
next:
	for _, e := range p.errs {
		for _, a := range p.allow {
			if strings.Contains(e, a) {
				continue next
			}
		}
		out = append(out, e)
	}
	return out
}

// eval - sahifada JS ifodasini bajaradi (Promise kutiladi), natijani out'ga yozadi.
func (p *page) eval(expr string, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	var r struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := p.b.call(ctx, p.session, "Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true, "awaitPromise": true}, &r); err != nil {
		return err
	}
	if r.ExceptionDetails != nil {
		return fmt.Errorf("JS: %s %s", r.ExceptionDetails.Text, r.ExceptionDetails.Exception.Description)
	}
	if out == nil || len(r.Result.Value) == 0 {
		return nil
	}
	return json.Unmarshal(r.Result.Value, out)
}

func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// until - ifoda rost bölguniça kutadi. Sahifa yangilanayotgan paytdagi JS xatosi - "hali emas".
func (p *page) until(what, expr string) {
	p.t.Helper()
	var last error
	for end := time.Now().Add(waitFor); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		var ok bool
		if last = p.eval("(async () => !!(await ("+expr+")))()", &ok); last == nil && ok {
			return
		}
	}
	var text string
	_ = p.eval("location.href + '\\n' + document.body.innerText.slice(0, 1500)", &text)
	p.t.Fatalf("kutilgan holat bölmadi: %s (oxirgi xato: %v)\nsahifa: %s", what, last, text)
}

func (p *page) str(expr string) string {
	p.t.Helper()
	var s string
	if err := p.eval("String("+expr+")", &s); err != nil {
		p.t.Fatal(err)
	}
	return s
}

// open - manzilni oçadi. Faqat "#..." özgarsa ham sahifa töliq yuklanadi (testlar bir-biriga bog'liq bölmasin).
func (p *page) open(path string) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	for _, u := range []string{"about:blank", p.base + path} {
		var r struct {
			ErrorText string `json:"errorText"`
		}
		if err := p.b.call(ctx, p.session, "Page.navigate", map[string]any{"url": u}, &r); err != nil || r.ErrorText != "" {
			p.t.Fatalf("%s oçilmadi: %v %s", u, err, r.ErrorText)
		}
	}
	p.until(path+" yuklandi", "location.href !== 'about:blank' && document.readyState === 'complete'")
}

// discard - formada yozilgani ataylab taşlab ketiladi: busiz sahifadan çiqiş (open) saqlanmagan özgariş uçun töxtatiladi.
func (p *page) discard() {
	p.t.Helper()
	p.until("yozilgani taşlandi", `(dirtyGuard = null, true)`)
}

func (p *page) mouse(kind string, x, y float64) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	arg := map[string]any{"type": kind, "x": x, "y": y}
	if kind != "mouseMoved" {
		arg["button"], arg["clickCount"] = "left", 1
	}
	if err := p.b.call(ctx, p.session, "Input.dispatchMouseEvent", arg, nil); err != nil {
		p.t.Fatal(err)
	}
}

// click - element (JS ifodasi) körinib, faol bölguniça kutadi va HAQIQIY siçqonça bosişini yuboradi: element
// boşqa narsa (oyna, panel) ostida qolgan bölsa test yiqiladi - foydalanuvçi ham bosa olmasdi.
func (p *page) click(what, el string) {
	p.t.Helper()
	probe := `(() => { const e = ` + el + `; if (!e || e.disabled) return null;
	  e.scrollIntoView({block: "center", inline: "nearest"});
	  const r = e.getBoundingClientRect(); if (!r.width || !r.height) return null;
	  const x = r.left + Math.min(r.width / 2, 40), y = r.top + r.height / 2, hit = document.elementFromPoint(x, y);
	  return hit && (hit === e || e.contains(hit) || (e.labels && [...e.labels].some((l) => l.contains(hit)))) ? [x, y] : null; })()`
	var prev, at []float64
	for end := time.Now().Add(waitFor); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		at = nil
		if p.eval(probe, &at) != nil || len(at) != 2 {
			prev = nil
			continue
		}
		if len(prev) == 2 && prev[0] == at[0] && prev[1] == at[1] { // joyi barqaror (çizilib böldi)
			p.mouse("mouseMoved", at[0], at[1])
			p.mouse("mousePressed", at[0], at[1])
			p.mouse("mouseReleased", at[0], at[1])
			return
		}
		prev = at
	}
	p.until(what+" bosiladigan holatda", probe)
	p.t.Fatalf("%s: joyi barqaror emas", what)
}

// fill - maydonga bosib, eski matnni belgilab, yangisini klaviatura kiritişi sifatida yozadi.
func (p *page) fill(what, el, text string) {
	p.t.Helper()
	p.click(what, el)
	if err := p.eval("document.activeElement.select && document.activeElement.select()", nil); err != nil {
		p.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	if err := p.b.call(ctx, p.session, "Input.insertText", map[string]any{"text": text}, nil); err != nil {
		p.t.Fatal(err)
	}
}

// size - oyna ölçami (masalan 1366x768 noutbuk, 360x800 telefon).
func (p *page) size(w, h int) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	if err := p.b.call(ctx, p.session, "Emulation.setDeviceMetricsOverride", map[string]any{"width": w, "height": h, "deviceScaleFactor": 1, "mobile": false}, nil); err != nil {
		p.t.Fatal(err)
	}
}

// pdf - sahifaning brauzer çop etgan natijasi (Ctrl+P), sahifa ölçami CSS'dan.
func (p *page) pdf() []byte {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	var r struct {
		Data []byte `json:"data"`
	}
	if err := p.b.call(ctx, p.session, "Page.printToPDF", map[string]any{"preferCSSPageSize": true, "printBackground": true}, &r); err != nil {
		p.t.Fatal(err)
	}
	return r.Data
}

// screenshot - yiqilgan test rasmi: IRMOQ_UITEST_ARTIFACTS papkasiga (CI uni yuklaydi).
func (p *page) screenshot(suffix ...string) {
	dir := os.Getenv("IRMOQ_UITEST_ARTIFACTS")
	if dir == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	var r struct {
		Data []byte `json:"data"`
	}
	if err := p.b.call(ctx, p.session, "Page.captureScreenshot", map[string]any{"format": "png"}, &r); err != nil {
		p.t.Logf("skrinşot olinmadi: %v", err)
		return
	}
	name := filepath.Join(dir, strings.Join(append([]string{strings.ReplaceAll(p.t.Name(), "/", "_")}, suffix...), "-")+".png")
	if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(name, r.Data, 0o644)); err != nil {
		p.t.Log(err)
		return
	}
	p.t.Logf("skrinşot: %s", name)
}
