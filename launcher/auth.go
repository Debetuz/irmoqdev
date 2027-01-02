package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/internal/auth"
	"github.com/Debetuz/irmoqdev/internal/webguard"
	"golang.org/x/crypto/bcrypt"
)

var sessionManager = auth.NewManager(24 * time.Hour)

type AuthConfig struct {
	PasswordHash string `json:"password_hash"`
}

// errAuthFile - parol fayli bor, lekin undan foydalanib bölmaydi. Matnda papka yöli yöq (javob tarmoqqa ham ketişi mumkin),
// töliq sababi jurnalda.
var errAuthFile = errors.New("launcher_auth.json öqilmadi yoki buzilgan, parolni tekşirib bölmaydi. Faylni zaxiradan tiklang yoki şu kompyuterda öçirib, parolni qaytadan qöying")

var errAuthSet = errors.New("autentifikatsiya allaqachon o'rnatilgan")

func authConfigPath() (string, error) {
	p, err := DefaultConfigPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "launcher_auth.json"), nil
}

// loadAuthConfig - nil, nil faqat fayl YÖQ bölganda (parol hali qöyilmagan). Fayl bor, lekin öqilmasa, yarim yozilgan bölsa
// yoki ichida yaroqli hash bölmasa - errAuthFile: çaqiruvçi yopiq qoladi, "parol yöq" deb hisoblamaydi (2026-12-27).
func loadAuthConfig() (*AuthConfig, error) {
	cfg, err := readAuthConfig()
	if err != nil {
		slog.Error("launcher: parol fayli", "error", err)
		return nil, errAuthFile
	}
	return cfg, nil
}

func readAuthConfig() (*AuthConfig, error) {
	path, err := authConfigPath()
	if err != nil {
		return nil, err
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
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := bcrypt.Cost([]byte(cfg.PasswordHash)); err != nil {
		return nil, fmt.Errorf("%s: password_hash: %w", path, err)
	}
	return &cfg, nil
}

// saveAuthConfig - birinçi parolni yozadi; fayl bor bölsa tegilmaydi, fs.ErrExist (Launcher ikki nusxada oçiq bölişi mumkin). Fayl bir
// harakatda paydo böladi: yoziş yarmida uzilsa buzuq parol fayli qolmaydi.
func saveAuthConfig(cfg *AuthConfig) error {
	path, err := authConfigPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { // parol birinçi bazadan oldin qöyilişi mumkin
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".launcher_auth-*") // ruxsati 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err = os.Link(tmp.Name(), path); err == nil || errors.Is(err, fs.ErrExist) {
		return err
	}
	// Qattiq havola yöq disk (FAT, bazi tarmoq papkalari): bor fayl ustidan baribir yozilmaydi.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(path)
	}
	return err
}

