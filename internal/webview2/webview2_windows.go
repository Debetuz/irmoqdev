//go:build windows

// Package webview2 - Microsoft Edge WebView2 Runtime'ni tekşiriş va kerak bo'lsa foydalanuvçi roziligi bilan
// örnatiş (2026-12-12). Native oynali dasturlar (`irmoq pack -gui`, Launcher) şu komponent orqali oçiladi; u yöq
// kompyuterda avval brauzerga jim ötilardi va mijoz "WebView2 topilmadi" xabari bilan örnatuvçini özi qidirardi.
//
// Örnatiş: Microsoft'ning rasmiy Evergreen Bootstrapper'i (~2 MB) HTTPS orqali yuklanadi, işga tuşirişdan OLDIN
// Authenticode imzosi tekşiriladi (yaroqli va imzolovçi - Microsoft Corporation), keyin uning öz oynasi bilan
// işlaydi (u runtime'ni özi internetdan oladi). Administrator huquqi bo'lmasa joriy foydalanuvçiga örnatiladi.
// Örnatuvçi dastur içida saqlanmaydi: hajm ham, tarqatiş şartlari ham masala emas.
package webview2

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// BootstrapperURL - Microsoft'ning Evergreen Bootstrapper doimiy havolasi.
const BootstrapperURL = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

const (
	clientGUID    = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	maxSetupBytes = 20 << 20
)

// Installed - WebView2 Runtime örnatilganmi (mașina yoki joriy foydalanuvçi uçun; Microsoft tavsiya qilgan
// reestr tekşiruvi: EdgeUpdate\Clients\{GUID} "pv" qiymati) va oyna kutubxonasi uni topa oladimi.
func Installed() bool { return registered() && engineFound() }

