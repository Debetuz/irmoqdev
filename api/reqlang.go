package api

import (
	"net/http"
	"strings"

	"github.com/Debetuz/irmoqdev/businesslogic"
)

// Sörov tili (Q2, 2027-01-02): skriptdagi köp tilli xabar (reject, user_message, ask) foydalanuvçi tanlagan tilda çiqadi.
// Interfeys har sörovda Accept-Language ni öz tiliga qöyadi; boşqa mijozda u bölmasa dastur tili (-lang) işlatiladi.

// withLang - sörov kontekstiga xabar tilini qöyadi.
func (s *Server) withLang(r *http.Request) *http.Request {
	return r.WithContext(businesslogic.WithLang(r.Context(), requestLang(r), s.mainLang()))
}

// requestLang - ?lang= yoki Accept-Language dagi birinçi til; notöğri yozuv - "".
func requestLang(r *http.Request) string {
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang, _, _ = strings.Cut(r.Header.Get("Accept-Language"), ",")
		lang, _, _ = strings.Cut(lang, ";")
		lang = strings.TrimSpace(lang)
	}
	if !langTagRe.MatchString(lang) {
		return ""
	}
	return lang
}

// mainLang - dastur tili: foydalanuvçi tili nomaʼlum joylar (fon işi, bot, REST mijoz) uçun.
func (s *Server) mainLang() string {
	if s.DefaultLang != "" {
		return s.DefaultLang
	}
	return DefaultLanguage
}
