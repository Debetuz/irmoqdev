package webguard

import (
	"net/http/httptest"
	"os"
	"testing"
)

func TestOwnHost(t *testing.T) {
	own, err := os.Hostname()
	if err != nil {
		t.Skip(err)
	}
	for host, want := range map[string]bool{
		"": true, "localhost": true, "LOCALHOST:9000": true, "127.0.0.1:9000": true, "127.5.5.5": true, "[::1]:9000": true, "::1": true,
		"192.168.1.5:9000": true, "savdo.firma.local:9000": true, own + ":9000": true,
		"evil.example": false, "firma.local:9000": false, "savdo": false, "127.0.0.1.evil.example:9000": false, "localhost.evil.example": false, "127.0.0.1.nip.io:9000": false,
	} {
		if got := OwnHost(host, "Savdo.Firma.Local:9000"); got != want {
			t.Errorf("OwnHost(%q) = %v", host, got)
		}
	}
	if LoopbackHost("192.168.1.5:9000") || LoopbackHost(own+".example") {
		t.Error("loopback bölmagan manzil")
	}
}

func TestCrossOrigin(t *testing.T) {
	for _, c := range []struct {
		origin, site string
		want         bool
	}{
		{"", "", false}, {"http://app:8080", "same-origin", false}, {"", "none", false},
		{"https://evil.example", "", true}, {"null", "", true}, {"http://app:9000", "", true}, {"", "cross-site", true}, {"", "same-site", true},
	} {
		r := httptest.NewRequest("POST", "http://app:8080/x", nil)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.site != "" {
			r.Header.Set("Sec-Fetch-Site", c.site)
		}
		if got := CrossOrigin(r); got != c.want {
			t.Errorf("Origin %q, Sec-Fetch-Site %q: %v", c.origin, c.site, got)
		}
	}
}
