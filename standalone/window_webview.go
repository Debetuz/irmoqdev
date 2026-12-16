//go:build webview && windows

package standalone

import (
	"os"
	"syscall"
	"unsafe"

	"github.com/Debetuz/irmoqdev/internal/webview2"
	"github.com/webview/webview_go"
)

// window_webview.go — launcher/window_webview.go'ning ataylab nusxasi
// (peer paketlar, AGENTS.md qoida 2, 2026-09-27). FAQAT `-tags webview`
// (CGO_ENABLED=1 + GCC) bilan yig'ilganda kompilyatsiya qilinadi — standart
// build bunga umuman tegmaydi. Ichki ravishda `Main()` tomonidan
// chaqiriladi (OYNA YOPILGUNCHA BLOKLAYDI — Win32'ning "asosiy goroutine"
// talabiga mos, qarang launcher/window_webview.go'dagi bir xil izoh).

func nativeWindowSupported() bool { return true }

// mbFront - MB_SETFOREGROUND | MB_TOPMOST (2026-12-12): xabar oynasi boşqa oynalar orqasida qolmasin - aks holda
// konsolsiz dastur javob kutib jim osilib qolardi.
const mbFront = 0x10000 | 0x40000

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
	_, _, _ = messageBoxW.Call(0, uintptr(unsafe.Pointer(msgPtr)), uintptr(unsafe.Pointer(titlePtr)), mbIconError|mbFront)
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
	r, _, _ := messageBoxW.Call(0, uintptr(unsafe.Pointer(msgPtr)), uintptr(unsafe.Pointer(titlePtr)), mbYesNo|mbIconWarning|mbFront)
	return r == idYes
}

func openNativeWindow(url, title, dbPath string) error {
	// 2026-12-12: WebView2 (örnatilgan yoki dastur yonidagi papka) - öz oynasi. Yöq bo'lsa - sörovsiz Edge/Chrome
	// ilova oynasi (appwindow_windows.go). U ham yöq bo'lsa - WebView2 ni örnatiş taklifi, rad etilsa oddiy brauzer.
	// IRMOQ_WINDOW=app - doim Edge/Chrome ilova oynasi (sinov va WebView2 bilan muammo bo'lgan kompyuterlar uçun).
	if os.Getenv("IRMOQ_WINDOW") == "app" && appBrowser() != "" {
		return openAppWindow(url, dbPath)
	}
	if !webview2.Ready(title) {
		if appBrowser() != "" {
			return openAppWindow(url, dbPath)
		}
		if !webview2.EnsureInteractive(title) {
			return errWebView2Missing
		}
	}
	runWebView(url, title)
	return nil
}

// openWebViewFallback - Edge ilova oynasi oçilmaganda (appwindow_check.go): WebView2 ni taklif qiladi (yoki dastur
// yonidagi papkani ulaydi) va öz oynasini oçadi. Komponent bo'lmasa xato - çaqiruvçi xabar körsatib yopiladi.
func openWebViewFallback(url, title string) error {
	if !webview2.EnsureInteractive(title) {
		return errWebView2Missing
	}
	runWebView(url, title)
	return nil
}

// runWebView - WebView2 oynasi; yopilguniça bloklaydi.
func runWebView(url, title string) {
	w := webview.New(false)
	defer w.Destroy()
	w.SetTitle(title)
	// Sarlavha sozlamasi (2026-12-16, "Название программы и окна"): WebView2 oynasi document.title ni olmaydi,
	// shuning uchun UI sozlangan sarlavhani shu funksiya orqali beradi. Bog'langan funksiya UI oqimidan tashqarida
	// çaqirilişi mumkin - SetTitle Dispatch orqali.
	_ = w.Bind("irmoqSetWindowTitle", func(t string) {
		if len(t) > 200 {
			t = t[:200]
		}
		w.Dispatch(func() { w.SetTitle(t) })
	})
	w.SetSize(1280, 800, webview.HintNone)
	w.Navigate(url)
	w.Run()
}
