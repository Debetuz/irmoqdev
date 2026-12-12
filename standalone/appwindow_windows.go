//go:build windows

package standalone

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// Brauzer ilova oynasi (2026-12-12, OneBase'dagi zaxira yöl): WebView2 komponenti yöq bo'lsa dastur kompyuterdagi
// Edge yoki Chrome'ni `--app=<manzil>` bilan oçadi - manzil qatori va tablarsiz alohida oyna, WebView2 Runtime
// kerak emas (Edge brauzeri Windows 10/11 ning özida bor). Har baza uçun alohida brauzer profili - oyna boşqa
// brauzer oynalaridan mustaqil va yopilganda brauzer jarayoni tugaydi; dastur şuni kutadi va özi ham yopiladi.

// appBrowser - Edge, bo'lmasa Chrome (to'liq yöl); topilmasa bo'ş.
func appBrowser() string {
	if v := strings.TrimSpace(os.Getenv("IRMOQ_APP_BROWSER")); v != "" {
		if fileExists(v) {
			return v
		}
	}
	local := os.Getenv("LOCALAPPDATA")
	pf, pf86 := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")
	for _, exe := range []struct{ name, sub string }{
		{"msedge.exe", `Microsoft\Edge\Application\msedge.exe`},
		{"chrome.exe", `Google\Chrome\Application\chrome.exe`},
	} {
		for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
			if k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exe.name, registry.QUERY_VALUE); err == nil {
				v, _, err := k.GetStringValue("")
				_ = k.Close()
				if v = strings.Trim(v, `"`); err == nil && fileExists(v) {
					return v
				}
			}
		}
		for _, base := range []string{pf86, pf, local} {
			if base != "" && fileExists(filepath.Join(base, exe.sub)) {
				return filepath.Join(base, exe.sub)
			}
		}
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// appWindowArgs - ilova oynasi argumentlari.
func appWindowArgs(url, profile string) []string {
	return []string{
		"--app=" + url,
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-features=Translate",
		"--window-size=1280,800",
	}
}

// openAppWindow - Edge/Chrome ilova oynasini oçadi va yopilguniça kutadi. Brauzer yöq bo'lsa xato.
func openAppWindow(url, dbPath string) error {
	exe := appBrowser()
	if exe == "" {
		return errors.New("Edge yoki Chrome topilmadi")
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	profile := filepath.Join(base, "IRMOQ", "appwindow", instanceKey(dbPath))
	if err := os.MkdirAll(profile, 0o755); err != nil {
		return err
	}
	cmd := exec.Command(exe, appWindowArgs(url, profile)...)
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Wait()
	if time.Since(start) < 5*time.Second {
		return errAppWindowDetached
	}
	return nil
}
