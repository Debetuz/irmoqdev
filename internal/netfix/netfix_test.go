package netfix

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDNSServer(t *testing.T) {
	dir := t.TempDir()
	sys := filepath.Join(dir, "resolv.conf")
	if got := dnsServer(sys, ""); got != "1.1.1.1:53" {
		t.Fatalf("zaxira: %q", got)
	}
	pfx := filepath.Join(dir, "usr")
	_ = os.MkdirAll(filepath.Join(pfx, "etc"), 0o755)
	_ = os.WriteFile(filepath.Join(pfx, "etc", "resolv.conf"), []byte("# termux\nnameserver 8.8.4.4\nnameserver 1.0.0.1\n"), 0o644)
	if got := dnsServer(sys, pfx); got != "8.8.4.4:53" {
		t.Fatalf("termux: %q", got)
	}
	_ = os.WriteFile(sys, []byte("nameserver 10.0.0.1\n"), 0o644)
	if got := dnsServer(sys, pfx); got != "" {
		t.Fatalf("tizim fayli bor - özgarmasin: %q", got)
	}
}

func TestCertFile(t *testing.T) {
	dir := t.TempDir()
	pfx := filepath.Join(dir, "usr")
	if got := certFile([]string{filepath.Join(dir, "none.crt")}, pfx); got != "" {
		t.Fatalf("termux fayli yo'q: %q", got)
	}
	cert := filepath.Join(pfx, "etc", "tls", "cert.pem")
	_ = os.MkdirAll(filepath.Dir(cert), 0o755)
	_ = os.WriteFile(cert, []byte("x"), 0o644)
	if got := certFile([]string{filepath.Join(dir, "none.crt")}, pfx); got != cert {
		t.Fatalf("termux: %q", got)
	}
	std := filepath.Join(dir, "ca.crt")
	_ = os.WriteFile(std, []byte("x"), 0o644)
	if got := certFile([]string{std}, pfx); got != "" {
		t.Fatalf("standart bor - özgarmasin: %q", got)
	}
}
