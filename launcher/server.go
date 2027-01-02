package launcher

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sync"

	"github.com/Debetuz/irmoqdev/internal/selfupdate"
)

//go:embed ui/index.html ui/app.js ui/style.css ui/i18n/*.json
var uiFiles embed.FS

var uiAssetTypes = map[string]string{
	"app.js":    "text/javascript; charset=utf-8",
	"style.css": "text/css; charset=utf-8",
}

// Server — Launcher HTTP interfeysi. Bitta Store + bitta Manager — bitta
// foydalanuvchi, bitta kompyuter (1C launcher ham shunday).
type Server struct {
	Store   *Store
	Manager *Manager
	// Addr - Launcher'ning öz manzili (-addr): unda yozilgan nom bilan ham oçiladi.
	Addr  string
	login loginLimiter
	setup sync.Mutex // birinçi parol: tekşiriş bilan yoziş orasiga boşqa sörov kirmaydi
	// Platform - platformani yangilash (B74, update.go); nil - yo'q. UpdateSettings - kanal manzili fayli.
	Platform       *selfupdate.Host
	UpdateSettings string
}

func NewServer(store *Store, mgr *Manager) *Server { return &Server{Store: store, Manager: mgr} }

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /ui/{file}", s.handleAsset)
	mux.HandleFunc("GET /ui/i18n/{file}", s.handleI18n)
	mux.HandleFunc("GET /api/bases", s.withAuth(s.handleList))
	mux.HandleFunc("POST /api/bases", s.withAuth(s.handleAdd))
	mux.HandleFunc("PUT /api/bases/{id}", s.withAuth(s.handleUpdate))
	mux.HandleFunc("DELETE /api/bases/{id}", s.withAuth(s.handleRemove))
	mux.HandleFunc("POST /api/bases/{id}/start", s.withAuth(s.handleStart))
	mux.HandleFunc("POST /api/bases/{id}/stop", s.withAuth(s.handleStop))
	mux.HandleFunc("GET /api/bases/{id}/logs", s.withAuth(s.handleLogs))
	mux.HandleFunc("GET /api/platform-update", s.withAuth(s.platformUpdate("get")))
	mux.HandleFunc("PUT /api/platform-update/settings", s.withAuth(s.platformUpdate("settings")))
	mux.HandleFunc("POST /api/platform-update/check", s.withAuth(s.platformUpdate("check")))
	mux.HandleFunc("POST /api/platform-update/install", s.withAuth(s.platformUpdate("install")))
	mux.HandleFunc("POST /api/platform-update/upload", s.withAuth(s.platformUpdate("upload")))

	mux.HandleFunc("POST /api/auth/setup", s.handleSetupAuth)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	return s.guard(mux)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	serveFile(w, "index.html", "text/html; charset=utf-8")
}

func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	ctype, ok := uiAssetTypes[name]
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("ui/%s topilmadi", name))
		return
	}
	serveFile(w, name, ctype)
}

// handleI18n — interfeys tili katalogi (2026-09-19): `go:embed` ichidagi
// ui/i18n/<til>.json. Autentifikatsiyasiz (parol so'rovi ham tarjima qilinadi);
// fayl nomi faqat til belgisi shaklida (yo'l qochishi yo'q).
func (s *Server) handleI18n(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if !i18nFileRe.MatchString(name) {
		writeErr(w, http.StatusNotFound, fmt.Errorf("ui/i18n/%s topilmadi", name))
		return
	}
	data, err := uiFiles.ReadFile("ui/i18n/" + name)
	if err != nil {
		writeErr(w, http.StatusNotFound, fmt.Errorf("ui/i18n/%s topilmadi", name))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

var i18nFileRe = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*\.json$`)

func serveFile(w http.ResponseWriter, name, ctype string) {
	data, err := uiFiles.ReadFile("ui/" + name)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-cache")
	// Boşqa sayt Launcher'ni öz içiga joylaştirib, tugma bostirolmaydi (api/ui.go, noFraming kabi, O166).
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	_, _ = w.Write(data)
}

// baseJSON — Base + runtime holat (JSON javob uchun).
type baseJSON struct {
	Base
	Running     bool     `json:"running"`
	TrackedByMe bool     `json:"tracked_by_me"`
	LanURLs     []string `json:"lan_urls,omitempty"` // B68: boshqa kompyuterlar uchun manzillar
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	bases, err := s.Store.Load()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]baseJSON, len(bases))
	for i, b := range bases {
		out[i] = baseJSON{Base: b.public(), Running: IsRunning(b.Addr), TrackedByMe: s.Manager.TrackedByMe(b.ID), LanURLs: lanURLs(b)}
	}
	writeJSON(w, http.StatusOK, out)
}

// baseBodyLimit - bitta baza yozuvi: nomi, papkasi, porti, ulaniş satri.
const baseBodyLimit = 1 << 20

func decodeBase(w http.ResponseWriter, r *http.Request, b *Base) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, baseBodyLimit)).Decode(b)
	if err == nil {
		return true
	}
	status := http.StatusBadRequest
	if errors.As(err, new(*http.MaxBytesError)) {
		status = http.StatusRequestEntityTooLarge
	}
	writeErr(w, status, fmt.Errorf("so'rov tanasi (JSON) noto'g'ri: %w", err))
	return false
}

func (s *Server) handleAdd(w http.ResponseWriter, r *http.Request) {
	var b Base
	if !decodeBase(w, r, &b) {
		return
	}
	saved, err := s.Store.Add(b)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, saved.public())
}

func (s *Server) handleRemove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if IsRunning(mustAddr(s, id)) && s.Manager.TrackedByMe(id) {
		writeErr(w, http.StatusConflict, fmt.Errorf("baza hali ishlab turibdi — avval to'xtating"))
		return
	}
	if err := s.Store.Remove(id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func mustAddr(s *Server, id string) string {
	b, err := s.Store.Get(id)
	if err != nil {
		return ""
	}
	return b.Addr
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	b, err := s.Store.Get(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err := s.Manager.Start(b); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	if err := s.Manager.Stop(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if IsRunning(mustAddr(s, id)) && s.Manager.TrackedByMe(id) {
		writeErr(w, http.StatusConflict, fmt.Errorf("baza hali ishlab turibdi - avval to'xtating"))
		return
	}
	var b Base
	if !decodeBase(w, r, &b) {
		return
	}
	saved, err := s.Store.Get(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err := b.keepPassword(saved); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	updated, err := s.Store.Update(id, b)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, updated.public())
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	lines := s.Manager.Logs(id)
	if lines == nil {
		lines = []string{"Loglar topilmadi yoki bu jarayon ishga tushirilmagan."}
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines})
}
