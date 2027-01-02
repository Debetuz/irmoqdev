//go:build webview && windows

package webview2

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	openURLVar   = "IRMOQ_TEST_OPEN_URL"
	openCloseVar = "IRMOQ_TEST_CLOSE_EARLY"
	dllDirVar    = "IRMOQ_TEST_DLL_DIR"
	limitVar     = "IRMOQ_TEST_START_LIMIT"
)

// TestMain - oynani bola jarayon oçadi: kutubxona yiqilsa butun jarayon tugaydi, test esa buni körişi kerak.
func TestMain(m *testing.M) {
	if u := os.Getenv(openURLVar); u != "" {
		// Rasmiy loader muhit özgaruvçilarini taniydi (fixed_windows.go): sinov öz papkalari bilan işlaydi.
		dir, _ := syscall.UTF16PtrFromString(os.Getenv(dllDirVar))
		if r, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("SetDllDirectoryW").Call(uintptr(unsafe.Pointer(dir))); r == 0 {
			fmt.Println("SetDllDirectoryW:", err)
			os.Exit(4)
		}
		if os.Getenv(openCloseVar) != "" {
			go closeWindow(os.Getpid())
		}
		if d, err := time.ParseDuration(os.Getenv(limitVar)); err == nil {
			startLimit = d
		}
		go diag()
		began := time.Now()
		if err := Open(u, "IRMOQ test"); err != nil {
			fmt.Println("XATO:", err, errors.Is(err, ErrNotOpened), time.Since(began).Round(100*time.Millisecond))
			os.Exit(3)
		}
		fmt.Println("YOPILDI")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func diag() {
	began := time.Now()
	get := user32.NewProc("GetWindowThreadProcessId")
	cls, txt, vis, next := user32.NewProc("GetClassNameW"), user32.NewProc("GetWindowTextW"), user32.NewProc("IsWindowVisible"), user32.NewProc("GetWindow")
	hung := user32.NewProc("IsHungAppWindow")
	for range 8 {
		time.Sleep(2500 * time.Millisecond)
		fmt.Println("DIAG t", time.Since(began).Round(100*time.Millisecond))
		h, _, _ := user32.NewProc("GetTopWindow").Call(0)
		for h != 0 {
			var pid uint32
			tid, _, _ := get.Call(h, uintptr(unsafe.Pointer(&pid)))
			if int(pid) == os.Getpid() {
				a, b := make([]uint16, 128), make([]uint16, 128)
				_, _, _ = cls.Call(h, uintptr(unsafe.Pointer(&a[0])), 128)
				_, _, _ = txt.Call(h, uintptr(unsafe.Pointer(&b[0])), 128)
				v, _, _ := vis.Call(h)
				hg, _, _ := hung.Call(h)
				fmt.Printf("DIAG w %s|%s|vis=%d|tid=%d|hung=%d\n", syscall.UTF16ToString(a), syscall.UTF16ToString(b), v, tid, hg)
			}
			h, _, _ = next.Call(h, 2)
		}
	}
	out, _ := exec.Command("powershell", "-NoProfile", "-Command", "Get-Process msedgewebview2,WerFault -ErrorAction SilentlyContinue | Group-Object ProcessName | % { $_.Name + ' ' + $_.Count }; $p = Get-Process -Id "+fmt.Sprint(os.Getpid())+"; $p.Threads | ? { $_.ThreadState -eq 'Wait' } | Group-Object WaitReason | % { $_.Name + ' ' + $_.Count }; (Get-ItemProperty 'HKLM:\\SOFTWARE\\WOW6432Node\\Microsoft\\EdgeUpdate\\Clients\\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}').pv; $p.Modules | % { $_.ModuleName } | Out-String").CombinedOutput()
	fmt.Println("DIAG", string(out))
}

// closeWindow - jarayonning oynasi çiqişi bilan foydalanuvçidek yopadi.
func closeWindow(pid int) {
	class := utf16("webview")
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		var h uintptr
		for {
			h, _, _ = procFindWindowEx.Call(0, h, uintptr(unsafe.Pointer(class)), 0)
			if h == 0 {
				break
			}
			var owner uint32
			_, _, _ = user32.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&owner)))
			if int(owner) == pid {
				_, _, _ = user32.NewProc("PostMessageW").Call(h, 0x10, 0, 0) // WM_CLOSE
				return
			}
		}
	}
}

// child - Open ni bajaradigan jarayon.
type child struct {
	cmd *exec.Cmd
	ctx context.Context
	out bytes.Buffer
}

