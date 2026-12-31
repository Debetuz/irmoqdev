package api

import (
	"net/http"
	"time"
)

// Faollik (2026-12-12): dastur brauzerda oçilgan bo'lsa (WebView2 yöq), server orqada işlaydi va brauzer yopilgaç ham
// tugamasdi - mijoz kompyuterida yaşirin nusxalar töplanardi. Endi server oxirgi so'rov vaqtini biladi; interfeys
// har daqiqada /healthz ga murojaat qiladi (app.js), jonli hodisalar ulanişi (SSE) ham faollik hisoblanadi.
// Qaror (qaçon tugaş) - çaqiruvçida (standalone).

// touchMiddleware - har so'rovda oxirgi faollik vaqtini yangilaydi va bajarilayotgan so'rovlarni sanaydi.
func (s *Server) touchMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.inFlight.Add(1)
		defer s.inFlight.Add(-1)
		s.lastSeen.Store(time.Now().UnixNano())
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			s.uiOpened.Store(true)
		}
		next.ServeHTTP(w, r)
	})
}

// IdleFor - oxirgi so'rovdan beri ötgan vaqt; brauzer ulanişi (jonli hodisalar) oçiq bo'lsa 0. Hali so'rov bo'lmagan
// bo'lsa - server yaratilgan paytdan.
func (s *Server) IdleFor() time.Duration {
	if s.live.count() > 0 || s.RepostRunning() || s.bgJobs.busy() || len(s.jobs().names()) > 0 { // qayta ötkaziş, fon yoki reglament işi yarmida dastur öçmasin
		return 0
	}
	t := s.lastSeen.Load()
	if t == 0 {
		s.lastSeen.CompareAndSwap(0, time.Now().UnixNano())
		return 0
	}
	return time.Duration(time.Now().UnixNano() - t)
}

// UIOpened - interfeys sahifasi kamida bir marta oçilganmi (2026-12-16). Dastur oynasi (Edge ilova oynasi) haqiqatan
// oçilganini biliş uçun: oyna jarayoni darhol tugab, sahifa so'ralmagan bo'lsa - oyna oçilmagan (standalone).
func (s *Server) UIOpened() bool { return s.uiOpened.Load() }