// decodePassword — tana hajmi va parol uzunligi chegaralari bilan.
func decodePassword(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req struct {
		Password string `json:"password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, loginBodyLimit)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("noto'g'ri so'rov tanasi"))
		return "", false
	}
	if len(req.Password) > loginPassMaxLen {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("parol juda uzun"))
		return "", false
	}
	return req.Password, true
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if wait, blocked := s.login.blocked(ip, time.Now()); blocked {
		rateLimited(w, wait)
		return
	}
	password, ok := decodePassword(w, r)
	if !ok {
		return
	}
	// Tana öqilgandan keyin band qilinadi: sekin yuborilayotgan sörov boşqalarning navbatini uşlab turmaydi.
	slot, wait := s.login.begin(r.Context(), ip, time.Now)
	if slot == nil {
		rateLimited(w, wait)
		return
	}
	defer slot.release()

	cfg, err := loadAuthConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if cfg == nil {
		if !openHere(w, r) {
			return
		}
		token, _ := sessionManager.CreateSession("admin", "")
		writeJSON(w, http.StatusOK, map[string]string{"token": token, "note": "Parol o'rnatilmagan"})
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(cfg.PasswordHash), []byte(password)) != nil {
		slot.fail(time.Now())
		writeErr(w, http.StatusUnauthorized, fmt.Errorf("parol noto'g'ri"))
		return
	}

	slot.success()
	token, _ := sessionManager.CreateSession("admin", cfg.PasswordHash)
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func rateLimited(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
	writeErr(w, http.StatusTooManyRequests, fmt.Errorf("juda ko'p noto'g'ri urinish — birozdan keyin qayta urining"))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := extractToken(r)
	if token != "" {
		sessionManager.DeleteSession(token)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSetupAuth(w http.ResponseWriter, r *http.Request) {
	if !setupOpen(w, r) {
		return
	}

	password, ok := decodePassword(w, r)
	if !ok {
		return
	}
	if password == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("parol talab qilinadi"))
		return
	}
	if len(password) < loginPassMinLen {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("parol kamida 8 belgidan iborat bo'lishi kerak"))
		return
	}

	// Birinçi parolni faqat bitta sörov qöyadi: kutib turgani qulfdan keyin qayta tekşiradi. Tana qulfdan oldin öqilgan,
	// sekin yuborilayotgan sörov boşqalarni uşlab turmaydi.
	s.setup.Lock()
	defer s.setup.Unlock()
	if !setupOpen(w, r) {
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	err = saveAuthConfig(&AuthConfig{PasswordHash: string(hash)})
	if errors.Is(err, fs.ErrExist) { // Launcher'ning boşqa nusxasi ulgurdi
		writeErr(w, http.StatusConflict, errAuthSet)
		return
	}
	if err != nil {
		slog.Error("launcher: parolni saqlaş", "error", err)
		writeErr(w, http.StatusInternalServerError, errors.New("parol saqlanmadi: launcher papkasiga yozib bölmadi"))
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// setupOpen - parol hali qöyilmagan. Aks holda javob yozilgan.
func setupOpen(w http.ResponseWriter, r *http.Request) bool {
	cfg, err := loadAuthConfig()
	if err != nil { // buzilgan fayl ustiga yangi parol qöydirilmaydi: aks holda himoya faylni buziş bilan yeçilardi
		writeErr(w, http.StatusInternalServerError, err)
		return false
	}
	if cfg != nil {
		writeErr(w, http.StatusConflict, errAuthSet)
		return false
	}
	return openHere(w, r)
}

// codeLANAuth - javobdagi belgi: sahifa matnni şu böyiça foydalanuvçi tilida çiqaradi (err.lan_auth_required).
const codeLANAuth = "lan_auth_required"

// openHere - parol hali qöyilmagan Launcher faqat şu kompyuterdan boşqariladi (O218): u jarayon işga tuşiradi, platformani
// almaştiradi va birinçi parolni qabul qiladi, tarmoqqa oçilsa (-addr 0.0.0.0:9000) bularni istalgan kişi qila olardi. Aks holda
// javob yozilgan. Xuddi şu qoida bazaning özida - api.lanGuard.
func openHere(w http.ResponseWriter, r *http.Request) bool {
	if webguard.SameComputer(r) {
		return true
	}
	writeJSON(w, http.StatusForbidden, map[string]string{"code": codeLANAuth,
		"error": "Launcher'ga parol qöyilmagan, şuning uçun u faqat öz kompyuterida oçiladi. U yerda http://127.0.0.1 va portni oçib parol qöying, keyin boşqa kompyuterdan kiring"})
	return false
}

func extractToken(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimPrefix(authHeader, "Bearer ")
	}
	c, err := r.Cookie("irmoq_launcher_session")
	if err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg, err := loadAuthConfig()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if cfg == nil {
			if openHere(w, r) {
				next(w, r)
			}
			return
		}

		token := extractToken(r)
		if token == "" {
			writeErr(w, http.StatusUnauthorized, fmt.Errorf("autentifikatsiya talab qilinadi"))
			return
		}

		if ses, ok := sessionManager.GetSession(token); !ok || !ses.Holds(cfg.PasswordHash) { // parolsiz paytdagi sessiya ham yaroqsiz
			writeErr(w, http.StatusUnauthorized, fmt.Errorf("sessiya muddati tugagan yoki yaroqsiz"))
			return
		}

		next(w, r)
	}
}
