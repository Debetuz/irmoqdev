package launcher

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Debetuz/irmoqdev/internal/auth"
	"golang.org/x/crypto/bcrypt"
)

var sessionManager = auth.NewManager(24 * time.Hour)

type AuthConfig struct {
	PasswordHash string `json:"password_hash"`
}

func authConfigPath() string {
	p, _ := DefaultConfigPath()
	return filepath.Join(filepath.Dir(p), "launcher_auth.json")
}

func loadAuthConfig() (*AuthConfig, error) {
	data, err := os.ReadFile(authConfigPath())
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

func saveAuthConfig(cfg *AuthConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(authConfigPath(), data, 0644)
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
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, fmt.Errorf("juda ko'p noto'g'ri urinish — birozdan keyin qayta urining"))
		return
	}
	password, ok := decodePassword(w, r)
	if !ok {
		return
	}

	cfg, _ := loadAuthConfig()
	if cfg == nil || cfg.PasswordHash == "" {
		token, _ := sessionManager.CreateSession("admin", "")
		writeJSON(w, http.StatusOK, map[string]string{"token": token, "note": "Parol o'rnatilmagan"})
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(cfg.PasswordHash), []byte(password)) != nil {
		s.login.fail(ip, time.Now())
		writeErr(w, http.StatusUnauthorized, fmt.Errorf("parol noto'g'ri"))
		return
	}

	s.login.success(ip)
	token, _ := sessionManager.CreateSession("admin", cfg.PasswordHash)
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := extractToken(r)
	if token != "" {
		sessionManager.DeleteSession(token)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSetupAuth(w http.ResponseWriter, r *http.Request) {
	cfg, _ := loadAuthConfig()
	if cfg != nil && cfg.PasswordHash != "" {
		writeErr(w, http.StatusConflict, fmt.Errorf("autentifikatsiya allaqachon o'rnatilgan"))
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

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	if err := saveAuthConfig(&AuthConfig{PasswordHash: string(hash)}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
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
		cfg, _ := loadAuthConfig()

		if cfg == nil || cfg.PasswordHash == "" {
			next(w, r)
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
