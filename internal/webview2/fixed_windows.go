//go:build windows

package webview2

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Fiksirlangan versiya (2026-12-12, "Fixed Version Runtime"): Microsoft tarqatadigan, örnatilmaydigan WebView2 papkasi.
// Mijoz kompyuterida örnatuvçi işlamasa (antivirus, internet yöq, huquq yöq) şu papka dastur yoniga qöyiladi va
// dastur komponentni örnatişsiz undan oladi. Papka o'z-o'zidan yangilanmaydi - örnatilgan komponent bo'lsa, u ustun.
//
// Qanday ulanadi: platforma işlatadigan webview kutubxonasining içki loaderi faqat örnatilgan komponentni qidiradi.
// Microsoft'ning rasmiy WebView2Loader.dll (SDK paketi, BSD litsenziyasi - loader/LICENSE.txt) WEBVIEW2_BROWSER_EXECUTABLE_FOLDER
// muhit özgaruvçisini taniydi; kutubxona esa loader DLL topilsa avval uni işlatadi. Şuning uçun DLL dasturga
// qöşilgan, faqat şu rejimda vaqtinçalik papkaga çiqariladi va DLL qidiruv yöliga qöşiladi (SetDllDirectoryW).

//go:embed loader/WebView2Loader_x64.dll
var loaderDLL []byte

// FixedEnvVar - papkani qölda körsatiş uçun muhit özgaruvçisi (dastur yonidagi papkadan ustun).
const FixedEnvVar = "IRMOQ_WEBVIEW2_DIR"

// FixedFolder - dastur yonidagi fiksirlangan WebView2 papkasi: IRMOQ_WEBVIEW2_DIR, keyin exe yonidagi "WebView2" yoki
// "Microsoft.WebView2.FixedVersionRuntime.*" papkasi (arxiv ikki qavatli oçilgan bo'lsa bir pastki papka ham).
// Topilmasa bo'ş.
func FixedFolder() string {
	var cands []string
	if v := strings.TrimSpace(os.Getenv(FixedEnvVar)); v != "" {
		cands = append(cands, v)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		cands = append(cands, filepath.Join(dir, "WebView2"))
		if m, _ := filepath.Glob(filepath.Join(dir, "Microsoft.WebView2.FixedVersionRuntime.*")); len(m) > 0 {
			cands = append(cands, m...)
		}
	}
	for _, c := range cands {
		if isFixedRuntime(c) {
			return c
		}
		if subs, _ := os.ReadDir(c); len(subs) > 0 {
			for _, s := range subs {
				if p := filepath.Join(c, s.Name()); s.IsDir() && isFixedRuntime(p) {
					return p
				}
			}
		}
	}
	return ""
}

// isFixedRuntime - papkada fiksirlangan runtime fayllari bormi (asosiy exe va x64 brauzer DLL).
func isFixedRuntime(dir string) bool {
	for _, f := range []string{"msedgewebview2.exe", filepath.Join("EBWebView", "x64", "EmbeddedBrowserWebView.dll")} {
		if st, err := os.Stat(filepath.Join(dir, f)); err != nil || st.IsDir() {
			return false
		}
	}
	return true
}

// UseFixed - papkani WebView2 manbai qiladi: Windows 10 talab qiladigan ruxsatlarni beradi, loader DLL ni ulaydi va
// muhit özgaruvçisini örnatadi. webview oynasi yaratilişidan OLDIN çaqiriladi.
func UseFixed(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := grantSandboxRead(abs); err != nil {
		return err
	}
	ldir, err := extractLoader()
	if err != nil {
		return err
	}
	p, err := syscall.UTF16PtrFromString(ldir)
	if err != nil {
		return err
	}
	if r, _, e := syscall.NewLazyDLL("kernel32.dll").NewProc("SetDllDirectoryW").Call(uintptr(unsafe.Pointer(p))); r == 0 {
		return fmt.Errorf("SetDllDirectoryW: %v", e)
	}
	return os.Setenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER", abs)
}

// stateDir - %LOCALAPPDATA%\IRMOQ\webview2 (loader DLL va ruxsat belgilari).
func stateDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	d := filepath.Join(base, "IRMOQ", "webview2")
	return d, os.MkdirAll(d, 0o755)
}

// extractLoader - loader DLL ni mazmuni xeşi nomli papkaga çiqaradi (bir marta; mavjud bo'lsa tegilmaydi).
func extractLoader() (string, error) {
	base, err := stateDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(loaderDLL)
	dir := filepath.Join(base, "loader-"+hex.EncodeToString(sum[:6]))
	file := filepath.Join(dir, "WebView2Loader.dll")
	if st, err := os.Stat(file); err == nil && st.Size() == int64(len(loaderDLL)) {
		return dir, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, loaderDLL, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, file); err != nil {
		_ = os.Remove(tmp)
		if st, e := os.Stat(file); e == nil && st.Size() == int64(len(loaderDLL)) {
			return dir, nil // boşqa nusxa allaqaçon çiqargan
		}
		return "", err
	}
	return dir, nil
}

// grantSandboxRead - Windows 10 da fiksirlangan versiya papkasiga "ALL APPLICATION PACKAGES" (S-1-15-2-1) va
// "ALL RESTRICTED APPLICATION PACKAGES" (S-1-15-2-2) uçun öqiş ruxsati kerak (Microsoft hujjati), aks holda
// renderer jarayoni işga tuşmaydi. Papka uçun bir marta bajariladi (belgi %LOCALAPPDATA% da).
func grantSandboxRead(dir string) error {
	base, err := stateDir()
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(strings.ToLower(dir)))
	mark := filepath.Join(base, "acl-"+hex.EncodeToString(sum[:8]))
	if _, err := os.Stat(mark); err == nil {
		return nil
	}
	cmd := exec.Command("icacls", dir, "/grant", "*S-1-15-2-1:(OI)(CI)(RX)", "/grant", "*S-1-15-2-2:(OI)(CI)(RX)", "/C", "/Q")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("papkaga ruxsat berib bo'lmadi (%s): %v %s", dir, err, strings.TrimSpace(string(out)))
	}
	return os.WriteFile(mark, []byte(dir), 0o644)
}
