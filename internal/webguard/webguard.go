// Package webguard - brauzer orqali keladigan begona sörovni tanib oliş. Dastur (api) ham, Launcher ham foydalanuvçi kompyuterida
// oçiq turadi, şu brauzerning özida esa istalgan sayt oçilişi mumkin.
package webguard

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// CrossOrigin - sörov brauzerdagi BOŞQA manbadan kelganmi. "same-site" ham rad etiladi: şu kompyuterdagi boşqa port (boşqa dastur)
// brauzer nazdida bir xil "site" hisoblanadi. Brauzer bölmagan mijoz (curl, testlar) bu sarlavhalarni yubormaydi.
func CrossOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return true
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host != r.Host {
			return true
		}
	}
	return false
}

// Changes - sörov holatni özgartirişi mumkinmi (GET, HEAD va OPTIONS dan boşqasi).
func Changes(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// LoopbackHost - manzil satridagi nom şu kompyuterni bildiradimi: localhost yoki 127.0.0.0/8, ::1 (port bilan
// yoki portsiz). Böş Host (HTTP/1.0) ham şu kompyuterniki hisoblanadi: brauzer va tunnel uni doim yuboradi.
func LoopbackHost(hostport string) bool {
	if hostport == "" {
		return true
	}
	host := hostName(hostport)
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// OwnHost - manzil satrida begona nom yöqmi: localhost, istalgan IP manzil, şu kompyuterning nomi yoki listen (dastur işga tuşirilgan
// manzil) dagi nom. Sayt öz nomini DNS orqali
// 127.0.0.1 ga yönaltirsa, brauzer uni "öz manbasi" deb biladi va javobni ham öqitadi; IP manzil bilan bunday qilib bölmaydi.
func OwnHost(hostport, listen string) bool {
	if LoopbackHost(hostport) {
		return true
	}
	host := hostName(hostport)
	if net.ParseIP(host) != nil || strings.EqualFold(host, hostName(listen)) {
		return true
	}
	own, err := os.Hostname()
	return err == nil && own != "" && strings.EqualFold(host, own)
}

func hostName(hostport string) string {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	return strings.Trim(host, "[]")
}

// SameComputer - sörov şu kompyuterning özidan kelganmi. Parol qöyilmagan dastur (api.lanGuard, Launcher) faqat şunday sörovga işonadi.
func SameComputer(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback() && !viaProxy(r)
}

// viaProxy - so'rov proksi yoki tunnel orqali kelganmi (B83, 2026-12-12). Cloudflare Tunnel, ngrok, nginx so'rovni
// shu kompyuterning özidan (127.0.0.1) uzatadi - bunday so'rov "shu kompyuterdan" deb hisoblanmaydi, aks holda
// foydalanuvçilar yaratilmagan bazaga internetdan parolsiz kirib bo'lardi.
//
// Ikki belgi (2026-12-27 sinovidan keyin kengaytirildi): proksi qöyadigan sarlavhalardan biri bor, yoki manzil
// satridagi nom (Host) şu kompyuterniki emas. Sarlavhalar röyxati heç qaçon töliq bölmaydi (har CDN özinikini
// qöyadi), Host esa tunnelda deyarli doim taşqi nom bölib keladi - şuning uçun ikkalasi ham tekşiriladi.
func viaProxy(r *http.Request) bool {
	for _, h := range proxyHeaders {
		if r.Header.Get(h) != "" {
			return true
		}
	}
	return !LoopbackHost(r.Host)
}

var proxyHeaders = []string{
	"X-Forwarded-For", "X-Real-Ip", "Cf-Connecting-Ip", "Forwarded", "X-Forwarded-Host",
	"Via", "X-Forwarded-Proto", "X-Forwarded-Port", "X-Forwarded-Server", "X-Original-Forwarded-For", "X-Original-Host",
	"True-Client-Ip", "X-Client-Ip", "X-Cluster-Client-Ip", "Cf-Ray", "Cdn-Loop", "Fastly-Client-Ip", "Fly-Client-Ip",
	"X-Envoy-External-Address", "X-Azure-Clientip",
}
