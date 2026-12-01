package launcher

import "testing"

// B68: LAN rejimida bola jarayon 0.0.0.0 da tinglaydi, Launcher 127.0.0.1 orqali tekshiradi.
func TestLANAddresses(t *testing.T) {
	b := Base{Addr: "127.0.0.1:8081"}
	if listenAddr(b) != "127.0.0.1:8081" || lanURLs(b) != nil {
		t.Fatalf("LAN'siz: %s %v", listenAddr(b), lanURLs(b))
	}
	b.LAN = true
	if got := listenAddr(b); got != "0.0.0.0:8081" {
		t.Fatalf("LAN: %s", got)
	}
	for _, u := range lanURLs(b) {
		if u[:7] != "http://" || u[len(u)-6:] != ":8081/" {
			t.Fatalf("LAN manzili: %s", u)
		}
	}
	for in, want := range map[string]string{"0.0.0.0:8081": "127.0.0.1:8081", ":8081": "127.0.0.1:8081", "127.0.0.1:9": "127.0.0.1:9", "10.0.0.5:80": "10.0.0.5:80"} {
		if got := localAddr(in); got != want {
			t.Errorf("localAddr(%s) = %s, kutilgan %s", in, got, want)
		}
	}
}
