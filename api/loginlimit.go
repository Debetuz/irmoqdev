package api

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// Login himoyasi (2026-10-01, OneBase tajribasi): JSON tana hajmi, login/parol uzunligi va
// noto'g'ri urinishlar sonini (IP bo'yicha) cheklaydi. bcrypt 72 baytdan ortiq parolni
// qabul qilmaydi va har tekshiruv qimmat — cheklovsiz login so'rovi CPU'ni yeb qo'yishi mumkin.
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
	byUser       map[string]int // login böyiça xatolar: muvaffaqiyatli kiriş faqat öz loginining xatolarini keçiradi
	windowStart  time.Time
	blockedUntil time.Time
}

// loginUsersTracked - bitta IP uçun alohida sanaladigan loginlar soni; undan ortig'i umumiy hisobga tuşadi
// (hujumçi minglab soxta login bilan xotirani töldirmasin).
const loginUsersTracked = 32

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

// fail — login nomi maʼlum bölmagan muvaffaqiyatsiz urinish (eski parolni tekşiriş, TOTP sozlaş).
func (l *loginLimiter) fail(ip string, now time.Time) { l.failUser(ip, "", now) }

// failUser — muvaffaqiyatsiz urinishni qayd qiladi.
func (l *loginLimiter) failUser(ip, user string, now time.Time) {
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
	if user != "" && (a.byUser[user] > 0 || len(a.byUser) < loginUsersTracked) {
		if a.byUser == nil {
			a.byUser = make(map[string]int)
		}
		a.byUser[user]++
	}
	if a.fails >= loginMaxFailures {
		a.blockedUntil = now.Add(loginBlockFor)
		a.fails = 0
		a.byUser = nil
		a.windowStart = now
	}
}

// success — muvaffaqiyatli kirişdan keyin şu loginning öz xatolari keçiriladi (parolni adaşib yozgan foydalanuvçi
// bloklanmaydi). Boşqa loginlar böyiça xatolar qoladi: avval hisob butunlay tozalanar edi va bitta toğri parolni
// bilgan kişi oraga öz kirişini qöşib, boşqaning parolini çeksiz taxmin qila olardi (2026-12-27 sinovi).
func (l *loginLimiter) success(ip, user string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.byIP[ip]
	if a == nil {
		return
	}
	a.fails -= a.byUser[user]
	delete(a.byUser, user)
	if a.fails <= 0 {
		delete(l.byIP, ip)
	}
}

func (s *Server) loginNow() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
