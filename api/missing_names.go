package api

import (
	"net/http"

	"github.com/Debetuz/irmoqdev/metadata"
)

// GET /api/v1/missing-names?lang=ru (2026-12-06) — tanlangan tilda (zaxira: en) ko'rinadigan nomi (sinonimi)
// yo'q obyektlar, maydonlar va tabel qismlari: foydalanuvchi ularni identifikator bilan ko'radi ("rows").
// Administrator ogohlantirishi va Konfigurator tekshiruvi uchun; ruxsatlar ro'yxatida yo'q - faqat admin.
func (s *Server) handleMissingNames(w http.ResponseWriter, r *http.Request) {
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = s.DefaultLang
	}
	if lang == "" {
		lang = "ru"
	}
	items := s.reg().MissingNames(lang)
	if items == nil {
		items = []metadata.MissingName{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"lang": lang, "items": items})
}
