package launcher

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

// Platformani yangilash (2026-12-07, B74; internal/selfupdate): Launcher'ning o'zi (irmoq.exe / irmoq-gui.exe)
// yangi imzolangan faylga almashtiriladi va qayta ishga tushadi. Ishlab turgan bazalar bo'lsa - rad (avval
// to'xtatiladi: ular shu dastur faylidan ishga tushgan).
//
//	GET  /api/platform-update            holat
//	PUT  /api/platform-update/settings   {"url": "..."} - kanal manzili (launcher_update.json)
//	POST /api/platform-update/check      kanaldagi versiya
//	POST /api/platform-update/install    kanaldan yuklab o'rnatish
//	POST /api/platform-update/upload     multipart: file (.exe), manifest (.update.json)

// UpdateSettingsPath - kanal manzili fayli (bazalar ro'yxati yonida).
func UpdateSettingsPath(storePath string) string {
	return filepath.Join(filepath.Dir(storePath), "launcher_update.json")
}

type updateSettings struct {
	URL string `json:"url"`
}

// LoadUpdateURL - saqlangan kanal manzili ("" - yo'q).
func LoadUpdateURL(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var st updateSettings
	_ = json.Unmarshal(data, &st)
	return st.URL
}

// RunningCount - shu Launcher boshlagan va hali ishlab turgan bazalar soni.
func (m *Manager) RunningCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.procs)
}

func (s *Server) platformUpdate(action string) http.HandlerFunc {
	fail := func(w http.ResponseWriter, err error) { writeErr(w, http.StatusBadRequest, err) }
	return func(w http.ResponseWriter, r *http.Request) {
		h := s.Platform
		if h == nil {
			if action == "get" {
				writeJSON(w, http.StatusOK, map[string]any{"available": false})
				return
			}
			fail(w, fmt.Errorf("platformani yangilash bu rejimda mavjud emas"))
			return
		}
		switch action {
		case "get":
			h.HandleGet(w, r)
		case "settings":
			var st updateSettings
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&st); err != nil {
				fail(w, fmt.Errorf("so'rov tanasi (JSON) noto'g'ri: %w", err))
				return
			}
			if st.URL != "" {
				if u, err := url.Parse(st.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
					fail(w, fmt.Errorf("manzil http(s) bo'lishi kerak"))
					return
				}
			}
			data, _ := json.MarshalIndent(st, "", "  ")
			if err := os.WriteFile(s.UpdateSettings, data, 0o644); err != nil {
				fail(w, err)
				return
			}
			h.SetURL(st.URL)
			h.HandleGet(w, r)
		case "check":
			h.HandleCheck(w, r, fail)
		case "install":
			h.HandleInstall(w, r, fail)
		case "upload":
			h.HandleUpload(w, r, fail)
		}
	}
}
