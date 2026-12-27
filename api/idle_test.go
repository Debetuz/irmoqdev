package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// IdleFor: har so'rov vaqtni yangilaydi; jonli ulaniş oçiq bo'lsa 0.
func TestIdleFor(t *testing.T) {
	s := &Server{}
	if s.IdleFor() != 0 {
		t.Fatal("birinçi çaqiruv 0 bo'lişi kerak")
	}
	s.lastSeen.Store(time.Now().Add(-10 * time.Minute).UnixNano())
	if s.IdleFor() < 9*time.Minute {
		t.Fatal(s.IdleFor())
	}
	h := s.touchMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/healthz", nil))
	if s.IdleFor() > time.Second {
		t.Fatal("so'rovdan keyin faollik yangilanmadi")
	}
	s.lastSeen.Store(time.Now().Add(-10 * time.Minute).UnixNano())
	sub, ok := s.live.add(nil, "", "", nil)
	if !ok {
		t.Fatal("ulaniş qöşilmadi")
	}
	if s.IdleFor() != 0 {
		t.Fatal("jonli ulaniş oçiq, lekin faolsiz deb hisoblandi")
	}
	s.live.remove(sub)
}
