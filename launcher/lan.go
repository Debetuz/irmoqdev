package launcher

import (
	"net"
	"strings"
)

// Lokal tarmoqqa ochish (B68): Base.LAN bo'lsa baza 0.0.0.0:<port> da tinglaydi, Launcher o'zi esa avvalgidek
// 127.0.0.1:<port> orqali tekshiradi va ochadi. Ochiq rejimda (foydalanuvchilar yo'q) server tarmoqdan kelgan
// so'rovlarni rad etadi (api.lanGuard) - avval administrator yaratiladi.

// listenAddr — bola jarayonga beriladigan -addr.
func listenAddr(b Base) string {
	if !b.LAN {
		return b.Addr
	}
	return "0.0.0.0:" + portOf(b.Addr)
}

func portOf(addr string) string {
	if _, p, err := net.SplitHostPort(addr); err == nil {
		return p
	}
	return strings.TrimPrefix(addr, ":")
}

// localAddr — tekshiruv uchun: 0.0.0.0 / bo'sh xost -> 127.0.0.1.
func localAddr(addr string) string {
	h, p, err := net.SplitHostPort(addr)
	if err != nil || (h != "" && h != "0.0.0.0" && h != "::") {
		return addr
	}
	return net.JoinHostPort("127.0.0.1", p)
}

// virtualIface — boshqa kompyuterlar ko'rmaydigan virtual adapterlar (WSL, Hyper-V, Docker, VirtualBox, VMware, VPN).
func virtualIface(name string) bool {
	n := strings.ToLower(name)
	for _, k := range []string{"vethernet", "wsl", "hyper-v", "docker", "virtualbox", "vmware", "vbox", "loopback", "tailscale", "zerotier", "wireguard", "tap-", "tun"} {
		if strings.Contains(n, k) {
			return true
		}
	}
	return false
}

// lanURLs — boshqa kompyuterlar ochadigan manzillar (shu kompyuterning fizik tarmoq adapterlaridagi lokal IPv4).
func lanURLs(b Base) []string {
	if !b.LAN {
		return nil
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || virtualIface(ifc.Name) {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || !ipn.IP.IsPrivate() {
				continue
			}
			out = append(out, "http://"+net.JoinHostPort(ipn.IP.String(), portOf(b.Addr))+"/")
		}
	}
	return out
}
