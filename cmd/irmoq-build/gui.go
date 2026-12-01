package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// guiToolchain — `-gui` (native WebView2 oyna, CGO) uchun C kompilyatorni
// topadi va uni qaytaradi. CGO kross-kompilyatsiya qilinmaydi (maqsad OS/
// arxitektura joriyga teng bo'lishi shart); GUI variantning ustunligi —
// sxema muallifi ixtiyoriy OS'ga emas, o'z kompyuteriga yig'adi.
func guiToolchain(goos, goarch string) (string, error) {
	if goos != runtime.GOOS || goarch != runtime.GOARCH {
		return "", fmt.Errorf("-gui faqat joriy platforma (%s/%s) uchun yig'iladi: CGO kross-kompilyatsiya qilinmaydi", runtime.GOOS, runtime.GOARCH)
	}
	if goos != "windows" {
		return "", fmt.Errorf("-gui hozircha faqat Windows (WebView2) uchun")
	}
	if cc := os.Getenv("CC"); cc != "" {
		return cc, nil
	}
	if p, err := exec.LookPath("gcc"); err == nil {
		return p, nil
	}
	// winget (BrechtSanders.WinLibs) o'rnatgan, lekin PATH hali yangilanmagan
	// (o'rnatilgan jarayondan keyin ochilmagan terminal) holat.
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		matches, _ := filepath.Glob(filepath.Join(local, "Microsoft", "WinGet", "Packages", "BrechtSanders.WinLibs*", "mingw64", "bin", "gcc.exe"))
		if len(matches) > 0 {
			return matches[0], nil
		}
	}
	return "", fmt.Errorf("-gui uchun C kompilyator kerak (gcc topilmadi). O'rnating: winget install BrechtSanders.WinLibs.POSIX.UCRT, so'ng terminalni qayta oching")
}
