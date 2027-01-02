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
	"golang.org/x/sys/windows"
)

// Dasturning öz oynasi (standalone va launcher uçun bitta). Kutubxona oçilmagan oynani xato bilan qaytarmaydi, unga
// birinçi murojaatda esa jarayon yiqiladi (0xc0000005, ushlab bölmaydi). Uç holat bor (O235):
//   - oyna WebView2 tayyor bölguniça yopildi: webview_create NULL qaytaradi, birinçi SetTitle yiqiladi;
//   - oyna bor, lekin WebView2 işga tuşmadi: içki m_webview NULL, birinçi Bind yoki Navigate yiqiladi;
//   - WebView2 javob bermadi (masalan maʼlumot papkasi band, ERROR_INVALID_STATE): webview_create böş oyna bilan abadiy kutadi;
//   - dastur yonidagi WebView2 papkasi buzuq: webview_create oynasiz abadiy kutadi, WM_QUIT ham uni töxtatmaydi.
//
// Birinçi ikkitasi oynaga murojaatdan OLDIN tekşiriladi, uçinçisini startLimit töxtatadi, törtinçisini Open kutmaydi.

// ErrNotOpened - WebView2 oynasi oçilmadi; çaqiruvçi brauzerga ötadi.
var ErrNotOpened = errors.New("WebView2 oynasi oçilmadi")

// openPauses - qayta urinişlar orasidagi kutiş: yangilanayotgan yoki hozirgina yopilgan WebView2 bir-ikki soniyada tayyor böladi.
var openPauses = []time.Duration{time.Second, 2 * time.Second}

// startLimit - hamma urinişlarga birga beriladigan vaqt. Sovuq diskda birinçi işga tuşiş bir neça soniya oladi.
var startLimit = 30 * time.Second

// stuckAfter - startLimit dan keyin yana şunça kutiladi: şundan keyin ham qaytmagan çaqiruv heç qaçon qaytmaydi.
const stuckAfter = 3 * time.Second

// Open - sahifani dasturning öz oynasida oçadi; yopilguniça bloklaydi. Foydalanuvçi oynani yuklanmasdan yopsa ham nil.
func Open(url, title string) error {
	done, opened := make(chan error, 1), make(chan struct{})
	go func() {
		// Oyna va uning xabarlari bitta oqimga boğliq. Oqim böşatilmaydi, goroutine bilan birga tugaydi: WebView2 ning keçikkan
		// javobi yopilgan oynaning xotirasiga bormaydi.
		runtime.LockOSThread()
		done <- open(url, title, func() { close(opened) })
	}()
	stuck := time.NewTimer(startLimit + stuckAfter)
	defer stuck.Stop()
	select {
	case err := <-done:
		return err
	case <-opened:
		return <-done
	case <-stuck.C:
		return ErrNotOpened
	}
}

// open - opened oyna tayyor bölgaç bir marta çaqiriladi.
func open(url, title string, opened func()) error {
	deadline := time.Now().Add(startLimit)
	for _, pause := range openPauses {
		if err := openOnce(url, title, time.Until(deadline), opened); err == nil || time.Until(deadline) <= pause {
			return err
		}
		time.Sleep(pause)
	}
	return openOnce(url, title, time.Until(deadline), opened)
}

func openOnce(url, title string, limit time.Duration, opened func()) error {
	thread := windows.GetCurrentThreadId()
	timer := time.AfterFunc(limit, func() { _, _, _ = procPostThreadMessage.Call(uintptr(thread), wmQuit, 0, 0) })
	w := webview.New(false)
	late := !timer.Stop()
	// webview_go NULL dastakni ham oddiy obyekt qilib qaytaradi, dastakning özi esa yopiq maydonda.
	if reflect.ValueOf(w).Elem().Field(0).IsNil() {
		return nil // oyna çiqqan edi, uni foydalanuvçi yopgan: komponent borligini Ready oldindan tekşiradi
	}
	defer w.Destroy()
	if late || !started(w.Window()) {
		return ErrNotOpened
	}
	opened()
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

const wmQuit = 0x12 // kutubxonaning kutiş siklini töxtatadi

var (
	user32                = syscall.NewLazyDLL("user32.dll")
	procFindWindowEx      = user32.NewProc("FindWindowExW")
	procGetWindowLong     = user32.NewProc("GetWindowLongW")
	procPostThreadMessage = user32.NewProc("PostThreadMessageW")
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
