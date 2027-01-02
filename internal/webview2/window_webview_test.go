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
		if err := Open(u, "IRMOQ test"); err != nil {
			fmt.Println("XATO:", err, errors.Is(err, ErrNotOpened))
			os.Exit(3)
		}
		fmt.Println("YOPILDI")
		os.Exit(0)
	}
	os.Exit(m.Run())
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

func openInChild(t *testing.T, url string, loaded <-chan struct{}, env ...string) (string, int) {
	t.Helper()
	if !Installed() {
		t.Skip("WebView2 örnatilmagan")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	dir := tempDir(t)
	if err := os.WriteFile(filepath.Join(dir, "WebView2Loader.dll"), loaderDLL, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(append(os.Environ(), openURLVar+"="+url, dllDirVar+"="+dir, "WEBVIEW2_USER_DATA_FOLDER="+filepath.Join(dir, "data")), env...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if loaded != nil {
		go func() {
			select {
			case <-loaded:
				closeWindow(cmd.Process.Pid)
			case <-ctx.Done():
			}
		}()
	}
	_ = cmd.Wait()
	if ctx.Err() != nil {
		t.Fatalf("oyna jarayoni tugamadi:\n%s", out.String())
	}
	return out.String(), cmd.ProcessState.ExitCode()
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
	out, code := openInChild(t, srv.URL, loaded)
	if code != 0 || !strings.Contains(out, "YOPILDI") {
		t.Fatalf("çiqiş kodi %d:\n%s", code, out)
	}
}

// Foydalanuvçi oynani u tayyor bölmasdan yopdi: dastur yiqilmaydi, oddiy yopilgandek qaytadi.
func TestOpen_ClosedEarly(t *testing.T) {
	out, code := openInChild(t, "about:blank", nil, openCloseVar+"=1")
	if code != 0 || !strings.Contains(out, "YOPILDI") {
		t.Fatalf("çiqiş kodi %d:\n%.2000s", code, out)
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
	out, code := openInChild(t, "about:blank", nil, "WEBVIEW2_BROWSER_EXECUTABLE_FOLDER="+strings.TrimSuffix(dst, `\`+client))
	if code != 3 || !strings.Contains(out, "true") {
		t.Fatalf("çiqiş kodi %d, kutilgan 3:\n%.2000s", code, out)
	}
}
