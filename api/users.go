package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// Foydalanuvchilarni boshqarish (2026-10-01, RBAC): auth faylida (qarang auth_handler.go) saqlanadi.
// Barcha /users va /roles endpoint'lari faqat admin uchun (authz.go — standart qoida); autentifikatsiya
// hali sozlanmagan (ochiq rejim) bo'lsa birinchi foydalanuvchi yaratilishi UNI yoqadi va u majburan admin.

var authFileMu sync.Mutex // auth.json o'qish-o'zgartirish-yozish poygasidan himoya

var userNameRe = regexp.MustCompile(`^[\p{L}\p{N}_.@-]{1,64}$`)

type userJSON struct {
	Name     string            `json:"name"`
	Roles    []string          `json:"roles"`
	Disabled bool              `json:"disabled"`
	Attrs    map[string]string `json:"attrs,omitempty"`
	TOTP     bool              `json:"totp"`
}

func (s *Server) loadUsersOr500(w http.ResponseWriter) (*AuthConfig, bool) {
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return nil, false
	}
	if cfg == nil {
		cfg = &AuthConfig{}
	}
	if cfg.Users == nil {
		cfg.Users = map[string]UserEntry{}
	}
	return cfg, true
}

func badRequest(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg, "code": "invalid_request"})
}

// badCredential - parol yoki foydalanuvçi nomi talabga mos emas (which: password | name).
func badCredential(w http.ResponseWriter, msg, which string) {
	writeJSON(w, http.StatusBadRequest, errorBody{Error: msg, Code: "invalid_request", Info: &errorInfo{Credential: which}})
}

// validRoles — rol nomlari admin yoki sxemadagi rol ekanini tekshiradi.
func (s *Server) validRoles(roles []string) (string, bool) {
	for _, r := range roles {
		if strings.EqualFold(r, metadata.AdminRole) {
			continue
		}
		if _, ok := s.reg().Roles[r]; !ok {
			return r, false
		}
	}
	return "", true
}

func isAdminEntry(u UserEntry) bool {
	if u.Disabled {
		return false
	}
	for _, r := range u.Roles {
		if strings.EqualFold(r, metadata.AdminRole) {
			return true
		}
	}
	return false
}

// otherAdminExists — name'dan boshqa faol admin bormi.
func otherAdminExists(cfg *AuthConfig, name string) bool {
	for n, u := range cfg.Users {
		if n != name && isAdminEntry(u) {
			return true
		}
	}
	return false
}

