//go:build !webview

package launcher

import "errors"

// errNativeWindowUnsupported — bu build (webview build tag'siz, standart
// `go build`, CGO_ENABLED=0) native oyna QILA OLMAYDI. Standart chiqish yo'li
// hamon tray + OpenBrowser (browser.go, mavjud, CGO'siz) — bu fayl faqat
// `NativeWindowSupported()`ni `false` qilib, chaqiruvchiga (cmd/irmoq-launcher)
// eski (o'zgarmagan) oqimni tanlashga imkon beradi.
var errNativeWindowUnsupported = errors.New("bu build native oyna qila olmaydi — `-tags webview` bilan CGO_ENABLED=1 va C kompilyator (GCC/MinGW) bilan qayta yig'ing")

// NativeWindowSupported — bu build (compile-time build tag orqali) native
// WebView2 oynasini ocha oladimi (qarang window_webview.go, OneBase'dagi
// onebase.exe/onebase-gui.exe ikki-bosqichli build naqshiga o'xshab).
func NativeWindowSupported() bool { return false }

// OpenNativeWindow — bu build'da HECH QACHON chaqirilmasligi kerak
// (chaqiruvchi avval NativeWindowSupported()ni tekshiradi), lekin xavfsizlik
// uchun aniq xato qaytaradi (jim muvaffaqiyat emas).
func OpenNativeWindow(url, title string) error {
	return errNativeWindowUnsupported
}
