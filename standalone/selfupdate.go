package standalone

import (
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"

	"github.com/Debetuz/irmoqdev/internal/selfupdate"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/Debetuz/irmoqdev/version"
)

// Dasturni o'zidan yangilash (2026-12-07, B74 / B50e; internal/selfupdate).

func selfExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe, nil
}

// appCurrent - qadoqlangan dastur: mahsulot `app.yaml` update.product, versiya - konfiguratsiya relizi,
// platforma - shu IRMOQ; ishonchli kalitlar - platforma va `update.public_keys`.
func appCurrent(exe string, reg *metadata.SchemaRegistry) selfupdate.Current {
	cur := selfupdate.Current{Exe: exe, Product: reg.UpdateProduct(), Version: "0", Platform: version.Version}
	var extra []string
	if reg.App != nil {
		if reg.App.Version != "" {
			cur.Version = reg.App.Version
		}
		if reg.App.Update != nil {
			extra = reg.App.Update.PublicKeys
		}
	}
	cur.Keys = selfupdate.TrustedKeys(extra...)
	return cur
}

// loopbackAddr - 0.0.0.0 / [::] manzilida tinglanganda tekshiruv uchun 127.0.0.1.
func loopbackAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

// offlineUpdate - `-update <yangi.exe>`: dastur ishlamay turganda faylni almashtiradi (yonida imzolangan tavsif).
func offlineUpdate(schema fs.FS, file string) error {
	reg, err := metadata.LoadFS(schema, ".")
	if err != nil {
		return fmt.Errorf("sxema yuklashda xato:\n%w", err)
	}
	exe, err := selfExe()
	if err != nil {
		return err
	}
	cur := appCurrent(exe, reg)
	if cur.Product == "" {
		return fmt.Errorf("konfiguratsiyada yangilash sozlanmagan (app.yaml: update: {product: ...})")
	}
	m, err := selfupdate.ReadManifestFile(file + ".update.json")
	if err != nil {
		return err
	}
	if err := selfupdate.InstallOffline(cur, m, file); err != nil {
		return err
	}
	fmt.Printf("yangilandi: %s %s -> %s (platforma %s); eski fayl: %s.old\n", cur.Product, cur.Version, m.Version, m.Platform, filepath.Base(exe))
	return nil
}
