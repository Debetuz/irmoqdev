package api

import (
	"cmp"
	"context"
	"net/http"
	"strconv"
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
	loginSlotWait    = 5 * time.Second // boşqa urinişlar tugaşini kutiş (begin)
)

type loginAttempt struct {
	fails        int
	byUser       map[string]int // login böyiça xatolar: muvaffaqiyatli kiriş faqat öz loginining xatolarini keçiradi
	inFlight     int            // hozir tekşirilayotgan urinişlar (begin)
	windowStart  time.Time
	blockedUntil time.Time
}

// loginUsersTracked - bitta IP uçun alohida sanaladigan loginlar soni; undan ortig'i umumiy hisobga tuşadi
// (hujumçi minglab soxta login bilan xotirani töldirmasin).
const loginUsersTracked = 32

type loginLimiter struct {
	mu   sync.Mutex
	byIP map[string]*loginAttempt // loginKey, "user:<accountKey>" (beginAccount) yoki "navbat:<IP>" (beginLogin)
	free chan struct{}            // band joy böşaganda yopiladi
	// swept - eskirgan yozuvlar oxirgi marta tozalangan payt (entry).
	swept time.Time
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

// loginSlot - band qilingan bitta urinish: fail, success yoki release bilan yopiladi (birinçisi hal qiladi).
type loginSlot struct {
	l    *loginLimiter
	key  string
	user string
	done bool
}

// begin - parol yoki kod tekşiruvidan OLDIN urinişni band qiladi: xatolar va hozir tekşirilayotgan urinişlar birga
// loginMaxFailures dan oşmaydi. Avval cheklov faqat xato qayd etilgandan keyin işlar edi va bir vaqtda yuborilgan 150 ta
// sörovdan 26 tasi tekşirilardi (2027-01-01 sinovi). Joy bölmasa navbat kutiladi, rad etilmaydi: bitta IP ortidagi
// ofisda hamma ertalab birga kiradi. nil - bloklangan yoki navbat loginSlotWait içida kelmadi, wait - qayta uriniş vaqti.
func (l *loginLimiter) begin(ctx context.Context, key, user string, now func() time.Time) (slot *loginSlot, wait time.Duration) {
	timeout := time.NewTimer(loginSlotWait)
	defer timeout.Stop()
	for ctx.Err() == nil { // uzilgan sörov parolni tekşirmaydi va joy band qilmaydi
		l.mu.Lock()
		t := now()
		a := l.entry(key, t)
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
			return &loginSlot{l: l, key: key, user: user}, 0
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

// entry - kalitning joriy hisobi (l.mu ostida). Oyna tugasa xatolar unutiladi, tekşirilayotgan urinişlar qoladi.
// nil - jadval hozir tekşirilayotgan urinişlar bilan töla.
func (l *loginLimiter) entry(key string, now time.Time) *loginAttempt {
	if l.byIP == nil {
		l.byIP = make(map[string]*loginAttempt)
	}
	a := l.byIP[key]
	if a == nil {
		if len(l.byIP) >= loginMaxTracked || now.Sub(l.swept) > loginWindow {
			l.sweep(now)
		}
		if len(l.byIP) >= loginMaxTracked && !l.evict() {
			return nil
		}
		a = &loginAttempt{windowStart: now}
		l.byIP[key] = a
	} else if now.Sub(a.windowStart) > loginWindow {
		a.fails, a.byUser, a.windowStart = 0, nil, now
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
	a := l.byIP[sl.key] // inFlight > 0 bölgan yozuv öçirilmaydi
	a.inFlight--
	note(a)
	if a.fails <= 0 && a.inFlight == 0 && a.blockedUntil.IsZero() {
		delete(l.byIP, sl.key)
	}
	if l.free != nil {
		close(l.free)
		l.free = nil
	}
}

// release - uriniş taxmin bölmadi (kod söraldi, sörov xato, iç xato): hisob özgarmaydi.
func (sl *loginSlot) release() { sl.close(func(*loginAttempt) {}) }

// fail — muvaffaqiyatsiz urinishni qayd qiladi.
func (sl *loginSlot) fail(now time.Time) {
	sl.close(func(a *loginAttempt) {
		if now.Sub(a.windowStart) > loginWindow {
			a.fails, a.byUser, a.windowStart = 0, nil, now
		}
		a.fails++
		if sl.user != "" && (a.byUser[sl.user] > 0 || len(a.byUser) < loginUsersTracked) {
			if a.byUser == nil {
				a.byUser = make(map[string]int)
			}
			a.byUser[sl.user]++
		}
		if a.fails >= loginMaxFailures {
			a.blockedUntil = now.Add(loginBlockFor)
			a.fails, a.byUser, a.windowStart = 0, nil, now
		}
	})
}

// success — muvaffaqiyatli kirişdan keyin şu loginning öz xatolari keçiriladi (parolni adaşib yozgan foydalanuvçi
// bloklanmaydi). Boşqa loginlar böyiça xatolar qoladi: avval hisob butunlay tozalanar edi va bitta toğri parolni
// bilgan kişi oraga öz kirişini qöşib, boşqaning parolini çeksiz taxmin qila olardi (2026-12-27 sinovi).
func (sl *loginSlot) success() {
	sl.close(func(a *loginAttempt) {
		a.fails -= a.byUser[sl.user]
		delete(a.byUser, sl.user)
	})
}

// loginSlots - kiriş urinişi: hisob (loginKey) va umumiy manzilda navbat. Navbatda xato sanalmaydi, u faqat bir vaqtdagi bcrypt
// tekşiruvlarini çeklaydi: hisoblar köp bölgani uçun begona odam protsessorni band qilib qöymasin.
type loginSlots struct{ key, queue *loginSlot }

func (sl loginSlots) release() {
	sl.key.release()
	if sl.queue != nil {
		sl.queue.release()
	}
}

func (sl loginSlots) fail(now time.Time) { sl.key.fail(now); sl.release() }
func (sl loginSlots) success()           { sl.key.success(); sl.release() }

func (s *Server) beginLogin(ctx context.Context, ip, username string) (sl loginSlots, wait time.Duration, ok bool) {
	if sl.key, wait = s.login.begin(ctx, loginKey(ip, username), username, s.loginNow); sl.key == nil {
		return sl, wait, false
	}
	if sharedIP(ip) { // hisobdan keyin: bitta hisobning kutayotgan urinişlari navbatni band qilmasin
		if sl.queue, wait = s.login.begin(ctx, "navbat:"+ip, "", s.loginNow); sl.queue == nil {
			sl.key.release()
			return sl, wait, false
		}
	}
	return sl, 0, true
}

// accountSlot - kirgan foydalanuvçining öz paroli yoki kodini tekşiriş: IP va hisob böyiça alohida sanaladi.
type accountSlot struct {
	ip, user *loginSlot
	shared   bool // umumiy manzil (sharedIP): xato faqat hisobga yoziladi, boşqalar bloklanmaydi
}

func (a accountSlot) release() { a.ip.release(); a.user.release() }
func (a accountSlot) fail(now time.Time) {
	if a.shared {
		a.ip.release()
	} else {
		a.ip.fail(now)
	}
	a.user.fail(now)
}
func (a accountSlot) success() { a.ip.release(); a.user.success() }

// beginAccount - parol almaştiriş va ikki bosqiçli kiriş sozlamasi uçun band qiliş; false - javob (429) yozildi.
// Hisob böyiça alohida kalit: oçiq qolgan sessiya bilan parolni bir neça IP'dan taxmin qiliş ham çeklanadi, lekin bu
// hisobning kirişi (login) boşqa IP'dan yopilib qolmaydi. Kalit - hisob belgisi: şu login bilan qayta oçilgan hisob toza boşlaydi. authFileMu dan OLDIN çaqiriladi: navbat qulf ostida kutilmaydi.
func (s *Server) beginAccount(w http.ResponseWriter, r *http.Request, p *principal) (accountSlot, bool) {
	addr := s.clientIP(r)
	shared := sharedIP(addr)
	key := addr
	if shared {
		key = "navbat:" + addr
	}
	ip, wait := s.login.begin(r.Context(), key, "", s.loginNow)
	if ip == nil {
		rateLimited(w, wait)
		return accountSlot{}, false
	}
	user, wait := s.login.begin(r.Context(), "user:"+p.accountKey(), p.Name, s.loginNow)
	if user == nil {
		ip.release()
		rateLimited(w, wait)
		return accountSlot{}, false
	}
	return accountSlot{ip: ip, user: user, shared: shared}, true
}

func rateLimited(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
	writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "juda ko'p noto'g'ri urinish — birozdan keyin qayta urining", "code": "rate_limited"})
}

func (s *Server) loginNow() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
