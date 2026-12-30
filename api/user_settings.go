package api

import (
	"context"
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
// Har foydalanuvchi faqat O'ZINIKINI o'qiydi/yozadi (kalit: user:<accountKey>:<scope>:<name>; 0.63 gaça accountKey örnida login
// edi - topilmasa u öqiladi, yangi hisob oçilganda esa öçiriladi, dropLoginSettings);
// kirish o'chiq rejimda — umumiy "anon". scope: report | report_variants (nomlangan variantlar, 2026-12-01) | list | menu |
// ui (2026-12-06: `ui/theme` {"theme"}, `ui/form_actions` {"form_actions"} - rang sxemasi va hujjat tugmalari joyi).
var userSettingScopes = map[string]bool{"report": true, "report_variants": true, "list": true, "menu": true, "ui": true}
var userSettingNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

const userSettingMax = 32 << 10

// userSettingKey - sozlama kaliti; legacy - 0.63 gaça login böyiça yozilgan kaliti (böş - bunday kalit yöq).
func (s *Server) userSettingKey(r *http.Request) (key, legacy string, err error) {
	scope, name := r.PathValue("scope"), r.PathValue("name")
	if !userSettingScopes[scope] || !userSettingNameRe.MatchString(name) {
		return "", "", fmt.Errorf("noto'g'ri sozlama manzili: %s/%s", scope, name)
	}
	// Umumiy sozlama (2026-12-01): `/settings/shared/report_variants/<hisobot>` — barcha foydalanuvchilarga
	// ko'rinadigan variantlar; o'qish — hamma, yozish — faqat admin (authz).
	if strings.HasPrefix(r.URL.Path, "/api/v1/settings/shared/") {
		// menu (B81, 2026-12-06): administrator hamma uchun menyu sozlamasi (yashirish, bo'limlar tartibi).
		if scope != "report_variants" && scope != "menu" && scope != "ui" {
			return "", "", fmt.Errorf("umumiy sozlama faqat report_variants, menu va ui uchun")
		}
		return "shared:" + scope + ":" + name, "", nil
	}
	tail := ":" + scope + ":" + name
	p := principalOf(r)
	if p == nil {
		return "user:anon" + tail, "", nil
	}
	key = "user:" + p.accountKey() + tail
	if legacy = "user:" + p.Name + tail; legacy == key {
		legacy = ""
	}
	return key, legacy, nil
}

// dropLoginSettings - login böyiça yozilgan eski sozlamalar: bu nom bilan oçiladigan yangi hisobga ötmaydi.
func (s *Server) dropLoginSettings(ctx context.Context, login string) error {
	ss, ok := s.Store.(storage.SettingsStore)
	sl, okList := s.Store.(storage.SettingsLister)
	if !ok || !okList {
		return nil
	}
	all, err := sl.AllSettings(ctx)
	if err != nil {
		return err
	}
	for k, v := range all {
		if v != "" && strings.HasPrefix(k, "user:"+login+":") {
			if err := ss.SetSetting(ctx, k, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) handleUserSettingGet(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	key, legacy, err := s.userSettingKey(r)
	if err != nil {
		writeError(w, err)
		return
	}
	v, found, err := ss.Setting(r.Context(), key)
	if err == nil && (!found || v == "") && legacy != "" {
		v, found, err = ss.Setting(r.Context(), legacy)
	}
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
	key, _, err := s.userSettingKey(r)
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
