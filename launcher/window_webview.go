//go:build webview

package launcher

import (
	"errors"

	"github.com/webview/webview_go"
	"golang.org/x/sys/windows/registry"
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
var errWebView2Missing = errors.New("Microsoft Edge WebView2 Runtime topilmadi (https://developer.microsoft.com/microsoft-edge/webview2/ dan o'rnating) — standart brauzerga o'tildi")

// webView2RuntimeInstalled — Microsoft hujjatlashtirgan usul: WebView2
// Runtime o'rnatilganda reestrga o'z versiyasini ({F3017226-...} GUID,
// "Evergreen" runtime uchun barqaror) yozadi. `webview.New()`ni runtime
// yo'q holatda chaqirish C++ tomonida istisno tashlaydi (webview.h'ning o'z
// izohi — "throw exceptions") — bu Cgo chegarasidan xavfsiz o'tmaydi
// (jarayon qulab tushishi mumkin), shuning uchun BUNI OLDINDAN, reestr
// orqali (CGO'siz, `golang.org/x/sys/windows/registry`) tekshiramiz.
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
