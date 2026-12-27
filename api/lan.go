package api

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/version"
)

// Ofisda bir nechta kompyuter (B68, 2026-12-01; OneBase "Лаунчер: открыть базу в локальную сеть", "/healthz").
//
// Baza lokal tarmoqqa ochilganda (`-addr 0.0.0.0:8080`) boshqa kompyuterlar brauzerda ishlaydi. Foydalanuvchilar
// yaratilmagan bo'lsa (ochiq rejim) tarmoqdan kelgan so'rovlar RAD ETILADI: aks holda ofisdagi istalgan qurilma
// administrator huquqi bilan kirardi. Shu kompyuterning o'zidan (127.0.0.1) - avvalgidek; administrator shu yerda
// birinchi foydalanuvchini yaratadi.

// lanGuard — ochiq rejimda loopback bo'lmagan manzildan kelgan so'rovlarga 403 (faqat /healthz ochiq).
func (s *Server) lanGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || (isLoopbackRemote(r.RemoteAddr) && !viaProxy(r)) {
			next.ServeHTTP(w, r)
			return
		}
		cfg, err := loadAuthConfig(s.authFile())
		if err == nil && cfg.enabled() {
			next.ServeHTTP(w, r)
			return
		}
		msg := "Baza lokal tarmoqqa ochilgan, lekin foydalanuvchilar yaratilmagan. Server kompyuterida (http://127.0.0.1) " +
			"\"Система -> Пользователи\" bo'limida administrator yarating, keyin boshqa kompyuterlardan kiring."
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusForbidden, errorBody{Error: msg, Code: "lan_auth_required"})
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(msg + "\n"))
	})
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
	return !isLoopbackHost(r.Host)
}

var proxyHeaders = []string{
	"X-Forwarded-For", "X-Real-Ip", "Cf-Connecting-Ip", "Forwarded", "X-Forwarded-Host",
	"Via", "X-Forwarded-Proto", "X-Forwarded-Port", "X-Forwarded-Server", "X-Original-Forwarded-For", "X-Original-Host",
	"True-Client-Ip", "X-Client-Ip", "X-Cluster-Client-Ip", "Cf-Ray", "Cdn-Loop", "Fastly-Client-Ip", "Fly-Client-Ip",
	"X-Envoy-External-Address", "X-Azure-Clientip",
}

// isLoopbackHost - manzil satridagi nom şu kompyuterni bildiradimi: localhost yoki 127.0.0.0/8, ::1 (port bilan
// yoki portsiz). Boş Host (HTTP/1.0) ham şu kompyuterniki hisoblanadi: brauzer va tunnel uni doim yuboradi.
func isLoopbackHost(hostport string) bool {
	if hostport == "" {
		return true
	}
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackRemote(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// GET /healthz — tayyorlik tekshiruvi (monitoring, Windows xizmati, Launcher): autentifikatsiyasiz, ma'lumot
// bermaydi. Baza javob bermasa 503.
func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	body := map[string]any{"status": "ok", "version": version.Version}
	if p, ok := s.Store.(interface{ DB() *sql.DB }); ok && p.DB() != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := p.DB().PingContext(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "db_unavailable", "version": version.Version})
			return
		}
	}
	writeJSON(w, http.StatusOK, body)
}
