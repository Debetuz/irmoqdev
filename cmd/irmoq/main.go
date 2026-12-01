// Command irmoq — universal IRMOQ dasturi (B48a, 2026-12-01): bitta fayl - platforma, Konfigurator, bazalar
// ro'yxati (Launcher) va Go'siz dastur yig'ish (pack). Tahlil: docs/irmoq_platforma_va_bitta_exe_2026-12-01_1011.html.
//
//	irmoq                         bazalar ro'yxati (Launcher)
//	irmoq run -schema <papka> ... konfiguratsiyani papkadan ishga tushirish (Konfigurator bilan; irmoqapi bayroqlari)
//	irmoq pack -schema <papka> [-overlay <qatlam>] -out Savdo.exe [-lock]
//	irmoq unpack <Savdo.exe> -out <papka>
//	irmoq version
//
// Agar fayl oxirida qadoq (pack) bo'lsa - dastur tayyor mahsulot sifatida ishlaydi (standalone: baza yonida,
// -db, -addr, -backup ... bayroqlari), yuqoridagi buyruqlar emas.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Debetuz/irmoqdev/internal/apicmd"
	"github.com/Debetuz/irmoqdev/internal/launchercmd"
	"github.com/Debetuz/irmoqdev/internal/pack"
	"github.com/Debetuz/irmoqdev/standalone"
	"github.com/Debetuz/irmoqdev/version"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	self, err := os.Executable()
	if err == nil {
		fsys, _, ok, closer, perr := pack.Open(self)
		if perr != nil {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", perr)
			return 1
		}
		if ok {
			defer closer.Close()
			return standalone.Main(fsys, ".")
		}
	}
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "run":
		apicmd.PackBase = packBase(self)
		return apicmd.Main(args[1:])
	case "pack":
		return packCmd(self, args[1:])
	case "unpack":
		return unpackCmd(args[1:])
	case "version", "-version", "--version":
		fmt.Println("IRMOQ " + version.Version)
		return 0
	case "help", "-h", "-help", "--help":
		usage()
		return 0
	case "launcher":
		return launchercmd.Main(args[1:], self, []string{"run"})
	}
	if cmd != "" && !strings.HasPrefix(cmd, "-") {
		fmt.Fprintf(os.Stderr, "noma'lum buyruq %q\n\n", cmd)
		usage()
		return 2
	}
	return launchercmd.Main(args, self, []string{"run"})
}

func usage() {
	fmt.Fprint(os.Stderr, `IRMOQ `+version.Version+`

  irmoq                          bazalar ro'yxati (Launcher)
  irmoq run -schema <papka> ...  konfiguratsiyani papkadan ishga tushirish (Konfigurator bilan)
  irmoq pack -schema <papka> [-overlay <qatlam>] -out <Dastur.exe> [-lock] [-base <irmoq.exe>]
                                 konfiguratsiyani tayyor dasturga qadoqlash (Go kerak emas)
  irmoq unpack <Dastur.exe> -out <papka>   qadoqdagi konfiguratsiyani papkaga chiqarish
  irmoq version
`)
}

func packCmd(self string, args []string) int {
	fl := flag.NewFlagSet("irmoq pack", flag.ContinueOnError)
	schema := fl.String("schema", "", "konfiguratsiya papkasi (majburiy)")
	overlay := fl.String("overlay", "", "qatlam papkalari, vergul bilan (pullik nashr, B40)")
	out := fl.String("out", "", "natija dastur fayli (masalan Savdo.exe)")
	lock := fl.Bool("lock", false, "konfiguratsiyani ochishni (unpack) taqiqlash - pullik nashr uchun")
	base := fl.String("base", "", "asos dastur (standart: shu irmoq.exe; yonida irmoq-gui.exe bo'lsa - u, nativ oyna uchun)")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *schema == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "XATO: -schema va -out majburiy")
		return 2
	}
	layers := []string{*schema}
	for _, o := range strings.Split(*overlay, ",") {
		if o = strings.TrimSpace(o); o != "" {
			layers = append(layers, o)
		}
	}
	b := *base
	if b == "" {
		b = packBase(self)
	}
	res, err := pack.Pack(b, layers, *out, pack.Options{Locked: *lock})
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	lockNote := ""
	if *lock {
		lockNote = ", konfiguratsiya yopiq"
	}
	fmt.Printf("Tayyor: %s (%d fayl, %d KB konfiguratsiya, sxema %s%s; asos: %s)\n", res.Out, res.Files, res.ZipSize/1024, res.Schema[:12], lockNote, filepath.Base(b))
	return 0
}

func unpackCmd(args []string) int {
	fl := flag.NewFlagSet("irmoq unpack", flag.ContinueOnError)
	out := fl.String("out", "", "chiqariladigan papka (majburiy)")
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(os.Stderr, "XATO: irmoq unpack <Dastur.exe> -out <papka>")
		return 2
	}
	exe := args[0]
	if err := fl.Parse(args[1:]); err != nil {
		return 2
	}
	if *out == "" {
		fmt.Fprintln(os.Stderr, "XATO: -out majburiy")
		return 2
	}
	n, err := pack.Unpack(exe, *out)
	if err != nil {
		if errors.Is(err, pack.ErrLocked) {
			fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
			return 3
		}
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	fmt.Printf("Chiqarildi: %d fayl -> %s\n", n, *out)
	return 0
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// packBase - qadoqlash uchun asos dastur: yonida nativ oynali (webview) irmoq-gui.exe bo'lsa u (mahsulot ham
// oynali bo'ladi), aks holda shu dasturning o'zi.
func packBase(self string) string {
	if gui := filepath.Join(filepath.Dir(self), "irmoq-gui.exe"); fileExists(gui) {
		return gui
	}
	return self
}
