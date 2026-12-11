// Package netfix - Linux'ning nostandart muhitlari uçun tarmoq sozlamasi (B83, 2026-12-12).
//
// Android (Termux) va ba'zi minimal konteynerlarda /etc/resolv.conf va standart sertifikatlar yo'q: Go'ning öz DNS
// mijozi localhost:53 ga murojaat qiladi va Telegram, yangilaş, 1C kabi taşqi manzillar topilmaydi. Init:
//   - /etc/resolv.conf bo'lmasa: DNS serveri $PREFIX/etc/resolv.conf dagi birinçi `nameserver` yoki 1.1.1.1;
//   - SSL_CERT_FILE berilmagan va standart sertifikat fayllari yo'q bo'lsa: $PREFIX/etc/tls/cert.pem.
//
// Windows va oddiy Linux'da hech narsa özgarmaydi.
package netfix

import (
	"bufio"
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Standart sertifikat fayllari (crypto/x509 root_linux.go ro'yxatidan asosiylari).
var certFiles = []string{
	"/etc/ssl/certs/ca-certificates.crt",
	"/etc/pki/tls/certs/ca-bundle.crt",
	"/etc/ssl/ca-bundle.pem",
	"/etc/pki/tls/cacert.pem",
	"/etc/ssl/cert.pem",
}

// Init - dastur boşida bir marta çaqiriladi.
func Init() {
	if runtime.GOOS != "linux" && runtime.GOOS != "android" {
		return
	}
	prefix := os.Getenv("PREFIX") // Termux: /data/data/com.termux/files/usr
	if dns := dnsServer("/etc/resolv.conf", prefix); dns != "" {
		net.DefaultResolver = &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
				d := net.Dialer{Timeout: 5 * time.Second}
				return d.DialContext(ctx, network, dns)
			},
		}
	}
	if os.Getenv("SSL_CERT_FILE") == "" {
		if f := certFile(certFiles, prefix); f != "" {
			_ = os.Setenv("SSL_CERT_FILE", f)
		}
	}
}

// dnsServer - tizim resolv.conf bo'lsa "" (Go özi işlatadi); aks holda prefix resolv.conf yoki 1.1.1.1:53.
func dnsServer(sysConf, prefix string) string {
	if exists(sysConf) {
		return ""
	}
	if prefix != "" {
		if ns := firstNameserver(filepath.Join(prefix, "etc", "resolv.conf")); ns != "" {
			return net.JoinHostPort(ns, "53")
		}
	}
	return "1.1.1.1:53"
}

// certFile - standart fayllardan biri bo'lsa "" ; aks holda $PREFIX/etc/tls/cert.pem (bo'lsa).
func certFile(std []string, prefix string) string {
	for _, f := range std {
		if exists(f) {
			return ""
		}
	}
	if prefix != "" {
		if f := filepath.Join(prefix, "etc", "tls", "cert.pem"); exists(f) {
			return f
		}
	}
	return ""
}

func firstNameserver(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fl := strings.Fields(sc.Text())
		if len(fl) >= 2 && fl[0] == "nameserver" && net.ParseIP(fl[1]) != nil {
			return fl[1]
		}
	}
	return ""
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
