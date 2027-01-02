package launcher

import (
	"cmp"
	"context"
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
	loginSlotWait    = 5 * time.Second // boşqa urinişlar tugaşini kutiş (begin)
)

type loginAttempt struct {
	fails        int
	inFlight     int // hozir tekşirilayotgan urinişlar (begin)
	windowStart  time.Time
	blockedUntil time.Time
}

type loginLimiter struct {
	mu   sync.Mutex
	byIP map[string]*loginAttempt
	free chan struct{} // band joy böşaganda yopiladi
	// swept - eskirgan yozuvlar oxirgi marta tozalangan payt (entry).
	swept time.Time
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

// loginSlot - band qilingan bitta uriniş: fail, success yoki release bilan yopiladi (birinçisi hal qiladi).
type loginSlot struct {
	l    *loginLimiter
	ip   string
	done bool
}

// begin - parol tekşiruvidan OLDIN urinişni band qiladi: xatolar va hozir tekşirilayotgan urinişlar birga
// loginMaxFailures dan oşmaydi (api/loginlimit.go dagi begin, sababi şu yerda yozilgan). Joy bölmasa navbat kutiladi.
// nil - bloklangan yoki navbat loginSlotWait içida kelmadi, wait - qayta uriniş vaqti.
func (l *loginLimiter) begin(ctx context.Context, ip string, now func() time.Time) (slot *loginSlot, wait time.Duration) {
	timeout := time.NewTimer(loginSlotWait)
	defer timeout.Stop()
	for ctx.Err() == nil { // uzilgan sörov parolni tekşirmaydi va joy band qilmaydi
		l.mu.Lock()
		t := now()
		a := l.entry(ip, t)
		if a == nil {
			l.mu.Unlock()
			return nil, time.Second
		}
		if t.Before(a.blockedUntil) {
			wait = a.blockedUntil.Sub(t)
			l.mu.Unlock()
			return nil, wait
		}
		if a.fails+a.inFlight < loginMaxFailures {
			a.inFlight++
			l.mu.Unlock()
			return &loginSlot{l: l, ip: ip}, 0
		}
		if l.free == nil {
			l.free = make(chan struct{})
		}
		free := l.free
		l.mu.Unlock()
		select {
		case <-free:
		case <-timeout.C:
			return nil, time.Second
		case <-ctx.Done():
		}
	}
	return nil, time.Second
}

// entry - IP'ning joriy hisobi (l.mu ostida). Oyna tugasa xatolar unutiladi, tekşirilayotgan urinişlar qoladi.
// nil - jadval hozir tekşirilayotgan urinişlar bilan töla.
func (l *loginLimiter) entry(ip string, now time.Time) *loginAttempt {
	if l.byIP == nil {
		l.byIP = make(map[string]*loginAttempt)
	}
	a := l.byIP[ip]
	if a == nil {
		if len(l.byIP) >= loginMaxTracked || now.Sub(l.swept) > loginWindow {
			l.sweep(now)
		}
		if len(l.byIP) >= loginMaxTracked && !l.evict() {
			return nil
		}
		a = &loginAttempt{windowStart: now}
		l.byIP[ip] = a
	} else if now.Sub(a.windowStart) > loginWindow {
		a.fails, a.windowStart = 0, now
	}
	if !now.Before(a.blockedUntil) {
		a.blockedUntil = time.Time{} // blok tugadi: yozuv kirişdan keyin öçsin
	}
	return a
}

func (l *loginLimiter) sweep(now time.Time) {
	l.swept = now
	for k, v := range l.byIP {
		if v.inFlight == 0 && !now.Before(v.blockedUntil) && now.Sub(v.windowStart) > loginWindow {
			delete(l.byIP, k)
		}
	}
}

// evict - jadval töla va hammasi yangi: bloklanmaganining eng eskisi, hammasi bloklangan bölsa bloki birinçi tugaydigani öçadi.
// Yangi manzil rad etilmaydi: aks holda minglab manzildan yuborilgan sörov hammaning kirişini yopib qöyardi.
func (l *loginLimiter) evict() bool {
	var old string
	var oldest *loginAttempt
	for k, v := range l.byIP {
		if v.inFlight > 0 {
			continue
		}
		if oldest == nil || cmp.Or(v.blockedUntil.Compare(oldest.blockedUntil), v.windowStart.Compare(oldest.windowStart)) < 0 {
			old, oldest = k, v
		}
	}
	if oldest != nil {
		delete(l.byIP, old)
	}
	return oldest != nil
}

// close - band joyni böşatadi va natijani (note) şu qulf ostida qayd qiladi.
func (sl *loginSlot) close(note func(a *loginAttempt)) {
	l := sl.l
	l.mu.Lock()
	defer l.mu.Unlock()
	if sl.done {
		return
	}
	sl.done = true
	a := l.byIP[sl.ip] // inFlight > 0 bölgan yozuv öçirilmaydi
	a.inFlight--
	note(a)
	if a.fails == 0 && a.inFlight == 0 && a.blockedUntil.IsZero() {
		delete(l.byIP, sl.ip)
	}
	if l.free != nil {
		close(l.free)
		l.free = nil
	}
}

// release - uriniş taxmin bölmadi (parol qöyilmagan, içki xato): hisob özgarmaydi.
func (sl *loginSlot) release() { sl.close(func(*loginAttempt) {}) }

// fail - muvaffaqiyatsiz urinişni qayd qiladi.
func (sl *loginSlot) fail(now time.Time) {
	sl.close(func(a *loginAttempt) {
		if now.Sub(a.windowStart) > loginWindow {
			a.fails, a.windowStart = 0, now
		}
		a.fails++
		if a.fails >= loginMaxFailures {
			a.blockedUntil = now.Add(loginBlockFor)
			a.fails, a.windowStart = 0, now
		}
	})
}

// success - launcher'da bitta parol bor: uni bilgan kişining avvalgi xatolari keçiriladi.
func (sl *loginSlot) success() { sl.close(func(a *loginAttempt) { a.fails = 0 }) }
