//go:build webview && windows

package webview2

import (
	"errors"
	"reflect"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/webview/webview_go"
)

// Dasturning öz oynasi (standalone va launcher uçun bitta). Kutubxona oçilmagan oynani xato bilan qaytarmaydi, unga
// birinçi murojaatda esa jarayon yiqiladi (0xc0000005, ushlab bölmaydi). Ikki holat bor (O235):
//   - oyna WebView2 tayyor bölguniça yopildi: webview_create NULL qaytaradi, birinçi SetTitle yiqiladi;
//   - oyna bor, lekin WebView2 işga tuşmadi: içki m_webview NULL, birinçi Bind yoki Navigate yiqiladi.
//
// Ikkalasi ham oynaga murojaatdan OLDIN tekşiriladi.

// ErrNotOpened - WebView2 oynasi oçilmadi; çaqiruvçi brauzerga ötadi.
var ErrNotOpened = errors.New("WebView2 oynasi oçilmadi")

// openPauses - qayta urinişlar orasidagi kutiş: yangilanayotgan yoki hozirgina yopilgan WebView2 bir-ikki soniyada tayyor böladi.
var openPauses = []time.Duration{time.Second, 2 * time.Second}

// Open - sahifani dasturning öz oynasida oçadi; yopilguniça bloklaydi. Foydalanuvçi oynani yuklanmasdan yopsa ham nil.
func Open(url, title string) error {
	runtime.LockOSThread() // oyna va uning xabarlari bitta oqimga boğliq
	defer runtime.UnlockOSThread()
	for i := 0; ; i++ {
		err := openOnce(url, title)
		if err == nil || i == len(openPauses) {
			return err
		}
		time.Sleep(openPauses[i])
	}
}

func openOnce(url, title string) error {
	w := webview.New(false)
	// webview_go NULL dastakni ham oddiy obyekt qilib qaytaradi, dastakning özi esa yopiq maydonda.
	if reflect.ValueOf(w).Elem().Field(0).IsNil() {
		return nil // oyna çiqqan edi, uni foydalanuvçi yopgan: komponent borligini Ready oldindan tekşiradi
	}
	defer w.Destroy()
	if !started(w.Window()) {
		return ErrNotOpened
	}
	w.SetTitle(title)
	// Sarlavha sozlamasi (2026-12-16, "Название программы и окна"): WebView2 oynasi document.title ni olmaydi,
	// şuning uçun UI sozlangan sarlavhani şu funksiya orqali beradi. Boğlangan funksiya UI oqimidan taşqarida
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
	return nil
}

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	procFindWindowEx  = user32.NewProc("FindWindowExW")
	procGetWindowLong = user32.NewProc("GetWindowLongW")
)

// started - WebView2 oynaga ulandimi. Kutubxona sahifa oynasini ("webview_widget") faqat hammasi tayyor bölgaç körsatadi.
func started(window unsafe.Pointer) bool {
	widget, _, _ := procFindWindowEx.Call(uintptr(window), 0, uintptr(unsafe.Pointer(utf16("webview_widget"))), 0)
	if widget == 0 {
		return false
	}
	const gwlStyle, wsVisible = -16, 0x10000000
	index := int32(gwlStyle)
	style, _, _ := procGetWindowLong.Call(widget, uintptr(index))
	return style&wsVisible != 0
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s) // doimiy matn, NUL yöq
	return p
}
