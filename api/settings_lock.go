package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/storage"
)

// Taqiqlash sanasi (2026-12-01, B2; 1C "Дата запрета изменения", OneBase posting lock dates):
//
//	GET /api/v1/settings/lock-date -> {"date": "YYYY-MM-DD" | "", "supported": bool, "roles": [...] (faqat admin)}
//	PUT /api/v1/settings/lock-date {"date": "YYYY-MM-DD" | "", "roles": {"Rol": {"kind", "date", "n"}}}   (faqat admin)
//
// Shu kungacha (kun ham kiradi) bo'lgan hujjatlarni o'tkazish, bekor qilish, o'chirishga
// belgilash va davriy ma'lumot registriga yozish rad etiladi (409 period_locked).
//
// roles (0.59, storage/rolelock.go) - rolning öz sanasi: kind = date | days | month, "" - qoida yöq. PUT'da yuborilmasa
// rol qoidalari özgarmaydi, yuborilsa hammasi almaşadi. Yangi belgilangan kun umumiy sanadan erta bölolmaydi.

// roleLockEarlyError - rolga umumiy sanadan erta kun qöyilmoqda: u hech narsani oçmaydi, sozlagan odam esa oçdim deb öylaydi.
type roleLockEarlyError struct{ role, lock string }

func (e *roleLockEarlyError) Error() string {
	return fmt.Sprintf("Role.%s sanasi umumiy taqiqlaş sanasidan (%s) erta bölmaydi", e.role, e.lock)
}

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
	out := map[string]any{"date": v, "supported": true}
	if p := principalOf(r); p == nil || p.Admin {
		if out["roles"], err = s.roleLockList(r.Context()); err != nil {
			writeError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// roleLockList - sxemadagi barça rollar qoidasi bilan; until - bugun qaysi kungaça yopiq (qoida yöq bölsa kalit yöq).
func (s *Server) roleLockList(ctx context.Context) ([]map[string]any, error) {
	rules, err := storage.RoleLocks(ctx, s.Store)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for name, d := range s.reg().Roles {
		rule := rules[name]
		m := map[string]any{"name": name, "synonyms": synJSON(d.Synonyms), "kind": rule.Kind, "date": rule.Date, "n": rule.N}
		if rule.Kind != "" {
			until, err := rule.Until(s.now())
			if err != nil {
				return nil, fmt.Errorf("Role.%s: %w", name, err)
			}
			m["until"] = until.Format("2006-01-02")
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
	return out, nil
}

// checkRoleLocks - yangi qoidalar töplami; özgarmagan qoida umumiy sanadan orqada qolgan bölsa ham saqlanadi (oy
// yopilganda umumiy sana özi suriladi).
func (s *Server) checkRoleLocks(ctx context.Context, common string, in map[string]storage.LockRule) (map[string]storage.LockRule, error) {
	old, err := storage.RoleLocks(ctx, s.Store)
	if err != nil {
		old = nil // buzilgan sozlama şu yerda tuzatiladi
	}
	names := make([]string, 0, len(in))
	for name := range in {
		names = append(names, name)
	}
	sort.Strings(names)
	out := map[string]storage.LockRule{}
	for _, name := range names {
		rule := in[name]
		if _, ok := s.reg().Roles[name]; !ok {
			return nil, fmt.Errorf("\"roles\": %q roli sxemada yöq", name)
		}
		if rule == (storage.LockRule{}) {
			continue
		}
		if err := rule.Validate(); err != nil {
			return nil, fmt.Errorf("\"roles\": %s: %w", name, err)
		}
		if rule.Kind == storage.LockByDate && rule.Date < common && old[name] != rule {
			return nil, &roleLockEarlyError{role: name, lock: common}
		}
		out[name] = rule
	}
	return out, nil
}

func (s *Server) handleLockDatePut(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.Store.(storage.SettingsStore)
	if !ok {
		writeError(w, fmt.Errorf("bu ombor tizim sozlamalarini qo'llab-quvvatlamaydi"))
		return
	}
	var req struct {
		Date  string                      `json:"date"`
		Roles map[string]storage.LockRule `json:"roles"`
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
	if req.Roles == nil {
		err = ss.SetSetting(r.Context(), storage.SettingLockDate, req.Date)
	} else {
		var rules map[string]storage.LockRule
		if rules, err = s.checkRoleLocks(r.Context(), req.Date, req.Roles); err == nil {
			err = s.inTx(r.Context(), func(tx storage.Tx) error {
				ts, ok := tx.(storage.SettingsStore)
				if !ok {
					return fmt.Errorf("bu ombor tizim sozlamalarini tranzaksiyada saqlamaydi")
				}
				if err := ts.SetSetting(r.Context(), storage.SettingLockDate, req.Date); err != nil {
					return err
				}
				return storage.SetRoleLocks(r.Context(), ts, rules)
			})
		}
	}
	if err != nil {
		writeError(w, err)
		return
	}
	s.handleLockDateGet(w, r)
}
