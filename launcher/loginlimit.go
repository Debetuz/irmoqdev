package launcher

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// Login himoyasi — api/loginlimit.go bilan bir xil (paketlar bir-birini import qilmaydi, ataylab nusxa):
// tana hajmi, parol uzunligi va noto'g'ri urinishlar sonini (IP bo'yicha) cheklaydi. bcrypt 72 baytdan ortiq
// parolni qabul qilmaydi va har tekshiruv qimmat.
const (
	loginBodyLimit   = 4 << 10
	loginNameMaxLen  = 128
	loginPassMaxLen  = 72 // bcrypt chegarasi (bayt)
	loginPassMinLen  = 8  // faqat yangi parol o'rnatishda (setup)
	loginMaxFailures = 5
	loginWindow      = time.Minute
	loginBlockFor    = time.Minute
	loginMaxTracked  = 4096
)

type loginAttempt struct {
	fails        int
	windowStart  time.Time
	blockedUntil time.Time
}

type loginLimiter struct {
	mu   sync.Mutex
	byIP map[string]*loginAttempt
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// blocked — IP bloklangan bo'lsa qolgan vaqtni qaytaradi.
func (l *loginLimiter) blocked(ip string, now time.Time) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.byIP[ip]
	if a != nil && now.Before(a.blockedUntil) {
		return a.blockedUntil.Sub(now), true
	}
	return 0, false
}

// fail — muvaffaqiyatsiz urinishni qayd qiladi.
func (l *loginLimiter) fail(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byIP == nil {
		l.byIP = make(map[string]*loginAttempt)
	}
	if len(l.byIP) >= loginMaxTracked { // xotira chegarasi: eskirgan yozuvlarni tozalash
		for k, v := range l.byIP {
			if now.After(v.blockedUntil) && now.Sub(v.windowStart) > loginWindow {
				delete(l.byIP, k)
			}
		}
	}
	a := l.byIP[ip]
	if a == nil || now.Sub(a.windowStart) > loginWindow {
		a = &loginAttempt{windowStart: now}
		l.byIP[ip] = a
	}
	a.fails++
	if a.fails >= loginMaxFailures {
		a.blockedUntil = now.Add(loginBlockFor)
		a.fails = 0
		a.windowStart = now
	}
}

// success — muvaffaqiyatli kirishdan keyin hisobni tozalaydi.
func (l *loginLimiter) success(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.byIP, ip)
}