// engineFound - oyna kutubxonasi (webview.h, find_installed_client) komponentni topadigan joy va eng kam versiya. U topolmasa
// oyna çiqmaydi va çaqiruv heç qaçon qaytmaydi, şuning uçun şu şart oldindan tekşiriladi (O235).
func engineFound() bool {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\EdgeUpdate\ClientState\`+clientGUID, registry.QUERY_VALUE|registry.WOW64_32KEY)
		if err != nil {
			continue
		}
		dir, _, err := k.GetStringValue("EBWebView")
		_ = k.Close()
		if err == nil && usableEngine(dir) {
			return true
		}
	}
	return false
}

// usableEngine - "...\Application\159.0.4402.78" papkasidagi versiyaning uçinçi qismi kutubxona talab qilgan 1150 dan kam emas.
func usableEngine(dir string) bool {
	parts := strings.Split(filepath.Base(dir), ".")
	if len(parts) < 3 {
		return false
	}
	build, err := strconv.Atoi(parts[2])
	return err == nil && build >= 1150
}

func registered() bool {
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

// EnsureInteractive - runtime bor bo'lsa true. Yöq bo'lsa foydalanuvçidan söraydi va rozi bo'lsa örnatadi;
// örnatilgan bo'lsa true. Rad etilsa yoki örnatilmasa false (çaqiruvçi brauzerga ötadi), xato bo'lsa xabar ko'rsatiladi.
func EnsureInteractive(app string) bool {
	if Ready(app) {
		return true
	}
	return askInstall(app)
}

// Ready - komponent hozir işlatiladigan holatdami (örnatilgan yoki dastur yonidagi papka ulangan); hech narsa
// sörlamaydi va örnatmaydi (2026-12-12: çaqiruvçi yöq bo'lsa avval brauzer ilova oynasini sinaydi).
func Ready(app string) bool {
	// IRMOQ_WEBVIEW2_DIR aniq berilgan bo'lsa - örnatilgan komponentdan ustun (sinov va maxsus örnatişlar).
	if os.Getenv(FixedEnvVar) != "" {
		if dir := FixedFolder(); dir != "" && UseFixed(dir) == nil {
			return true
		}
	}
	if Installed() {
		return true
	}
	// Dastur yonida fiksirlangan versiya papkasi bo'lsa - örnatişsiz undan (fixed_windows.go).
	if dir := FixedFolder(); dir != "" {
		if err := UseFixed(dir); err == nil {
			return true
		} else {
			messageBox(app+" — WebView2 papkasi", fmt.Sprintf("Dastur yonidagi WebView2 papkasini işlatib bo'lmadi: %v", err), mbIconWarning)
		}
	}
	return false
}

// askInstall - foydalanuvçidan söraydi va rozi bo'lsa örnatadi.
func askInstall(app string) bool {
	if !askYesNo(app+" — komponent kerak",
		"Dastur öz oynasida oçiliși uçun Microsoft Edge WebView2 komponenti kerak (Microsoft'ning bepul komponenti, bir marta örnatiladi, internet kerak).\n\n"+
			"Hozir örnatilsinmi?\n\n\"Yo'q\" - komponent örnatilmaydi.") {
		return false
	}
	if err := Install(context.Background()); err != nil {
		messageBox(app+" — örnatilmadi", fmt.Sprintf("WebView2 örnatilmadi: %v\n\nQölda örnatiş: https://developer.microsoft.com/microsoft-edge/webview2/", err), mbIconWarning)
		return false
	}
	return true
}

// Install - örnatuvçini yuklaydi, imzosini tekşiradi va işga tuşiradi (Microsoft'ning öz jarayon oynasi bilan).
func Install(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "irmoq-webview2-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	setup := filepath.Join(dir, "MicrosoftEdgeWebview2Setup.exe")
	if err := download(ctx, BootstrapperURL, setup); err != nil {
		return fmt.Errorf("yuklab bo'lmadi (internet ulanişini tekşiring): %w", err)
	}
	if err := VerifyMicrosoftSignature(setup); err != nil {
		return err
	}
	rctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	if err := exec.CommandContext(rctx, setup, "/install").Run(); err != nil {
		return fmt.Errorf("örnatuvçi xato bilan tugadi: %w", err)
	}
	if !Installed() {
		return errors.New("örnatuvçi tugadi, lekin komponent topilmadi")
	}
	return nil
}

func download(ctx context.Context, url, dst string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxSetupBytes+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxSetupBytes {
		err = errors.New("fayl kutilganidan katta")
	}
	return err
}

// VerifyMicrosoftSignature - faylning Authenticode imzosi yaroqli va imzolovçi Microsoft Corporation ekanini
// tekşiradi (Windows'ning öz Get-AuthenticodeSignature tekşiruvi; yöl buyruq matniga emas, muhit özgaruvçisiga beriladi).
func VerifyMicrosoftSignature(path string) error {
	const script = `$s = Get-AuthenticodeSignature -LiteralPath $env:IRMOQ_VERIFY_PATH; ` +
		`if ($s.Status -eq 'Valid' -and $s.SignerCertificate.Subject -match 'O=Microsoft Corporation') { exit 0 } else { exit 3 }`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.Env = append(os.Environ(), "IRMOQ_VERIFY_PATH="+path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("örnatuvçining Microsoft imzosi tasdiqlanmadi - fayl işga tuşirilmadi (%v)", err)
	}
	return nil
}

const (
	mbYesNo         = 0x4
	mbIconWarning   = 0x30
	mbIconQuestion  = 0x20
	idYes           = 6
	mbSetForeground = 0x10000
	mbTopMost       = 0x40000 // 2026-12-12: oyna boşqa oynalar orqasida qolib, jarayon jim kutib qolmasin
)

func askYesNo(title, msg string) bool {
	return messageBox(title, msg, mbYesNo|mbIconQuestion) == idYes
}

func messageBox(title, msg string, flags uintptr) uintptr {
	proc := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	t, err1 := syscall.UTF16PtrFromString(title)
	m, err2 := syscall.UTF16PtrFromString(msg)
	if err1 != nil || err2 != nil {
		return 0
	}
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags|mbSetForeground|mbTopMost)
	return r
}
