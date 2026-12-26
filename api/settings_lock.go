package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Taqiqlash sanasi (2026-12-01, B2; 1C "Дата запрета изменения", OneBase posting lock dates):
//
//	GET /api/v1/settings/lock-date -> {"date": "YYYY-MM-DD" | "", "supported": bool}
//	PUT /api/v1/settings/lock-date {"date": "YYYY-MM-DD" | ""}   (faqat admin)
//
// Shu kungacha (kun ham kiradi) bo'lgan hujjatlarni o'tkazish, bekor qilish, o'chirishga
// belgilash va davriy ma'lumot registriga yozish rad etiladi (409 period_locked).

func (s *Server) handleLockDateGet(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"date": "", "supported": false})
		return
	}
	v, _, err := ss.Setting(r.Context(), storage.SettingLockDate)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"date": v, "supported": true})
}

func (s *Server) handleLockDatePut(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeError(w, fmt.Errorf("bu ombor tizim sozlamalarini qo'llab-quvvatlamaydi"))
		return
	}
	var req struct {
		Date string `json:"date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, fmt.Errorf("so'rov tanasi JSON emas: %w", err))
		return
	}
	req.Date = strings.TrimSpace(req.Date)
	if req.Date != "" {
		if _, err := time.Parse("2006-01-02", req.Date); err != nil {
			writeError(w, fmt.Errorf("\"date\" YYYY-MM-DD ko'rinishida bo'lishi kerak, olingani: %q", req.Date))
			return
		}
	}
	// Qayta ötkaziş yarmida sana özgarsa, bekor qilingan hujjatlar qayta ötmay qolardi.
	_, release, err := s.gate.enter(noGateWait(r.Context()))
	if err != nil {
		writeError(w, err)
		return
	}
	defer release()
	if err := ss.SetSetting(r.Context(), storage.SettingLockDate, req.Date); err != nil {
		writeError(w, err)
		return
	}
	s.handleLockDateGet(w, r)
}