func (s *Server) handleUserList(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.loadUsersOr500(w)
	if !ok {
		return
	}
	out := make([]userJSON, 0, len(cfg.Users))
	for n, u := range cfg.Users {
		roles := u.Roles
		if roles == nil {
			roles = []string{}
		}
		out = append(out, userJSON{Name: n, Roles: roles, Disabled: u.Disabled, Attrs: u.Attrs, TOTP: u.TOTPSecret != ""})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string            `json:"name"`
		Password string            `json:"password"`
		Roles    []string          `json:"roles"`
		Attrs    map[string]string `json:"attrs"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, loginBodyLimit)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "noto'g'ri so'rov tanasi")
		return
	}
	if !userNameRe.MatchString(req.Name) {
		badCredential(w, "foydalanuvchi nomi 1..64 belgi: harf, raqam, _ . @ -", "name")
		return
	}
	if len(req.Password) < loginPassMinLen || len(req.Password) > loginPassMaxLen {
		badCredential(w, "parol 8..72 belgidan iborat bo'lishi kerak", "password")
		return
	}
	if bad, ok := s.validRoles(req.Roles); !ok {
		badRequest(w, "noma'lum rol: "+bad)
		return
	}
	if s.authFile() == "" {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "bu rejimda foydalanuvchilarni saqlab bo'lmaydi (auth fayli yo'li yo'q)", "code": "invalid_request"})
		return
	}

	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, ok := s.loadUsersOr500(w)
	if !ok {
		return
	}
	if _, exists := cfg.Users[req.Name]; exists {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "bunday foydalanuvchi allaqachon bor", "code": "duplicate"})
		return
	}
	roles := req.Roles
	if !cfg.enabled() {
		roles = []string{metadata.AdminRole} // birinchi foydalanuvchi — admin (aks holda hech kim boshqara olmaydi)
		if err := s.dropLoginSettings(r.Context(), req.Name); err != nil {
			writeError(w, err)
			return
		}
	} else {
		dropUserTokens(cfg, req.Name)
		if err := s.dropUserAccess(r.Context(), req.Name); err != nil {
			writeError(w, err)
			return
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	cfg.Users[req.Name] = UserEntry{ID: uuid.NewString(), Hash: string(hash), Roles: roles, Attrs: req.Attrs}
	if err := saveAuthConfig(s.authFile(), cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.recheckLive() // birinçi foydalanuvçi kirişni yoqadi: oçiq rejimdagi oqimlar yopiladi
	writeJSON(w, http.StatusCreated, userJSON{Name: req.Name, Roles: roles, Attrs: req.Attrs})
}

func (s *Server) handleUserUpdate(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		Password  *string            `json:"password"`
		Roles     *[]string          `json:"roles"`
		Disabled  *bool              `json:"disabled"`
		Attrs     *map[string]string `json:"attrs"`
		ResetTOTP bool               `json:"reset_totp"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, loginBodyLimit)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "noto'g'ri so'rov tanasi")
		return
	}
	if req.Password != nil && (len(*req.Password) < loginPassMinLen || len(*req.Password) > loginPassMaxLen) {
		badCredential(w, "parol 8..72 belgidan iborat bo'lishi kerak", "password")
		return
	}
	if req.Roles != nil {
		if bad, ok := s.validRoles(*req.Roles); !ok {
			badRequest(w, "noma'lum rol: "+bad)
			return
		}
	}

	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, ok := s.loadUsersOr500(w)
	if !ok {
		return
	}
	u, exists := cfg.Users[name]
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "foydalanuvchi topilmadi", "code": "not_found"})
		return
	}
	if req.Roles != nil {
		u.Roles = *req.Roles
	}
	if req.Disabled != nil {
		u.Disabled = *req.Disabled
	}
	if req.Attrs != nil {
		u.Attrs = *req.Attrs
	}
	if req.ResetTOTP { // qurilma yo'qolgan — admin ikki bosqichli kirishni tiklaydi
		u.TOTPSecret, u.TOTPPending = "", ""
	}
	if req.Password != nil {
		hash, err := bcrypt.GenerateFromPassword([]byte(*req.Password), bcrypt.DefaultCost)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		u.Hash = string(hash)
	}
	if isAdminEntry(cfg.Users[name]) && !isAdminEntry(u) && !otherAdminExists(cfg, name) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "oxirgi faol adminni o'zgartirib bo'lmaydi — tizimni boshqaradigan hech kim qolmaydi", "code": "last_admin"})
		return
	}
	cfg.Users[name] = u
	// Kiriş maʼlumoti tiklandi: eski parol (yoki yöqolgan qurilma) bilan oçilgan sessiyalar öçadi. Administrator
	// öz parolini şu yöl bilan almaştirsa, joriy sessiyasi qoladi.
	keep, undo := "", func() {}
	if p := principalOf(r); p != nil && p.Name == name {
		keep = extractToken(r)
		undo = sessionManager.Restamp(keep, u.stamp())
	}
	if err := saveAuthConfig(s.authFile(), cfg); err != nil {
		undo()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if req.Password != nil || req.ResetTOTP {
		sessionManager.DeleteUserSessions(name, keep)
	}
	s.recheckLive()
	writeJSON(w, http.StatusOK, userJSON{Name: name, Roles: u.Roles, Disabled: u.Disabled, Attrs: u.Attrs})
}

