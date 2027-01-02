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
