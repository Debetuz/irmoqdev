package api

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Debetuz/irmoqdev/storage"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/internal/auth"
	"github.com/Debetuz/irmoqdev/internal/secfile"
	"github.com/Debetuz/irmoqdev/metadata"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var sessionManager = auth.NewManager(24 * time.Hour)

// UserEntry — auth.json dagi foydalanuvchi (2026-10-01, RBAC): parol xeshi va rollar. Eski format
// (login -> oddiy bcrypt matni) o'qilganda to'liq huquqli (`admin`) foydalanuvchi deb olinadi —
// shunda RBAC'dan oldin yaratilgan auth.json ishlashda davom etadi.
type UserEntry struct {
	// ID - hisob belgisi (2026-12-27): yaratilganda beriladi, qayta işlatilmaydi. Nom öçirilgan foydalanuvçidan keyin
	// boşqa odamga berilişi mumkin; hisobga bog'langan narsa (fon işi, eksport fayli) şu belgi bilan soliştiriladi.
	// Eski yozuvda boş: şu nomdagi birinçi hisob, keyingisi albatta belgili.
	ID       string   `json:"id,omitempty"`
	Hash     string   `json:"hash"`
	Roles    []string `json:"roles,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
	// Attrs — foydalanuvchi atributlari (RLS `user_attr` qoidalari uchun: masalan warehouse -> ombor id).
	Attrs map[string]string `json:"attrs,omitempty"`
	// TOTP (qarang totp.go): faollashgan maxfiy kalit va yoqish kutilayotgan kalit (base32).
	TOTPSecret  string `json:"totp_secret,omitempty"`
	TOTPPending string `json:"totp_pending,omitempty"`
}

func (u *UserEntry) UnmarshalJSON(b []byte) error {
	var legacy string
	if err := json.Unmarshal(b, &legacy); err == nil {
		*u = UserEntry{Hash: legacy, Roles: []string{metadata.AdminRole}}
		return nil
	}
	type plain UserEntry
	return json.Unmarshal(b, (*plain)(u))
}

// stamp - kiriş maʼlumotining belgisi, sessiya şunga bog'lanadi: hisob yoki paroli almaşsa eski sessiya yaroqsiz.
func (u UserEntry) stamp() string { return u.ID + "\x00" + u.Hash }

type AuthConfig struct {
	Users map[string]UserEntry `json:"users"`
	// Tokens — integratsiya API tokenlari (2026-12-01, api_tokens.go): id -> yozuv.
	Tokens map[string]APIToken `json:"api_tokens,omitempty"`
}

func (c *AuthConfig) enabled() bool { return c != nil && len(c.Users) > 0 }

// authFile — auth sozlamalari fayli: Server.AuthPath, bo'lmasa sxema papkasidagi auth.json;
// ikkalasi ham yo'q bo'lsa "" (autentifikatsiya UMUMAN yo'q — ochiq rejim).
func (s *Server) authFile() string {
	if s.AuthPath != "" {
		return s.AuthPath
	}
	if s.SchemaDir != "" {
		return filepath.Join(s.SchemaDir, "auth.json")
	}
	return ""
}

// AuthFile - işlayotgan foydalanuvçilar fayli ("" - autentifikatsiya yöq): zaxira uni baza bilan birga oladi.
func (s *Server) AuthFile() string { return s.authFile() }

// loadAuthConfig auth faylini o'qiydi. Agar yo'q bo'lsa nil qaytaradi.
func loadAuthConfig(path string) (*AuthConfig, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg AuthConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// saveAuthConfig — atomik yozadi (vaqtinchalik fayl + rename): yarim yozilgan auth.json kirishni
// butunlay yopib qo'ymasin. Fayl faqat egasi o'qiydi (parol xeshlari).
func saveAuthConfig(path string, cfg *AuthConfig) error {
	if path == "" {
		return fmt.Errorf("auth fayli yo'li bo'sh")
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	defer authSaves.Add(1)
	return secfile.WriteFile(path, data)
}

// decodeCredentials — login/setup tanasini o'qiydi: hajm va uzunlik chegaralari bilan.
func decodeCredentials(w http.ResponseWriter, r *http.Request) (username, password string, ok bool) {
	username, password, _, ok = decodeLogin(w, r)
	return
}

// decodeLogin — decodeCredentials + ixtiyoriy TOTP kodi.
func decodeLogin(w http.ResponseWriter, r *http.Request) (username, password, code string, ok bool) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, loginBodyLimit)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "noto'g'ri so'rov tanasi", "code": "invalid_request"})
		return "", "", "", false
	}
	if len(req.Username) > loginNameMaxLen || len(req.Password) > loginPassMaxLen || len(req.Code) > 16 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "login yoki parol juda uzun", "code": "invalid_request"})
		return "", "", "", false
	}
	return req.Username, req.Password, req.Code, true
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if wait, blocked := s.login.blocked(ip, s.loginNow()); blocked {
		rateLimited(w, wait)
		return
	}
	username, password, code, ok := decodeLogin(w, r)
	if !ok {
		return
	}

	cfg, err := loadAuthConfig(s.authFile())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Agar auth o'rnatilmagan bo'lsa (fayl yo'q yoki bo'sh), login doim o'tadi. Belgisi boş: kiriş yoqilgandan keyin bu
	// sessiya heç kimniki emas, hatto birinçi foydalanuvçi "admin" deb nomlansa ham (2026-12-27).
	if !cfg.enabled() {
		token, _ := sessionManager.CreateSession("admin", "")
		writeJSON(w, http.StatusOK, map[string]string{"token": token, "note": "Auth o'rnatilmagan, admin sifatida kirildi"})
		return
	}

	slot, wait, ok := s.beginLogin(r.Context(), ip, username) // tana öqilgandan keyin: sekin mijoz joyni band qilmaydi
	if !ok {
		rateLimited(w, wait)
		return
	}
	defer slot.release()
	// Navbat kutilgan bölsa, hisob şu orada özgargan bölişi mumkin - newSession qayta tekşiradi.
	user, found := cfg.Users[username]
	if !found {
		// Foydalanuvchi yo'q bo'lsa ham bcrypt xarajati sarflanadi — javob vaqti login mavjudligini oshkor qilmasin.
		_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(password))
	}
	if !found || user.Disabled || bcrypt.CompareHashAndPassword([]byte(user.Hash), []byte(password)) != nil {
		slot.fail(s.loginNow())
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login yoki parol noto'g'ri", "code": "login_failed"})
		return
	}

	if user.TOTPSecret != "" { // ikki bosqichli kirish (totp.go): parol to'g'ri, endi kod
		if code == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "ikki bosqichli kod kerak", "code": "totp_required"})
			return
		}
		if !s.checkTOTP(username, user.TOTPSecret, code) {
			slot.fail(s.loginNow())
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login, parol yoki kod noto'g'ri", "code": "login_failed"})
			return
		}
	}
	if s.loginPause != nil {
		s.loginPause()
	}
	token, err := s.newSession(username, user)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if token == "" { // tekşiruv davomida parol almaşdi yoki hisob yopildi (taxmin emas - urinişlar sanog'iga kirmaydi)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login yoki parol noto'g'ri", "code": "login_failed"})
		return
	}
	slot.success()
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

// newSession - tekşiruvdan ötgan hisobga sessiya; "" - şu orada hisob özgargan. Parol tekşiruvi qulfsiz va uzoq, parol
// almaştiriş esa sessiyalarni authFileMu ostida öçiradi: sessiya ham şu qulf ostida, maʼlumot hali öşa ekani qayta
// körilgandan keyin beriladi. Aks holda eski parol bilan boşlangan kiriş öçirişdan keyin yangi sessiya olardi.
func (s *Server) newSession(username string, checked UserEntry) (string, error) {
	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil || !cfg.enabled() {
		return "", err
	}
	u, ok := cfg.Users[username]
	if !ok || u.Disabled || u.stamp() != checked.stamp() || u.TOTPSecret != checked.TOTPSecret {
		return "", nil
	}
	return sessionManager.CreateSession(username, u.stamp())
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := extractToken(r)
	if token != "" {
		sessionManager.DeleteSession(token)
		s.recheckLive()
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleSetupAuth birinchi marta (auth yo'q bo'lganda) admin parolini o'rnatish uchun
func (s *Server) handleSetupAuth(w http.ResponseWriter, r *http.Request) {
	// Tekşiriş va yoziş bitta qulf ostida: bir vaqtda kelgan sörovlarning bir neçtasi "hali heç kim yöq" deb körib,
	// har biri 200 olardi (oxirgisi qolardi), bazilari esa fayl bandligidan 500 (2026-12-27 sinovi).
	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if cfg.enabled() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "autentifikatsiya allaqachon o'rnatilgan", "code": "duplicate"})
		return
	}

	username, password, ok := decodeCredentials(w, r)
	if !ok {
		return
	}
	if username == "" || password == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "username va password talab qilinadi", "code": "invalid_request"})
		return
	}
	if len(password) < loginPassMinLen {
		badCredential(w, "parol kamida 8 belgidan iborat bo'lishi kerak", "password")
		return
	}
	if s.authFile() == "" {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "bu rejimda autentifikatsiya sozlab bo'lmaydi (auth fayli yo'li yo'q)", "code": "invalid_request"})
		return
	}

	if err := s.firstAdmin(r.Context(), username, password); err != nil {
		writeError(w, err)
		return
	}
	s.recheckLive()

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// firstAdmin - birinçi administrator. authFileMu çaqiruvçida.
func (s *Server) firstAdmin(ctx context.Context, username, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := s.dropLoginSettings(ctx, username); err != nil {
		return err
	}
	return saveAuthConfig(s.authFile(), &AuthConfig{Users: map[string]UserEntry{username: {ID: uuid.NewString(), Hash: string(hash), Roles: []string{metadata.AdminRole}}}})
}

// AdminPasswordEnv - ekransiz server (Docker, VPS) uçun: foydalanuvçisi yöq bazada "admin" şu fayldagi parol bilan yaratiladi.
const AdminPasswordEnv = "IRMOQ_ADMIN_PASSWORD_FILE"

// SetupAdminFile - dastur işga tuşganda bir marta. Foydalanuvçi bor bölsa fayl öqilmaydi: u parolni almaştirmaydi.
func (s *Server) SetupAdminFile(ctx context.Context, file string) (created bool, err error) {
	if file == "" || s.authFile() == "" {
		return false, nil
	}
	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil || cfg.enabled() {
		return false, err
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return false, fmt.Errorf("%s: %w", AdminPasswordEnv, err)
	}
	password := strings.TrimRight(string(b), "\r\n")
	if len(password) < loginPassMinLen || len(password) > 72 { // 72 - bcrypt çegarasi
		return false, fmt.Errorf("%s: parol 8-72 bayt bölişi kerak", AdminPasswordEnv)
	}
	return true, s.firstAdmin(ctx, "admin", password)
}

func extractToken(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimPrefix(authHeader, "Bearer ")
	}
	// Agar cookie kerak bo'lsa
	c, err := r.Cookie("irmoq_session")
	if err == nil {
		return c.Value
	}
	return ""
}

// principal — so'rovni yuborgan autentifikatsiyadan o'tgan foydalanuvchi. nil principal —
// ochiq rejim (auth sozlanmagan): hamma narsaga ruxsat.
type principal struct {
	Name  string
	id    string // UserEntry.ID
	Roles []string
	Admin bool
	TOTP  bool
	Attrs map[string]string
	defs  []*metadata.RoleDef
}

type principalKey struct{}

func principalOf(r *http.Request) *principal { return principalFrom(r.Context()) }

// principalFrom - ctx'dagi foydalanuvçi; nil - oçiq rejim yoki tizim işi (reglament, migratsiya, Telegram işlovçisi).
func principalFrom(ctx context.Context) *principal {
	p, _ := ctx.Value(principalKey{}).(*principal)
	return p
}

// accountKey - bazada hisobga tegişli yozuv kaliti (O16): nomga emas, hisob belgisiga bog'lanadi - öçirilgan login boşqa
// odamga berilişi mumkin. "#" login nomida bölmaydi (userNameRe). Belgisi yöq eski hisob - login; oçiq rejim - "".
func (p *principal) accountKey() string {
	if p == nil {
		return ""
	}
	if p.id == "" {
		return p.Name
	}
	return "#" + p.id
}

// can — foydalanuvchining istalgan roli shu amalga ruxsat berishini tekshiradi; nil (ochiq rejim) va
// admin — har doim ha.
func (p *principal) can(group, object, action string) bool {
	if p == nil || p.Admin {
		return true
	}
	for _, d := range p.defs {
		if d.Can(group, object, action) {
			return true
		}
	}
	return false
}

func (p *principal) canSystem(perm string) bool {
	if p == nil || p.Admin {
		return true
	}
	for _, d := range p.defs {
		if d.CanSystem(perm) {
			return true
		}
	}
	return false
}

func (s *Server) newPrincipal(name string, u UserEntry) *principal {
	p := &principal{Name: name, id: u.ID, Roles: u.Roles, Attrs: u.Attrs, TOTP: u.TOTPSecret != ""}
	for _, rn := range u.Roles {
		if strings.EqualFold(rn, metadata.AdminRole) {
			p.Admin = true
			continue
		}
		if def, ok := s.reg().Roles[rn]; ok {
			p.defs = append(p.defs, def)
		} // sxemadan olib tashlangan rol — ruxsat bermaydi (jim e'tiborsiz)
	}
	return p
}

// withPrincipal - amallar shu foydalanuvchi nomidan: huquqlar, audit izi va rol taqiq sanasi (storage/rolelock.go;
// administratorga faqat umumiy sana).
func (s *Server) withPrincipal(ctx context.Context, p *principal, audit string) context.Context {
	ctx = storage.WithAuditUser(context.WithValue(ctx, principalKey{}, p), audit)
	if p == nil || p.Admin {
		return ctx
	}
	roles := make([]string, len(p.defs))
	for i, d := range p.defs {
		roles[i] = d.Name
	}
	return storage.WithLockRoles(ctx, roles, s.now)
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		canonicalID(r)
		w, r = withUserMessages(w, s.withLang(r)) // skriptdagi user_message(...) javob sarlavhasiga (2026-12-07)
		cfg, err := loadAuthConfig(s.authFile())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		// Agar auth sozlanmagan bo'lsa (fayl yo'q yoki bo'sh) - himoyalanmagan
		if !cfg.enabled() {
			s.setViewer(r)
			next(w, r)
			return
		}

		token := extractToken(r)
		if token == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "autentifikatsiya talab qilinadi", "code": "auth_required"})
			return
		}

		var username string
		var session auth.Session
		apiToken := strings.HasPrefix(token, apiTokenPrefix)
		if apiToken { // integratsiya API tokeni (2026-12-01, B6)
			u, ok := apiTokenUser(cfg, token)
			if !ok {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "API token yaroqsiz", "code": "auth_required"})
				return
			}
			username = u
		} else {
			var ok bool
			get := sessionManager.GetSession
			if r.Header.Get("X-Irmoq-Background") == "1" { // sahifaning özi yubordi (forma taymeri): foydalanuvçi faolligi emas, muddat uzaymaydi
				get = sessionManager.Peek
			}
			if session, ok = get(token); !ok {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sessiya muddati tugagan yoki yaroqsiz", "code": "auth_required"})
				return
			}
			username = session.Username
		}
		user, exists := cfg.Users[username]
		// Foydalanuvchi o'chirilgan/bloklangan — mavjud sessiya/token ham yaroqsiz; paroli almaşgan bölsa - eski sessiya ham.
		if !exists || user.Disabled || !apiToken && !session.Holds(user.stamp()) {
			if !apiToken {
				sessionManager.DeleteSession(token)
			}
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sessiya yaroqsiz", "code": "auth_required"})
			return
		}

		p := s.newPrincipal(username, user)
		if !authorize(r, p) {
			out := map[string]any{"error": "bu amal uchun ruxsat yo'q", "code": "forbidden"}
			if need := needFor(r); deniedAction(need.group, need.action) != "" {
				out["info"] = &errorInfo{Denied: need.action} // qaysi huquq yetişmaydi (postrights.go)
			}
			writeJSON(w, http.StatusForbidden, out)
			return
		}
		if !p.Admin {
			ok, err := s.checkRowAccess(r.Context(), p, needFor(r), r.PathValue("id"))
			if err != nil {
				writeError(w, err)
				return
			}
			if !ok {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "topilmadi", "code": "not_found"})
				return
			}
		}
		r = r.WithContext(s.withPrincipal(r.Context(), p, p.Name))
		s.setViewer(r)
		next(w, r) // audit izi: kim o'zgartirdi
	}
}

// canonicalID - marşrutdagi {id} va {aid} (fayl) UUID bölsa yagona yozuvga keltiriladi: SQLite id'ni matn sifatida soliştiradi,
// katta harfli id bilan qator çeklovi yozuvni topmay "yöq" deb ötkazib yuborardi (O134). Hujjat qulfi va fayl egasi ikkala bazada
// ham matn. 36 belgidan boşqa yozuv faqat obyekt marşrutida: boşqa joyda 32 belgi UUID emas, xeş (uçraşgan tahrirlar).
func canonicalID(r *http.Request) {
	for _, k := range []string{"id", "aid"} {
		if id := r.PathValue(k); len(id) == 36 || r.PathValue("name") != "" {
			if c := metadata.CanonicalUUID(id); c != id {
				r.SetPathValue(k, c)
			}
		}
	}
}

// dummyBcryptHash — mavjud bo'lmagan login uchun bir xil xarajatli soxta tekshiruv (vaqt orqali sezdirmaslik).
var dummyBcryptHash, _ = bcrypt.GenerateFromPassword([]byte("irmoq-dummy-password"), bcrypt.DefaultCost)