func (s *Server) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, ok := s.loadUsersOr500(w)
	if !ok {
		return
	}
	u, exists := cfg.Users[name]
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "foydalanuvchi topilmadi", "code": "not_found"})
		return
	}
	if isAdminEntry(u) && !otherAdminExists(cfg, name) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "oxirgi faol adminni o'chirib bo'lmaydi — tizimni boshqaradigan hech kim qolmaydi", "code": "last_admin"})
		return
	}
	delete(cfg.Users, name)
	dropUserTokens(cfg, name)
	if err := saveAuthConfig(s.authFile(), cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := s.dropUserAccess(r.Context(), name); err != nil {
		// Foydalanuvçi öçdi, kirolmaydi. Qolgan bog'laniş şu nom bilan yangisi yaratilayotganda tozalanadi (u yerda xato töxtatadi).
		slog.Warn("deleted user access cleanup failed", "user", name, "err", err)
	}
	s.recheckLive()
	w.WriteHeader(http.StatusNoContent)
}

// handleRoleList — tayinlash mumkin bo'lgan rollar: ichki admin + sxemadagilar.
// dropUserTokens va dropUserAccess - foydalanuvçi bilan birga uning hamma kirişi öçadi: API tokenlar (cfg içida, saqlaş
// çaqiruvçida), sessiyalar, Telegram bog'lanişlari va kodlari. API token foydalanuvçini faqat NOM böyiça taniydi: qolib ketsa,
// keyin şu nom bilan yaratilgan boşqa odamning huquqi bilan yana işlardi. Yaratişda ham çaqiriladi - eski versiyada
// öçirilgan foydalanuvçidan qolganlari uçun.
func dropUserTokens(cfg *AuthConfig, name string) {
	for id, t := range cfg.Tokens {
		if t.User == name {
			delete(cfg.Tokens, id)
		}
	}
}

func (s *Server) dropUserAccess(ctx context.Context, name string) error {
	sessionManager.DeleteUserSessions(name, "")
	if err := s.dropLoginSettings(ctx, name); err != nil {
		return err
	}
	return s.tgDropUser(ctx, name)
}

func (s *Server) handleRoleList(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{{"name": metadata.AdminRole, "description": "", "synonyms": map[string]string{}, "builtin": true}}
	names := make([]string, 0, len(s.reg().Roles))
	for n := range s.reg().Roles {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		d := s.reg().Roles[n]
		out = append(out, map[string]any{"name": d.Name, "description": d.Description, "synonyms": synJSON(d.Synonyms), "builtin": false})
	}
	writeJSON(w, http.StatusOK, out)
}

// handleMe — joriy foydalanuvchi (UI sarlavhasi va huquqlarga qarab ko'rsatish uchun).
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	if p == nil {
		writeJSON(w, http.StatusOK, map[string]any{"auth_enabled": false, "name": "", "roles": []string{}, "admin": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"auth_enabled": true, "name": p.Name, "roles": p.Roles, "admin": p.Admin, "totp": p.TOTP})
}

// handleChangePassword — o'z parolini almashtirish (eski parol bilan tasdiqlanadi).
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	if p == nil {
		badRequest(w, "autentifikatsiya sozlanmagan")
		return
	}
	var req struct {
		Old string `json:"old_password"`
		New string `json:"new_password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, loginBodyLimit)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "noto'g'ri so'rov tanasi")
		return
	}
	if len(req.New) < loginPassMinLen || len(req.New) > loginPassMaxLen {
		badCredential(w, "yangi parol 8..72 belgidan iborat bo'lishi kerak", "password")
		return
	}
	slot, ok := s.beginAccount(w, r, p.Name) // eski parol yoki kodni taxmin qilish ham cheklanadi
	if !ok {
		return
	}
	defer slot.release()
	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, ok := s.loadUsersOr500(w)
	if !ok {
		return
	}
	u := cfg.Users[p.Name]
	if bcrypt.CompareHashAndPassword([]byte(u.Hash), []byte(req.Old)) != nil {
		slot.fail(s.loginNow())
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "eski parol noto'g'ri", "code": "login_failed"})
		return
	}
	slot.success()
	hash, err := bcrypt.GenerateFromPassword([]byte(req.New), bcrypt.DefaultCost)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	u.Hash = string(hash)
	cfg.Users[p.Name] = u
	undo := sessionManager.Restamp(extractToken(r), u.stamp())
	if err := saveAuthConfig(s.authFile(), cfg); err != nil {
		undo()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	sessionManager.DeleteUserSessions(p.Name, extractToken(r)) // boşqa qurilmalardagi kirişlar öçadi, joriysi qoladi
	s.recheckLive()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
