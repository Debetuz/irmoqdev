package standalone

import (
	"os/exec"
	"runtime"
)

// openBrowser — launcher/browser.go'dagi OpenBrowser'ning ataylab nusxasi
// (peer paket, CGO'siz — window_webview.go WebView2 Runtime topilmasa
// shu bilan fallback qiladi). URL'ni standart brauzerda ochadi.
func openBrowser(url string) {
	var err error
	switch runtime.GOOS {
	case "windows":
		err = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		err = exec.Command("open", url).Start()
	default:
		err = exec.Command("xdg-open", url).Start()
	}
	_ = err
}
