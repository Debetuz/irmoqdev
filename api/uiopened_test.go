package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// UIOpened faqat interfeys sahifasi (GET /) so'ralganda true bo'ladi; /healthz kabi tekshiruvlar hisobga olinmaydi.
func TestUIOpened(t *testing.T) {
	s := &Server{}
	h := s.touchMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if s.UIOpened() {
		t.Fatal("/healthz interfeys emas")
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if !s.UIOpened() {
		t.Fatal("GET / dan keyin true kutilgan")
	}
}
