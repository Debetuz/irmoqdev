package api

import (
	"fmt"
	"hash/maphash"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Kiriş çeklovi kimni sanaydi (O163, 2027-01-02).
//
// Tunnel yoki proksi ortida hamma bitta manzildan (odatda 127.0.0.1) keladi: manzil böyiça sanalsa, begona odam 5 ta xato parol bilan
// hammani taşqarida qoldirardi. Ikki yöl:
//   - işonçli proksi berilgan (`-trusted-proxy`): mijoz manzili X-Forwarded-For dan olinadi;
//   - berilmagan: 127.0.0.1 dan kelgan urinişlar har hisob uçun alohida sanaladi.

// ParseTrustedProxies - `-trusted-proxy` qiymati: vergul bilan manzil yoki tarmoqlar ("127.0.0.1, 10.0.0.0/8").
func ParseTrustedProxies(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if a, err := netip.ParseAddr(p); err == nil {
			a = a.Unmap().WithZone("")
			out = append(out, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		n, err := netip.ParsePrefix(p)
		if err != nil {
			return nil, fmt.Errorf("-trusted-proxy: %q manzil (127.0.0.1) yoki tarmoq (10.0.0.0/8) emas", p)
		}
		if n.Bits() == 0 {
			return nil, fmt.Errorf("-trusted-proxy: %q hammaga işonadi, mijoz öz manzilini özi yozib yubora oladi - proksi manzilini körsating", p)
		}
		out = append(out, n.Masked())
	}
	return out, nil
}

// clientIP - urinişlar sanaladigan manzil: ulangan manzil, u işonçli proksi bölsa - X-Forwarded-For dagi mijozniki. Röyxat oxiridan
// öqiladi: oldingi yozuvlarni mijozning özi yuborgan bölişi mumkin, oxirgisini esa proksi qöşadi.
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	if !s.trusted(host) {
		return host
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])
		if ap, err := netip.ParseAddrPort(hop); err == nil { // bazi proksilar port bilan yozadi
			hop = ap.Addr().String()
		}
		a, err := netip.ParseAddr(hop)
		if err != nil {
			break
		}
		if hop = a.Unmap().WithZone("").String(); !s.trusted(hop) {
			return hop
		}
	}
	return host
}

func (s *Server) trusted(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap().WithZone("")
	for _, p := range s.TrustedProxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// sharedIP - şu manzil ortida kim ekani nomaʼlum: kompyuterning özi yoki undagi tunnel.
func sharedIP(ip string) bool {
	a, err := netip.ParseAddr(ip)
	return err == nil && a.Unmap().IsLoopback()
}

var loginSeed = maphash.MakeSeed()

// loginKey - urinişlar hisobi: manzil, umumiy manzilda esa manzil va hisob. Hisob nomi 1024 guruhdan biriga aylanadi: soxta nomlar
// xotirani töldirmaydi, bloklaniş esa bunday hisob bor-yöqligini bildirmaydi.
func loginKey(ip, username string) string {
	if !sharedIP(ip) {
		return ip
	}
	return fmt.Sprintf("%s|%d", ip, maphash.String(loginSeed, username)%1024)
}
