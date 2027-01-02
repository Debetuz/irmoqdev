// Package launchercmd — IRMOQ Launcher buyrug'i (B48a: cmd/irmoq-launcher va universal `irmoq` uchun umumiy).
//
// IRMOQ Launcher (2026-09-18): 1C'dagi "Список
// информационных баз" (ma'lumotlar bazalari ro'yxati) tengdoshi. Bitta
// veb-sahifa orqali bir nechta IRMOQ "bazasi"ni (sxema papkasi + saqlash
// backend'i + port) ro'yxatlab, ishga tushirib/to'xtatib turadi.
//
// `irmoqapi(.exe)` shu dastur bilan BIR XIL papkada bo'lishi kerak — u
// haqiqiy backend jarayonini ishga tushiradi (qarang launcher/process.go).
// Batafsil: launcher/store.go, CLAUDE.md "Launcher".
package launchercmd

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Debetuz/irmoqdev/internal/selfupdate"
	"github.com/Debetuz/irmoqdev/version"

	"github.com/Debetuz/irmoqdev/launcher"
	"github.com/gogpu/systray"
)

// Main — args: buyruq qatori (dastur nomisiz). apiExe/apiArgs - bazalarni ishga tushiradigan binar va uning
// boshlang'ich argumentlari (bo'sh - yonidagi irmoqapi.exe).
func Main(args []string, apiExe string, apiArgs []string) int {
	flag := flag.NewFlagSet("irmoq-launcher", flag.ContinueOnError)
	addr := flag.String("addr", "127.0.0.1:9000", "Launcher'ning o'zi tinglaydigan manzil")
	configPath := flag.String("config", "", "Bazalar ro'yxati fayli (bo'sh - standart: foydalanuvchi profili/.irmoq/launcher.json)")
	if err := flag.Parse(args); err != nil {
		return 2
	}

	path := *configPath
	if path == "" {
		p, err := launcher.DefaultConfigPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			return 1
		}
		path = p
	}

	store := launcher.NewStore(path)
	mgr := launcher.NewManager()
	mgr.IrmoqAPIPath, mgr.IrmoqAPIArgs = apiExe, apiArgs
	srv := launcher.NewServer(store, mgr)
	srv.Addr = *addr
	// Platformani yangilash (B74): Launcher faylini imzolangan yangisiga almashtirib qayta ishga tushadi.
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		srv.UpdateSettings = launcher.UpdateSettingsPath(path)
		srv.Platform = &selfupdate.Host{
			Cur:    selfupdate.Current{Exe: exe, Product: selfupdate.PlatformProduct, Version: version.Version, Platform: version.Version, Keys: selfupdate.TrustedKeys()},
			URL:    launcher.LoadUpdateURL(srv.UpdateSettings),
			Args:   args,
			Health: "http://" + *addr + "/",
			Busy: func() string {
				if n := mgr.RunningCount(); n > 0 {
					return fmt.Sprintf("avval ishlab turgan bazalarni to'xtating (%d ta) - ular shu dastur faylidan ishga tushgan", n)
				}
				return ""
			},
			Exit: func() { os.Exit(0) },
		}
	}

	go func() {
		log.Printf("IRMOQ Launcher: http://%s/ (ro'yxat: %s)", *addr, path)
		if err := http.ListenAndServe(*addr, srv.Routes()); err != nil {
			log.Fatalf("Server xatosi: %v\n", err)
		}
	}()

	// `-tags webview` bilan (CGO_ENABLED=1 + GCC) yig'ilgan bo'lsa — native
	// WebView2 oynasi (qarang launcher/window_webview.go, OneBase'dagi
	// onebase-gui.exe tengdoshi). Standart build (bu shart HAR DOIM `false`)
	// pastdagi tray oqimiga o'tadi — xatti-harakat o'zgarmaydi.
	//
	// WebView2 Runtime YO'Q bo'lsa (2026-09-27'da haqiqiy topilgan holat —
	// `.exe` boshqa kompyuterga ko'chirilganda "очилмади" edi):
	// OpenNativeWindow buni OLDINDAN tekshiradi va aniq xato bilan qaytadi
	// (webview.New() chaqirilmaydi, jarayon qulab tushish xavfi yo'q) —
	// JIM ravishda muvaffaqiyatsizlik EMAS, standart brauzerga o'tiladi
	// va tray oqimi (pastda) baribir ishlayveradi.
	if launcher.NativeWindowSupported() {
		if err := launcher.OpenNativeWindow("http://"+*addr, "IRMOQ Launcher"); err != nil {
			log.Printf("OGOHLANTIRISH: %v", err)
			launcher.OpenBrowser("http://" + *addr)
		} else {
			return 0
		}
	}

	tray := systray.New()
	menu := systray.NewMenu()

	menu.Add("Ochish", func() {
		launcher.OpenBrowser("http://" + *addr)
	})

	menu.AddSeparator()

	var mAutostart *systray.MenuItem
	mAutostart = menu.AddCheckbox("Windows bilan ishga tushirish", launcher.IsAutostartEnabled(), func() {
		if mAutostart.IsChecked() {
			_ = launcher.DisableAutostart()
			mAutostart.SetChecked(false)
		} else {
			_ = launcher.EnableAutostart()
			mAutostart.SetChecked(true)
		}
	})

	menu.AddSeparator()
	menu.Add("Chiqish", func() {
		tray.Remove()
		os.Exit(0)
	})

	tray.SetTooltip("IRMOQ Launcher (http://" + *addr + ")")
	tray.SetMenu(menu)
	tray.Show()

	if err := tray.Run(); err != nil {
		log.Printf("Tray xatosi: %v", err)
		select {} // Block forever just in case Run returns unexpectedly
	}
	return 0
}
