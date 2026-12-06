package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/Debetuz/irmoqdev/storage"
)

// Foydalanuvchi sozlamalari (2026-12-01, B4; OneBase runtime-report-settings, shaxsiy sozlamalar):
//
//	GET /api/v1/settings/user/{scope}/{name} -> saqlangan JSON (yo'q bo'lsa {})
//	PUT /api/v1/settings/user/{scope}/{name}   tana — ixtiyoriy JSON obyekt (<= 32 KB)
//
// Har foydalanuvchi faqat O'ZINIKINI o'qiydi/yozadi (kalit: user:<login>:<scope>:<name>);
// kirish o'chiq rejimda — umumiy "anon". scope: report | report_variants (nomlangan variantlar, 2026-12-01) | list | menu |
// ui (2026-12-06: `ui/theme` {"theme"}, `ui/form_actions` {"form_actions"} - rang sxemasi va hujjat tugmalari joyi).
var userSettingScopes = map[string]bool{"report": true, "report_variants": true, "list": true, "menu": true, "ui": true}
var userSettingNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

const userSettingMax = 32 << 10

func (s *Server) userSettingKey(r *http.Request) (string, error) {
	scope, name := r.PathValue("scope"), r.PathValue("name")
	if !userSettingScopes[scope] || !userSettingNameRe.MatchString(name) {
		return "", fmt.Errorf("noto'g'ri sozlama manzili: %s/%s", scope, name)
	}
	// Umumiy sozlama (2026-12-01): `/settings/shared/report_variants/<hisobot>` — barcha foydalanuvchilarga
	// ko'rinadigan variantlar; o'qish — hamma, yozish — faqat admin (authz).
	if strings.HasPrefix(r.URL.Path, "/api/v1/settings/shared/") {
		// menu (B81, 2026-12-06): administrator hamma uchun menyu sozlamasi (yashirish, bo'limlar tartibi).
		if scope != "report_variants" && scope != "menu" && scope != "ui" {
			return "", fmt.Errorf("umumiy sozlama faqat report_variants, menu va ui uchun")
		}
		return "shared:" + scope + ":" + name, nil
	}
	user := "anon"
	if p := principalOf(r); p != nil && p.Name != "" {
		user = p.Name
	}
	return "user:" + user + ":" + scope + ":" + name, nil
}

func (s *Server) handleUserSettingGet(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	key, err := s.userSettingKey(r)
	if err != nil {
		writeError(w, err)
		return
	}
	v, found, err := ss.Setting(r.Context(), key)
	if err != nil {
		writeError(w, err)
		return
	}
	if !found || v == "" {
		v = "{}"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = io.WriteString(w, v)
}

func (s *Server) handleUserSettingPut(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeError(w, fmt.Errorf("bu ombor sozlamalarni saqlamaydi"))
		return
	}
	key, err := s.userSettingKey(r)
	if err != nil {
		writeError(w, err)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, userSettingMax+1))
	if err != nil {
		writeError(w, err)
		return
	}
	if len(body) > userSettingMax {
		writeError(w, fmt.Errorf("sozlama juda katta (%d baytdan ko'p)", userSettingMax))
		return
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		writeError(w, fmt.Errorf("sozlama JSON obyekt bo'lishi kerak: %w", err))
		return
	}
	norm, _ := json.Marshal(obj)
	if err := ss.SetSetting(r.Context(), key, string(norm)); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, obj)
}
