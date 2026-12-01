//go:build webview && windows

package standalone

import (
	"errors"
	"syscall"
	"unsafe"

	"github.com/webview/webview_go"
	"golang.org/x/sys/windows/registry"
)

// window_webview.go — launcher/window_webview.go'ning ataylab nusxasi
// (peer paketlar, AGENTS.md qoida 2, 2026-09-27). FAQAT `-tags webview`
// (CGO_ENABLED=1 + GCC) bilan yig'ilganda kompilyatsiya qilinadi — standart
// build bunga umuman tegmaydi. Ichki ravishda `Main()` tomonidan
// chaqiriladi (OYNA YOPILGUNCHA BLOKLAYDI — Win32'ning "asosiy goroutine"
// talabiga mos, qarang launcher/window_webview.go'dagi bir xil izoh).

var errWebView2Missing = errors.New("Microsoft Edge WebView2 Runtime topilmadi (https://developer.microsoft.com/microsoft-edge/webview2/ dan o'rnating) — standart brauzerga o'tildi")

func nativeWindowSupported() bool { return true }

// webView2RuntimeInstalled — launcher/window_webview.go'dagi bilan bir xil
// reestr tekshiruvi (ataylab nusxa — izoh o'sha yerda batafsil).
func webView2RuntimeInstalled() bool {
	const clientGUID = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	roots := []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER}
	paths := []string{
		`SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + clientGUID,
		`SOFTWARE\Microsoft\EdgeUpdate\Clients\` + clientGUID,
	}
	for _, root := range roots {
		for _, path := range paths {
			k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			v, _, err := k.GetStringValue("pv")
			_ = k.Close()
			if err == nil && v != "" && v != "0.0.0.0" {
				return true
			}
		}
	}
	return false
}

// showErrorBox — Win32 MessageBox (CGO'siz — `syscall.NewLazyDLL`,
// webview_go'dan mustaqil). 2026-09-27'da HAQIQIY topilgan muammo: `-H
// windowsgui` bilan yig'ilgan .exe'da konsol UMUMAN yo'q — `fmt.Fprintf
// (os.Stderr, ...)` ikki marta bosib ochilganda HECH QAERGA ko'rinmaydi
// (masalan port band bo'lsa — "listen tcp ...: bind: ..." xatosi jim
// yo'qolib ketardi, foydalanuvchi "hech narsa chiqmadi" deb o'ylardi).
// Shuning uchun GUI yo'lida (`nativeWindowSupported()==true`) startup
// xatolari endi BU orqali ham ko'rsatiladi — jim yo'qolish yo'q.
func showErrorBox(title, msg string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	messageBoxW := user32.NewProc("MessageBoxW")
	titlePtr, err1 := syscall.UTF16PtrFromString(title)
	msgPtr, err2 := syscall.UTF16PtrFromString(msg)
	if err1 != nil || err2 != nil {
		return
	}
	const mbIconError = 0x10
	_, _, _ = messageBoxW.Call(0, uintptr(unsafe.Pointer(msgPtr)), uintptr(unsafe.Pointer(titlePtr)), mbIconError)
}

// askYesNo — Win32 "Ha/Yo'q" so'rovi (2026-12-01); true — "Ha".
func askYesNo(title, msg string) bool {
	user32 := syscall.NewLazyDLL("user32.dll")
	messageBoxW := user32.NewProc("MessageBoxW")
	titlePtr, err1 := syscall.UTF16PtrFromString(title)
	msgPtr, err2 := syscall.UTF16PtrFromString(msg)
	if err1 != nil || err2 != nil {
		return false
	}
	const mbYesNo, mbIconWarning, idYes = 0x4, 0x30, 6
	r, _, _ := messageBoxW.Call(0, uintptr(unsafe.Pointer(msgPtr)), uintptr(unsafe.Pointer(titlePtr)), mbYesNo|mbIconWarning)
	return r == idYes
}

func openNativeWindow(url, title string) error {
	if !webView2RuntimeInstalled() {
		return errWebView2Missing
	}
	w := webview.New(false)
	defer w.Destroy()
	w.SetTitle(title)
	w.SetSize(1280, 800, webview.HintNone)
	w.Navigate(url)
	w.Run()
	return nil
}