func startChild(t *testing.T, url string, env ...string) *child {
	t.Helper()
	if !Installed() {
		t.Skip("WebView2 örnatilmagan")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	t.Cleanup(cancel)
	dir := tempDir(t)
	if err := os.WriteFile(filepath.Join(dir, "WebView2Loader.dll"), loaderDLL, 0o644); err != nil {
		t.Fatal(err)
	}
	c := &child{cmd: exec.CommandContext(ctx, exe), ctx: ctx}
	c.cmd.Env = append(append(os.Environ(), openURLVar+"="+url, dllDirVar+"="+dir, "WEBVIEW2_USER_DATA_FOLDER="+filepath.Join(dir, "data")), env...)
	c.cmd.Stdout, c.cmd.Stderr = &c.out, &c.out
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c *child) wait(t *testing.T) (string, int) {
	t.Helper()
	_ = c.cmd.Wait()
	if c.ctx.Err() != nil {
		t.Fatalf("oyna jarayoni tugamadi:\n%s", c.out.String())
	}
	return c.out.String(), c.cmd.ProcessState.ExitCode()
}

// tempDir - yopilgan brauzer jarayoni papkani biroz uşlab turadi va öçirilganini qayta oçişi mumkin, şuning uçun t.TempDir emas.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "irmoq-webview2-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); {
			err := os.RemoveAll(dir)
			time.Sleep(500 * time.Millisecond)
			if _, gone := os.Stat(dir); err == nil && os.IsNotExist(gone) {
				return
			}
		}
	})
	return dir
}

// Sahifa oçiladi, oyna yopilgaç Open xatosiz qaytadi.
func TestOpen(t *testing.T) {
	loaded := make(chan struct{}, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/ready" {
			loaded <- struct{}{}
			return
		}
		fmt.Fprint(w, `<script>irmoqSetWindowTitle("Savdo").then(() => fetch("/ready"))</script>`)
	}))
	defer srv.Close()
	c := startChild(t, srv.URL)
	go func() {
		select {
		case <-loaded:
			closeWindow(c.cmd.Process.Pid)
		case <-c.ctx.Done():
		}
	}()
	out, code := c.wait(t)
	if code != 0 || !strings.Contains(out, "YOPILDI") {
		t.Fatalf("çiqiş kodi %d:\n%s", code, out)
	}
}

// Foydalanuvçi oynani u tayyor bölmasdan yopdi: dastur yiqilmaydi, oddiy yopilgandek qaytadi.
func TestOpen_ClosedEarly(t *testing.T) {
	out, code := startChild(t, "about:blank", openCloseVar+"=1").wait(t)
	if code != 0 || !strings.Contains(out, "YOPILDI") {
		t.Fatalf("çiqiş kodi %d:\n%.2000s", code, out)
	}
}

// WebView2 javob bermaydi: maʼlumot papkasini boşqa sozlamali oyna band qilgan, kutubxona esa bunda abadiy kutadi.
func TestOpen_Stuck(t *testing.T) {
	data := "WEBVIEW2_USER_DATA_FOLDER=" + tempDir(t)
	loaded := make(chan struct{}, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { loaded <- struct{}{} }))
	defer srv.Close()
	busy := startChild(t, srv.URL, data, "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--force-dark-mode")
	select {
	case <-loaded:
	case <-busy.ctx.Done():
		t.Fatal("birinçi oyna oçilmadi")
	}
	out, code := startChild(t, "about:blank", data, limitVar+"=3s").wait(t)
	closeWindow(busy.cmd.Process.Pid)
	if code != 3 || !strings.Contains(out, "true 3s") {
		t.Errorf("çiqiş kodi %d, kutilgan 3, muddatda:\n%.2000s", code, out)
	}
	if out, code := busy.wait(t); code != 0 || !strings.Contains(out, "YOPILDI") {
		t.Errorf("birinçi oyna: çiqiş kodi %d:\n%.2000s", code, out)
	}
}

// WebView2 işga tuşmadi (papkasida brauzerning özi yöq): oyna bor, sahifa yöq. Open xato qaytaradi, çaqiruvçi brauzerga ötadi.
func TestOpen_NotStarted(t *testing.T) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\ClientState\`+clientGUID, registry.QUERY_VALUE)
	if err != nil {
		t.Skip("WebView2 papkasi topilmadi:", err)
	}
	defer k.Close()
	src, _, err := k.GetStringValue("EBWebView")
	if err != nil {
		t.Skip("WebView2 papkasi topilmadi:", err)
	}
	const client = `EBWebView\x64\EmbeddedBrowserWebView.dll`
	dll, err := os.ReadFile(filepath.Join(src, client))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(tempDir(t), client)
	if err := errors.Join(os.MkdirAll(filepath.Dir(dst), 0o755), os.WriteFile(dst, dll, 0o644)); err != nil {
		t.Fatal(err)
	}
	out, code := startChild(t, "about:blank", limitVar+"=10s", "WEBVIEW2_BROWSER_EXECUTABLE_FOLDER="+strings.TrimSuffix(dst, `\`+client)).wait(t)
	if code != 3 || !strings.Contains(out, "true") {
		t.Fatalf("çiqiş kodi %d, kutilgan 3:\n%.2000s", code, out)
	}
}
