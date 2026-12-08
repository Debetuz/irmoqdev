package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/Debetuz/irmoqdev/bi" // dataset ko'rsatkiçlarini sxema yuklanişida tekşirish (0.30)
	"github.com/Debetuz/irmoqdev/internal/pack"
	"github.com/Debetuz/irmoqdev/internal/selfupdate"
	"github.com/Debetuz/irmoqdev/metadata"
	_ "github.com/Debetuz/irmoqdev/query" // so'rov tilidagi hisobotlar sxemasini yuklash uchun
	"github.com/Debetuz/irmoqdev/version"
)

// Imzolangan yangilanishlar (2026-12-07, B74 / B50e; internal/selfupdate).

func keygenCmd(args []string) int {
	fl := flag.NewFlagSet("irmoq keygen", flag.ContinueOnError)
	out := fl.String("out", "", "maxfiy kalit fayli (majburiy; mavjud fayl ustidan yozilmaydi)")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *out == "" {
		fmt.Fprintln(os.Stderr, "XATO: -out majburiy")
		return 2
	}
	priv, pub, err := selfupdate.GenerateKey()
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	k, _ := selfupdate.ParsePublicKey(pub)
	if err := os.MkdirAll(filepath.Dir(*out), 0o700); err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	fmt.Fprintf(f, "# IRMOQ relizlarini imzolash kaliti (maxfiy, repozitoriyga qo'yilmaydi)\n# ochiq kalit: %s\n# kalit belgisi: %s\n%s\n", pub, selfupdate.KeyID(k), priv)
	if err := f.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	fmt.Printf("maxfiy kalit: %s\nochiq kalit: %s\nkalit belgisi: %s\n", *out, pub, selfupdate.KeyID(k))
	return 0
}

func signCmd(args []string) int {
	fl := flag.NewFlagSet("irmoq sign", flag.ContinueOnError)
	keyPath := fl.String("key", os.Getenv("IRMOQ_SIGN_KEY"), "maxfiy kalit fayli (yoki IRMOQ_SIGN_KEY)")
	ver := fl.String("version", "", "versiya (platforma fayli uchun; standart - shu irmoq versiyasi)")
	url := fl.String("url", "", "faylni yuklab olish manzili (kanal uchun; ixtiyoriy)")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() != 1 || *keyPath == "" {
		fmt.Fprintln(os.Stderr, "XATO: irmoq sign -key <kalit.key> <fayl.exe>")
		return 2
	}
	file := fl.Arg(0)
	priv, err := selfupdate.LoadPrivateKey(*keyPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	product, v := selfupdate.PlatformProduct, version.Version
	if *ver != "" {
		v = *ver
	}
	// Qadoqlangan dastur: mahsulot va versiya ichidagi app.yaml dan.
	if fsys, _, ok, closer, err := pack.Open(file); err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	} else if ok {
		reg, lerr := metadata.LoadFS(fsys, ".")
		closer.Close()
		if lerr != nil {
			fmt.Fprintf(os.Stderr, "XATO: qadoqdagi sxema: %v\n", lerr)
			return 1
		}
		product = reg.UpdateProduct()
		if product == "" {
			fmt.Fprintln(os.Stderr, "XATO: qadoqdagi app.yaml da update.product yo'q - bunday dastur o'zini yangilay olmaydi")
			return 1
		}
		v = "0"
		if reg.App != nil && reg.App.Version != "" {
			v = reg.App.Version
		}
		if *ver != "" {
			v = *ver
		}
	}
	m, err := selfupdate.ManifestFor(file, product, v, version.Version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	m.URL = *url
	selfupdate.Sign(priv, &m)
	data, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(file+".update.json", append(data, '\n'), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	fmt.Printf("imzolandi: %s.update.json (%s %s, platforma %s, kalit %s)\n", file, m.Product, m.Version, m.Platform, m.KeyID)
	return 0
}

// updateCmd - `irmoq update <yangi.exe>`: platforma faylini oflayn almashtirish.
func updateCmd(self string, args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "XATO: irmoq update <yangi irmoq.exe> (yonida <fayl>.update.json)")
		return 2
	}
	if r, err := filepath.EvalSymlinks(self); err == nil {
		self = r
	}
	m, err := selfupdate.ReadManifestFile(args[0] + ".update.json")
	if err == nil {
		cur := selfupdate.Current{Exe: self, Product: selfupdate.PlatformProduct, Version: version.Version, Platform: version.Version, Keys: selfupdate.TrustedKeys()}
		err = selfupdate.InstallOffline(cur, m, args[0])
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "XATO: %v\n", err)
		return 1
	}
	fmt.Printf("yangilandi: IRMOQ %s -> %s; eski fayl: %s.old\n", version.Version, m.Version, filepath.Base(self))
	return 0
}
