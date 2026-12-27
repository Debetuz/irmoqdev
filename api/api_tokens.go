package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
)

// API tokenlar (2026-12-01, B6; OneBase rest-api-v2 "Bearer API tokens"): integratsiyalar uchun
// uzoq muddatli token. Admin yaratadi va foydalanuvchiga bog'laydi — token o'sha foydalanuvchining
// rollari va qator cheklovlari (RLS) bilan ishlaydi; foydalanuvchi bloklansa/o'chirilsa token ham
// ishlamaydi. Token matni faqat yaratilganda bir marta qaytadi; auth.json'da SHA-256 xeshi.
//
//	GET    /api/v1/tokens          -> [{id, name, user, created}]
//	POST   /api/v1/tokens {name, user} -> {id, ..., token}
//	DELETE /api/v1/tokens/{id}

// APIToken — auth.json'dagi yozuv.
type APIToken struct {
	Name    string    `json:"name"`
	User    string    `json:"user"`
	Hash    string    `json:"hash"`
	Created time.Time `json:"created"`
}

const apiTokenPrefix = "irmq_"

func tokenHash(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

// apiTokenUser — "irmq_<id>_<maxfiy>" tokenni tekshiradi; mos bo'lsa foydalanuvchi nomi.
func apiTokenUser(cfg *AuthConfig, tok string) (string, bool) {
	rest, ok := strings.CutPrefix(tok, apiTokenPrefix)
	if !ok {
		return "", false
	}
	id, _, ok := strings.Cut(rest, "_")
	if !ok {
		return "", false
	}
	t, ok := cfg.Tokens[id]
	if !ok || subtle.ConstantTimeCompare([]byte(t.Hash), []byte(tokenHash(tok))) != 1 {
		return "", false
	}
	return t.User, true
}

func (s *Server) handleTokensList(w http.ResponseWriter, r *http.Request) {
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil {
		writeError(w, err)
		return
	}
	out := []map[string]any{}
	for id, t := range cfg.Tokens {
		out = append(out, map[string]any{"id": id, "name": t.Name, "user": t.User, "created": t.Created})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["id"].(string) < out[j]["id"].(string) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTokenCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		User string `json:"user"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, loginBodyLimit)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		badRequest(w, "noto'g'ri so'rov tanasi")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 100 {
		badRequest(w, "token nomi 1..100 belgi")
		return
	}
	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil {
		writeError(w, err)
		return
	}
	if !cfg.enabled() {
		badRequest(w, "avval foydalanuvchilar va kirishni yoqing (token foydalanuvchiga bog'lanadi)")
		return
	}
	if u, ok := cfg.Users[req.User]; !ok || u.Disabled {
		badRequest(w, "foydalanuvchi topilmadi yoki bloklangan: "+req.User)
		return
	}
	idb, secret := make([]byte, 4), make([]byte, 24)
	if _, err := rand.Read(idb); err != nil {
		writeError(w, err)
		return
	}
	if _, err := rand.Read(secret); err != nil {
		writeError(w, err)
		return
	}
	id := hex.EncodeToString(idb)
	tok := apiTokenPrefix + id + "_" + hex.EncodeToString(secret)
	if cfg.Tokens == nil {
		cfg.Tokens = map[string]APIToken{}
	}
	t := APIToken{Name: req.Name, User: req.User, Hash: tokenHash(tok), Created: time.Now().UTC()}
	cfg.Tokens[id] = t
	if err := saveAuthConfig(s.authFile(), cfg); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "name": t.Name, "user": t.User, "created": t.Created, "token": tok})
}

func (s *Server) handleTokenDelete(w http.ResponseWriter, r *http.Request) {
	authFileMu.Lock()
	defer authFileMu.Unlock()
	cfg, err := loadAuthConfig(s.authFile())
	if err != nil {
		writeError(w, err)
		return
	}
	id := r.PathValue("id")
	if _, ok := cfg.Tokens[id]; !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "token topilmadi", "code": "not_found"})
		return
	}
	delete(cfg.Tokens, id)
	if err := saveAuthConfig(s.authFile(), cfg); err != nil {
		writeError(w, err)
		return
	}
	s.recheckLive()
	w.WriteHeader(http.StatusNoContent)
}
