package api

import (
	"errors"
	"net/http"
)

// Dasturni o'zidan yangilash (2026-12-07, B74 / B50e; internal/selfupdate). Faqat admin (authz: ro'yxatda yo'q
// marshrut). Server.Update nil bo'lsa (masalan `irmoq run` - platforma Launcher orqali yangilanadi) - mavjud emas.
//
//	GET  /api/v1/update          -> holat: mahsulot, versiya, kanal, kalitlar, oxirgi natija
//	POST /api/v1/update/check    -> kanaldan (app.yaml update.url) manifest: {manifest, newer}
//	POST /api/v1/update/install  -> kanaldan yuklab o'rnatish (dastur qayta ishga tushadi)
//	POST /api/v1/update/upload   -> multipart: file (.exe), manifest (.update.json) - oflayn (flesh) o'rnatish

var errUpdateUnavailable = errors.New("bu rejimda dasturni o'zidan yangilab bo'lmaydi")

func (s *Server) handleUpdate(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := s.Update
		if h == nil {
			if action == "get" {
				writeJSON(w, http.StatusOK, map[string]any{"available": false})
				return
			}
			writeError(w, errUpdateUnavailable)
			return
		}
		switch action {
		case "get":
			h.HandleGet(w, r)
		case "check":
			h.HandleCheck(w, r, writeError)
		case "install", "upload":
			if s.RepostRunning() { // yangilaş dasturni qayta işga tuşiradi
				writeError(w, errRepostRunning)
				return
			}
			if s.WorkRunning() {
				writeError(w, errWorkRunning)
				return
			}
			if action == "upload" {
				h.HandleUpload(w, r, writeError)
				return
			}
			h.HandleInstall(w, r, writeError)
		}
	}
}
