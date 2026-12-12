//go:build webview

package launcher

import (
	"errors"

	"github.com/Debetuz/irmoqdev/internal/webview2"
	"github.com/webview/webview_go"
)

// window_webview.go — OneBase'dagi onebase-gui.exe'ning tengdoshi
// (2026-09-27, AGENTS.md/CLAUDE.md "Pure Go, CGO yo'q" qoidasiga TOR va
// ATAYLAB QURILGAN istisno — pastga qarang). Bu fayl FAQAT `-tags webview`
// bilan, CGO_ENABLED=1 va C kompilyator (GCC/MinGW) bo'lganda yig'iladi:
//
//	CGO_ENABLED=1 CC=<gcc.exe yo'li> go build -tags webview -ldflags="-H windowsgui" ./cmd/irmoq-launcher
//
// Standart `go build ./...` (CGO_ENABLED=0, build tag'siz — irmoqapi,
// irmoqdemo, irmoq-launcher, standalone, va butun yadro) BU FAYLGA UMUMAN
// TEGMAYDI — build tag uni butunlay chetlab o'tadi, GCC talab qilinmaydi.
// Faqat Launcher UCHUN ikkinchi, ixtiyoriy build variant sifatida mavjud —
// yadro paketlari (metadata/storage/businesslogic/posting/api) hamon
// 100% Pure Go, CGO'siz qoladi (bu qism o'zgarmadi).
//
// `github.com/webview/webview_go` Windows'da WebView2 (Edge Chromium)ni
// sarlavha-panelisiz oddiy oynaga o'raydi — bu HAQIQIY native GUI framework
// EMAS, faqat brauzer motorini oynaga joylashtiruvchi ko'prik (OneBase'ning
// o'zi ham aynan shu kutubxonadan foydalanadi).

// NativeWindowSupported — bu build (webview build tag bilan) native oyna
// qila oladi.
func NativeWindowSupported() bool { return true }

// errWebView2Missing — kompyuterda Microsoft Edge WebView2 Runtime YO'Q
// (2026-09-27'da qo'lda topilgan real muammo: `.exe`ni boshqa kompyuterga
// ko'chirib ishga tushirganda "очилмади" — sabab shu edi). Bu runtime —
// `.exe`ning O'ZIGA kiritilmagan, alohida Windows komponenti (odatda Edge
// bilan birga keladi, lekin ba'zi Windows nusxalarida, ayniqsa LTSC/Server
// tahrirlarida yo'q bo'lishi mumkin).
var errWebView2Missing = errors.New("Microsoft Edge WebView2 komponenti örnatilmagan — dastur brauzerda oçildi")

// OpenNativeWindow — WebView2 orqali native oyna ochadi va OYNA
// YOPILGUNCHA BLOKLAYDI. Win32'ning o'z talabi (OneBase'da ham xuddi shunday
// hujjatlashtirilgan): webview'ning ichki xabar tsikli albatta ASOSIY
// goroutine'da ishlashi SHART — shuning uchun chaqiruvchi (cmd/irmoq-launcher)
// buni ENG OXIRGI, bloklovchi chaqiruv sifatida ishlatishi kerak (systray
// bilan BIR VAQTDA emas — ikkalasi ham "asosiy oqim" talab qiladi).
//
// WebView2 Runtime yo'q bo'lsa — `errWebView2Missing` bilan DARHOL qaytadi
// (webview.New() umuman chaqirilmaydi, jarayon qulab tushish xavfi yo'q);
// chaqiruvchi bu xatoni ko'rib, brauzer fallback'iga o'tishi kerak.
func OpenNativeWindow(url, title string) error {
	// 2026-12-12: komponent yöq bo'lsa foydalanuvçidan sörab örnatiladi (internal/webview2); rad etilsa - brauzer.
	if !webview2.EnsureInteractive(title) {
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
